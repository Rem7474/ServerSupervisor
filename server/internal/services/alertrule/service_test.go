package alertrule

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/models"
)

type fakeRepo struct {
	rule       *models.AlertRule
	getErr     error
	created    *models.AlertRule
	updated    *models.AlertRule
	deleted    bool
	deletedBy  string
	template   *models.AlertRuleTemplate
	hostExists bool
	allHosts   []models.Host
	// missingContainerID, when set, makes DockerContainerExists report that
	// one specific container ID doesn't exist — every other ID still "exists"
	// (defaults to true otherwise, matching the old unconditional behavior).
	missingContainerID string
	// missingProxmoxKind, when set to one of connection/node/storage/guest/disk,
	// makes that one existence check report false. Empty (the default) keeps
	// every Proxmox check answering true, as before.
	missingProxmoxKind string
	// composeProjectMissing makes ComposeProjectExists report false.
	composeProjectMissing bool
	// resolveIncidentsErr makes ResolveOpenAlertIncidentsByRule fail.
	resolveIncidentsErr error
	// hostGroups are the groups GetHostGroupByID knows; any other id is
	// reported missing (sql.ErrNoRows). hostGroupErr overrides both.
	hostGroups   []models.HostGroup
	hostGroupErr error
}

func (f *fakeRepo) GetHostGroupByID(_ context.Context, id string) (*models.HostGroup, error) {
	if f.hostGroupErr != nil {
		return nil, f.hostGroupErr
	}
	for i := range f.hostGroups {
		if f.hostGroups[i].ID == id {
			g := f.hostGroups[i]
			return &g, nil
		}
	}
	return nil, sql.ErrNoRows
}

func (f *fakeRepo) ListAlertRulesAPI(context.Context) ([]models.AlertRule, error) { return nil, nil }
func (f *fakeRepo) GetAlertRuleByID(context.Context, int64) (*models.AlertRule, error) {
	return f.rule, f.getErr
}
func (f *fakeRepo) CreateAlertRule(_ context.Context, r *models.AlertRule) error {
	f.created = r
	return nil
}
func (f *fakeRepo) UpdateAlertRule(_ context.Context, r *models.AlertRule) error {
	f.updated = r
	return nil
}
func (f *fakeRepo) DeleteAlertRule(_ context.Context, _ int64, actor string) error {
	f.deleted, f.deletedBy = true, actor
	return nil
}
func (f *fakeRepo) HostExists(context.Context, string) (bool, error) { return f.hostExists, nil }
func (f *fakeRepo) DockerContainerExists(_ context.Context, containerID, _ string) (bool, error) {
	return containerID != f.missingContainerID, nil
}
func (f *fakeRepo) ComposeProjectExists(context.Context, string, string) (bool, error) {
	return !f.composeProjectMissing, nil
}
func (f *fakeRepo) ProxmoxConnectionExists(context.Context, string) (bool, error) {
	return f.missingProxmoxKind != "connection", nil
}
func (f *fakeRepo) ProxmoxNodeExists(context.Context, string) (bool, error) {
	return f.missingProxmoxKind != "node", nil
}
func (f *fakeRepo) ProxmoxStorageExists(context.Context, string) (bool, error) {
	return f.missingProxmoxKind != "storage", nil
}
func (f *fakeRepo) ProxmoxGuestExists(context.Context, string) (bool, error) {
	return f.missingProxmoxKind != "guest", nil
}
func (f *fakeRepo) UPSExists(_ context.Context, id string) (bool, error) { return id == "ups-1", nil }
func (f *fakeRepo) ListAlertUPS(context.Context) ([]models.AlertScopeOption, error) {
	return []models.AlertScopeOption{{ID: "ups-1", Label: "rack"}}, nil
}
func (f *fakeRepo) ProxmoxDiskExists(context.Context, string) (bool, error) {
	return f.missingProxmoxKind != "disk", nil
}
func (f *fakeRepo) ResolveOpenAlertIncidentsByRule(context.Context, int64) (int64, error) {
	return 0, f.resolveIncidentsErr
}
func (f *fakeRepo) ResolveAlertIncident(context.Context, int64) error             { return nil }
func (f *fakeRepo) AcknowledgeAlertIncident(context.Context, int64, string) error { return nil }
func (f *fakeRepo) CreateAlertRuleTemplate(_ context.Context, t *models.AlertRuleTemplate) error {
	t.ID = 1
	return nil
}
func (f *fakeRepo) GetAlertRuleTemplates(context.Context) ([]models.AlertRuleTemplate, error) {
	return nil, nil
}
func (f *fakeRepo) GetAlertRuleTemplateByID(_ context.Context, id int64) (*models.AlertRuleTemplate, error) {
	if f.template == nil {
		return nil, sql.ErrNoRows
	}
	return f.template, nil
}
func (f *fakeRepo) UpdateAlertRuleTemplate(context.Context, *models.AlertRuleTemplate) error {
	return nil
}
func (f *fakeRepo) DeleteAlertRuleTemplate(context.Context, int64) error { return nil }
func (f *fakeRepo) GetAlertIncidents(context.Context, int, int) ([]models.AlertIncident, error) {
	return nil, nil
}
func (f *fakeRepo) GetHost(context.Context, string) (*models.Host, error) { return &models.Host{}, nil }
func (f *fakeRepo) GetAllHosts(context.Context) ([]models.Host, error)    { return f.allHosts, nil }
func (f *fakeRepo) GetDockerContainers(context.Context, string) ([]models.DockerContainer, error) {
	return nil, nil
}
func (f *fakeRepo) GetComposeProjectsByHost(context.Context, string) ([]models.ComposeProject, error) {
	return nil, nil
}
func (f *fakeRepo) ListAlertProxmoxConnections(context.Context) ([]models.AlertScopeOption, error) {
	return nil, nil
}
func (f *fakeRepo) ListAlertProxmoxNodes(context.Context) ([]models.AlertScopeOption, error) {
	return nil, nil
}
func (f *fakeRepo) ListAlertProxmoxStorages(context.Context) ([]models.AlertScopeOption, error) {
	return nil, nil
}
func (f *fakeRepo) ListAlertProxmoxGuests(context.Context) ([]models.AlertScopeOption, error) {
	return nil, nil
}
func (f *fakeRepo) ListAlertProxmoxDisks(context.Context) ([]models.AlertScopeOption, error) {
	return nil, nil
}
func (f *fakeRepo) ListAlertDockerScopeHosts(context.Context) ([]models.AlertScopeOption, error) {
	return nil, nil
}
func (f *fakeRepo) ProxmoxConnectionName(context.Context, string) (string, error) { return "", nil }
func (f *fakeRepo) ProxmoxNodeLabelParts(context.Context, string) (string, string, error) {
	return "", "", nil
}
func (f *fakeRepo) ProxmoxStorageLabelParts(context.Context, string) (string, string, string, error) {
	return "", "", "", nil
}
func (f *fakeRepo) ProxmoxGuestLabelParts(context.Context, string) (string, string, string, string, int, error) {
	return "", "", "", "", 0, nil
}
func (f *fakeRepo) ProxmoxDiskLabelParts(context.Context, string) (string, string, string, string, error) {
	return "", "", "", "", nil
}

