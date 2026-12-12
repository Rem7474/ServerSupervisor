package exposure

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/events"
	"github.com/serversupervisor/server/internal/models"
)

type fakeRepo struct {
	state      *models.HostExposureSurface
	prev       []models.HostListener
	openNew    []string
	containers []models.DockerContainer
	synced     []database.ExposureFindingInput
	changed    bool
	replaced   []models.HostListener
	finding    *models.ExposureFinding
	ackBy      string
	ackReason  string
	ackErr     error
	audits     []string
}

func (f *fakeRepo) ReplaceHostListeners(_ context.Context, _ string, l []models.HostListener) error {
	f.replaced = l
	return nil
}
func (f *fakeRepo) ListHostListeners(context.Context, string) ([]models.HostListener, error) {
	return f.prev, nil
}
func (f *fakeRepo) UpsertHostExposureState(context.Context, string, *models.ExposureReport) error {
	return nil
}
func (f *fakeRepo) GetHostExposureState(context.Context, string) (*models.HostExposureSurface, error) {
	return f.state, nil
}
func (f *fakeRepo) SyncExposureFindings(_ context.Context, _ string, a []database.ExposureFindingInput) (bool, error) {
	f.synced = a
	return f.changed, nil
}
func (f *fakeRepo) ListOpenExposureSubjects(context.Context, string, string) ([]string, error) {
	return f.openNew, nil
}
func (f *fakeRepo) ListExposureFindings(context.Context, models.ExposureFindingFilter) ([]models.ExposureFinding, error) {
	return nil, nil
}
func (f *fakeRepo) GetExposureFinding(context.Context, int64) (*models.ExposureFinding, error) {
	if f.finding == nil {
		return nil, sql.ErrNoRows
	}
	return f.finding, nil
}
func (f *fakeRepo) SetExposureFindingAck(_ context.Context, _ int64, by, reason string) error {
	f.ackBy, f.ackReason = by, reason
	return f.ackErr
}
func (f *fakeRepo) GetDockerContainers(context.Context, string) ([]models.DockerContainer, error) {
	return f.containers, nil
}
func (f *fakeRepo) CreateAuditLog(_ context.Context, _, action, _, _, _, _ string) (int64, error) {
	f.audits = append(f.audits, action)
	return 1, nil
}

func TestIngest_MergesRunningContainerPublishedPorts(t *testing.T) {
	repo := &fakeRepo{containers: []models.DockerContainer{
		{Name: "pg", State: "running", Ports: "0.0.0.0:5432->5432/tcp"},
		{Name: "redis", State: "exited", Ports: "0.0.0.0:6379->6379/tcp"},
	}}
	svc := NewService(repo, nil)
	if err := svc.Ingest(context.Background(), "h1", &models.ExposureReport{}); err != nil {
		t.Fatal(err)
	}
	if find(repo.synced, RuleSensitivePortExposed, "tcp/5432") == nil {
		t.Errorf("running container's published port must be evaluated: %+v", repo.synced)
	}
	if find(repo.synced, RuleSensitivePortExposed, "tcp/6379") != nil {
		t.Errorf("a stopped container publishes nothing: %+v", repo.synced)
	}
}

func TestIngest_FirstReportDoesNotFlagNewListeners(t *testing.T) {
	repo := &fakeRepo{} // state == nil: never reported
	svc := NewService(repo, nil)
	rep := &models.ExposureReport{Listeners: []models.HostListener{{Proto: "tcp", BindIP: "0.0.0.0", Port: 9999, Scope: "any"}}}
	if err := svc.Ingest(context.Background(), "h1", rep); err != nil {
		t.Fatal(err)
	}
	if find(repo.synced, RuleNewListener, "tcp/9999") != nil {
		t.Errorf("first report must not flag: %+v", repo.synced)
	}
	// Second report with an extra port: now flagged.
	repo.state = &models.HostExposureSurface{}
	repo.prev = rep.Listeners
	rep2 := &models.ExposureReport{Listeners: append(append([]models.HostListener{}, rep.Listeners...),
		models.HostListener{Proto: "tcp", BindIP: "0.0.0.0", Port: 4444, Scope: "any"})}
	_ = svc.Ingest(context.Background(), "h1", rep2)
	if find(repo.synced, RuleNewListener, "tcp/4444") == nil || find(repo.synced, RuleNewListener, "tcp/9999") != nil {
		t.Errorf("only the added port is new: %+v", repo.synced)
	}
}

