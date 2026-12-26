package database_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/testutil"
)

func registerExposureHost(t *testing.T, db *database.DB, id string) {
	t.Helper()
	if err := db.RegisterHost(context.Background(), &models.Host{ID: id, Name: id, Hostname: id + ".local", IPAddress: "10.0.0.9", Status: "online"}); err != nil {
		t.Fatalf("register host: %v", err)
	}
}

func TestReplaceHostListeners_KeepsFirstSeenAndDropsClosed(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()
	registerExposureHost(t, db, "h1")

	a := models.HostListener{Proto: "tcp", BindIP: "0.0.0.0", Port: 22, Scope: "any", PID: 1, Process: "sshd"}
	b := models.HostListener{Proto: "tcp", BindIP: "127.0.0.1", Port: 5432, Scope: "loopback"}
	if err := db.ReplaceHostListeners(ctx, "h1", []models.HostListener{a, b}); err != nil {
		t.Fatal(err)
	}
	first, _ := db.ListHostListeners(ctx, "h1")
	if len(first) != 2 || first[0].Port != 22 {
		t.Fatalf("widest scope first, got %+v", first)
	}
	firstSeen := *first[0].FirstSeen

	time.Sleep(20 * time.Millisecond)
	if err := db.ReplaceHostListeners(ctx, "h1", []models.HostListener{a}); err != nil {
		t.Fatal(err)
	}
	second, _ := db.ListHostListeners(ctx, "h1")
	if len(second) != 1 || second[0].Port != 22 {
		t.Fatalf("closed listener must disappear: %+v", second)
	}
	if !second[0].FirstSeen.Equal(firstSeen) {
		t.Errorf("first_seen must survive across reports: %v != %v", second[0].FirstSeen, firstSeen)
	}
	if !second[0].LastSeen.After(firstSeen) {
		t.Errorf("last_seen must advance")
	}
}

func TestHostExposureState_RoundTrip(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()
	registerExposureHost(t, db, "h1")

	if s, err := db.GetHostExposureState(ctx, "h1"); err != nil || s != nil {
		t.Fatalf("never reported must be (nil, nil), got %v %v", s, err)
	}
	r := &models.ExposureReport{
		Truncated:    true,
		DockerDaemon: &models.DockerDaemonExposure{TCPHosts: []string{"tcp://0.0.0.0:2375"}},
		SSHD:         &models.SSHDExposure{PasswordAuth: true, PermitRootLogin: "no"},
		HostFirewall: &models.HostFirewall{Backend: "nftables", InputPolicy: "drop", InputRules: 3},
		CollectedAt:  time.Now(),
	}
	if err := db.UpsertHostExposureState(ctx, "h1", r); err != nil {
		t.Fatal(err)
	}
	s, err := db.GetHostExposureState(ctx, "h1")
	if err != nil || s == nil {
		t.Fatalf("state: %v %v", s, err)
	}
	if !s.Truncated || s.DockerDaemon == nil || s.DockerDaemon.TCPHosts[0] != "tcp://0.0.0.0:2375" || s.SSHD == nil || !s.SSHD.PasswordAuth {
		t.Errorf("state not round-tripped: %+v", s)
	}
	if s.HostFirewall == nil || *s.HostFirewall != *r.HostFirewall {
		t.Errorf("host firewall not round-tripped: %+v", s.HostFirewall)
	}
	// Report without sshd/docker clears them.
	if err := db.UpsertHostExposureState(ctx, "h1", &models.ExposureReport{}); err != nil {
		t.Fatal(err)
	}
	s, _ = db.GetHostExposureState(ctx, "h1")
	if s.DockerDaemon != nil || s.SSHD != nil || s.HostFirewall != nil || s.Truncated {
		t.Errorf("absent sections must clear: %+v", s)
	}
}