func newSvc(repo Repository) *Service {
	return NewService(repo, func(models.AlertRule) {}, EngineFuncs{})
}

func status(err error) int {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.HTTPStatus
	}
	return 0
}

func TestValidateMetricOperator(t *testing.T) {
	svc := newSvc(&fakeRepo{})
	if status(svc.ValidateMetricOperator("cpu", "!!")) != 400 {
		t.Error("bad operator should be 400")
	}
	if status(svc.ValidateMetricOperator("nope", ">")) != 400 {
		t.Error("bad metric should be 400")
	}
	if err := svc.ValidateMetricOperator("cpu", ">"); err != nil {
		t.Errorf("valid pair should pass, got %v", err)
	}
}

func TestValidateActions(t *testing.T) {
	svc := newSvc(&fakeRepo{})
	if status(svc.ValidateActions(&models.AlertActions{Channels: []string{"carrier-pigeon"}})) != 400 {
		t.Error("unknown channel should be 400")
	}
	if status(svc.ValidateActions(&models.AlertActions{Cooldown: -1})) != 400 {
		t.Error("negative cooldown should be 400")
	}
	if status(svc.ValidateActions(&models.AlertActions{EscalateAfterMinutes: -1})) != 400 {
		t.Error("negative escalate_after_minutes should be 400")
	}
	if err := svc.ValidateActions(&models.AlertActions{Channels: []string{"smtp", "browser"}, EscalateAfterMinutes: 30}); err != nil {
		t.Errorf("valid channels + escalation should pass, got %v", err)
	}
}