func TestIngest_PublishesOnlyWhenFindingsChange(t *testing.T) {
	bus := events.NewBus()
	ch, unsub := bus.Subscribe(events.TopicExposure)
	defer unsub()
	repo := &fakeRepo{changed: false}
	svc := NewService(repo, bus)

	_ = svc.Ingest(context.Background(), "h1", &models.ExposureReport{})
	select {
	case <-ch:
		t.Fatal("no change must not publish")
	default:
	}
	repo.changed = true
	_ = svc.Ingest(context.Background(), "h1", &models.ExposureReport{})
	select {
	case <-ch:
	default:
		t.Fatal("a change must publish the exposure topic")
	}
}

func TestIngest_NilReportIsANoop(t *testing.T) {
	repo := &fakeRepo{}
	if err := NewService(repo, nil).Ingest(context.Background(), "h1", nil); err != nil || repo.synced != nil || repo.replaced != nil {
		t.Errorf("nil report must be ignored: %v", err)
	}
}

func TestAcknowledge(t *testing.T) {
	ctx := context.Background()
	repo := &fakeRepo{finding: &models.ExposureFinding{ID: 7, HostID: "h1", RuleKey: RuleAdminUIExposed, Subject: "tcp/8006"}}
	svc := NewService(repo, nil)

	err := svc.Acknowledge(ctx, 7, "alice", "1.2.3.4", "   ")
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.HTTPStatus != 400 {
		t.Fatalf("blank reason must be a 400 validation error, got %v", err)
	}
	if repo.ackBy != "" {
		t.Error("nothing must be stored without a reason")
	}

	if err := svc.Acknowledge(ctx, 7, "alice", "1.2.3.4", " Proxmox doit écouter sur 8006 "); err != nil {
		t.Fatal(err)
	}
	if repo.ackBy != "alice" || repo.ackReason != "Proxmox doit écouter sur 8006" {
		t.Errorf("stored %q / %q", repo.ackBy, repo.ackReason)
	}
	if len(repo.audits) != 1 || repo.audits[0] != "exposure_ack" {
		t.Errorf("audit log: %v", repo.audits)
	}

	repo.finding = nil
	if err := svc.Acknowledge(ctx, 99, "alice", "", "x"); !errors.As(err, &ae) || ae.HTTPStatus != 404 {
		t.Errorf("unknown finding must be 404, got %v", err)
	}

	// Resolved between the read and the write.
	repo.finding = &models.ExposureFinding{ID: 7, HostID: "h1"}
	repo.ackErr = sql.ErrNoRows
	if err := svc.Acknowledge(ctx, 7, "alice", "", "x"); !errors.As(err, &ae) || ae.HTTPStatus != 404 {
		t.Errorf("resolved finding must be 404, got %v", err)
	}
}

func TestUnacknowledge(t *testing.T) {
	repo := &fakeRepo{finding: &models.ExposureFinding{ID: 7, HostID: "h1", RuleKey: RuleSSHPasswordAuth}}
	if err := NewService(repo, nil).Unacknowledge(context.Background(), 7, "alice", ""); err != nil {
		t.Fatal(err)
	}
	if repo.ackBy != "" || len(repo.audits) != 1 || repo.audits[0] != "exposure_unack" {
		t.Errorf("unack: by=%q audits=%v", repo.ackBy, repo.audits)
	}
}

func TestListFindings_ValidatesFilters(t *testing.T) {
	svc := NewService(&fakeRepo{}, nil)
	if _, err := svc.ListFindings(context.Background(), models.ExposureFindingFilter{Status: "bogus"}); err == nil {
		t.Error("bad status must fail")
	}
	if _, err := svc.ListFindings(context.Background(), models.ExposureFindingFilter{Severity: "bogus"}); err == nil {
		t.Error("bad severity must fail")
	}
	if _, err := svc.ListFindings(context.Background(), models.ExposureFindingFilter{Status: "all", Severity: "high"}); err != nil {
		t.Errorf("valid filter: %v", err)
	}
}