func TestSyncExposureFindings_Lifecycle(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()
	registerExposureHost(t, db, "h1")

	pg := database.ExposureFindingInput{RuleKey: "sensitive_port_exposed", Subject: "tcp/5432", Severity: "high", Evidence: map[string]any{"port": 5432}}
	ssh := database.ExposureFindingInput{RuleKey: "ssh_password_auth", Severity: "medium", Evidence: map[string]any{}}

	changed, err := db.SyncExposureFindings(ctx, "h1", []database.ExposureFindingInput{pg, ssh})
	if err != nil || !changed {
		t.Fatalf("first sync must report a change: %v %v", changed, err)
	}
	changed, _ = db.SyncExposureFindings(ctx, "h1", []database.ExposureFindingInput{pg, ssh})
	if changed {
		t.Error("an identical sync must not report a change (no spurious WS pushes)")
	}

	open, _ := db.ListExposureFindings(ctx, models.ExposureFindingFilter{})
	if len(open) != 2 || open[0].Severity != "high" || open[0].HostName != "h1" {
		t.Fatalf("open findings ordered by severity: %+v", open)
	}
	if rank, _ := db.ExposureMaxSeverityRank(ctx, "h1"); rank != 3 {
		t.Errorf("max severity rank = %d, want 3 (high)", rank)
	}

	// Acknowledge: still listed, but no longer counts for alerting.
	if err := db.SetExposureFindingAck(ctx, open[0].ID, "alice", "needed by app"); err != nil {
		t.Fatal(err)
	}
	if rank, _ := db.ExposureMaxSeverityRank(ctx, "h1"); rank != 2 {
		t.Errorf("acked high must drop out of the rank, got %d", rank)
	}
	f, _ := db.GetExposureFinding(ctx, open[0].ID)
	if f.AcknowledgedBy != "alice" || f.AckReason != "needed by app" || f.AcknowledgedAt == nil {
		t.Errorf("ack not stored: %+v", f)
	}
	// Still acknowledged after a re-sync while the condition persists.
	_, _ = db.SyncExposureFindings(ctx, "h1", []database.ExposureFindingInput{pg, ssh})
	if f, _ = db.GetExposureFinding(ctx, open[0].ID); f.AcknowledgedBy != "alice" {
		t.Error("ack must persist while the finding stays open")
	}

	// Condition disappears -> resolved automatically.
	changed, _ = db.SyncExposureFindings(ctx, "h1", []database.ExposureFindingInput{ssh})
	if !changed {
		t.Error("resolving must report a change")
	}
	if openNow, _ := db.ListExposureFindings(ctx, models.ExposureFindingFilter{}); len(openNow) != 1 {
		t.Errorf("one open finding expected: %+v", openNow)
	}
	if resolved, _ := db.ListExposureFindings(ctx, models.ExposureFindingFilter{Status: "resolved"}); len(resolved) != 1 || resolved[0].ResolvedAt == nil {
		t.Errorf("resolved view: %+v", resolved)
	}
	if err := db.SetExposureFindingAck(ctx, open[0].ID, "alice", "x"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("acking a resolved finding must fail with ErrNoRows, got %v", err)
	}

	// Condition returns -> re-opened as new, acknowledgement cleared.
	changed, _ = db.SyncExposureFindings(ctx, "h1", []database.ExposureFindingInput{pg, ssh})
	if !changed {
		t.Error("re-opening must report a change")
	}
	if f, _ = db.GetExposureFinding(ctx, open[0].ID); f.ResolvedAt != nil || f.AcknowledgedBy != "" || f.AckReason != "" {
		t.Errorf("re-opened finding must be fresh and unacknowledged: %+v", f)
	}

	// Filters.
	if got, _ := db.ListExposureFindings(ctx, models.ExposureFindingFilter{Severity: "medium"}); len(got) != 1 {
		t.Errorf("severity filter: %+v", got)
	}
	if got, _ := db.ListExposureFindings(ctx, models.ExposureFindingFilter{HostIDs: []string{}}); len(got) != 0 {
		t.Errorf("empty host scope must see nothing: %+v", got)
	}
	if got, _ := db.ListExposureFindings(ctx, models.ExposureFindingFilter{HostIDs: []string{"other"}}); len(got) != 0 {
		t.Errorf("out-of-scope host: %+v", got)
	}
	if n, _ := db.CountOpenExposureFindings(ctx, "h1", "ssh_password_auth"); n != 1 {
		t.Errorf("count = %d", n)
	}
	if subs, _ := db.ListOpenExposureSubjects(ctx, "h1", "sensitive_port_exposed"); len(subs) != 1 || subs[0] != "tcp/5432" {
		t.Errorf("open subjects: %v", subs)
	}
}