func TestCreate_RejectsBadMetricBeforeDB(t *testing.T) {
	repo := &fakeRepo{}
	_, err := newSvc(repo).Create(context.Background(), models.AlertRuleCreate{
		Name: "x", Metric: "bogus", Operator: ">", SourceType: models.AlertSourceAgent,
	})
	if status(err) != 400 {
		t.Fatalf("bad metric should be 400, got %v", err)
	}
	if repo.created != nil {
		t.Error("must not hit the DB when validation fails")
	}
}

func TestUpdate_RejectsSourceTypeChange(t *testing.T) {
	repo := &fakeRepo{rule: &models.AlertRule{ID: 1, SourceType: models.AlertSourceAgent, Metric: "cpu", Operator: ">"}}
	st := models.AlertSourceProxmox
	err := newSvc(repo).Update(context.Background(), 1, models.AlertRuleUpdate{SourceType: &st})
	if status(err) != 400 {
		t.Fatalf("source_type change should be 400, got %v", err)
	}
	if repo.updated != nil {
		t.Error("must not persist on rejected source_type change")
	}
}

func TestGet_NotFound(t *testing.T) {
	if status(mustErr(newSvc(&fakeRepo{getErr: sql.ErrNoRows}).Get(context.Background(), 9))) != 404 {
		t.Error("missing rule should be 404")
	}
}

func TestDelete_NotFound(t *testing.T) {
	if status(newSvc(&fakeRepo{getErr: sql.ErrNoRows}).Delete(context.Background(), 9, "admin")) != 404 {
		t.Error("deleting a missing rule should be 404")
	}
}

func TestDelete_PassesTheActor(t *testing.T) {
	repo := &fakeRepo{rule: &models.AlertRule{ID: 9}}
	if err := newSvc(repo).Delete(context.Background(), 9, "alice"); err != nil {
		t.Fatal(err)
	}
	if !repo.deleted || repo.deletedBy != "alice" {
		t.Errorf("deleted=%v by %q", repo.deleted, repo.deletedBy)
	}
}

func TestValidateDockerScope_MissingHost(t *testing.T) {
	svc := newSvc(&fakeRepo{hostExists: false})
	err := svc.ValidateDockerScope(context.Background(), &models.DockerMetricScope{HostID: "h1"})
	if status(err) != 400 {
		t.Errorf("missing host should be 400, got %v", err)
	}
}

func TestValidateDockerScope_MultiContainer(t *testing.T) {
	svc := newSvc(&fakeRepo{hostExists: true})
	scope := &models.DockerMetricScope{
		HostID:       "h1",
		ScopeMode:    "container",
		ContainerIDs: []string{"c1", "c2", "c3"},
	}
	if err := svc.ValidateDockerScope(context.Background(), scope); err != nil {
		t.Errorf("all containers exist, expected no error, got %v", err)
	}
}

func TestValidateDockerScope_MultiContainer_OneMissingFails(t *testing.T) {
	svc := newSvc(&fakeRepo{hostExists: true, missingContainerID: "c2"})
	scope := &models.DockerMetricScope{
		HostID:       "h1",
		ScopeMode:    "container",
		ContainerIDs: []string{"c1", "c2", "c3"},
	}
	err := svc.ValidateDockerScope(context.Background(), scope)
	if status(err) != 400 {
		t.Errorf("one missing container among several should be 400, got %v", err)
	}
}

func TestValidateDockerScope_LegacyContainerIDStillValidated(t *testing.T) {
	svc := newSvc(&fakeRepo{hostExists: true, missingContainerID: "c1"})
	scope := &models.DockerMetricScope{HostID: "h1", ScopeMode: "container", ContainerID: "c1"}
	if status(svc.ValidateDockerScope(context.Background(), scope)) != 400 {
		t.Error("a rule saved before multi-select existed (ContainerID only) must still be validated")
	}
}

func TestDockerMetricScope_EffectiveContainerIDs(t *testing.T) {
	tests := []struct {
		name  string
		scope models.DockerMetricScope
		want  []string
	}{
		{"prefers ContainerIDs when set", models.DockerMetricScope{ContainerID: "legacy", ContainerIDs: []string{"a", "b"}}, []string{"a", "b"}},
		{"falls back to legacy ContainerID", models.DockerMetricScope{ContainerID: "legacy"}, []string{"legacy"}},
		{"nil when neither is set", models.DockerMetricScope{}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.scope.EffectiveContainerIDs()
			if len(got) != len(tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("got %v, want %v", got, tt.want)
				}
			}
		})
	}
}

func mustErr(_ *models.AlertRule, err error) error { return err }
