package database_test

import (
	"context"
	"testing"

	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/testutil"
)

func TestLogDetectionRulesLifecycle(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()

	rules, err := db.ListLogDetectionRules(ctx)
	if err != nil || len(rules) != 4 {
		t.Fatalf("migration must seed 4 built-in rules, got %d (%v)", len(rules), err)
	}
	for _, r := range rules {
		if !r.Builtin || !r.Enabled {
			t.Errorf("%s: builtin=%v enabled=%v", r.Key, r.Builtin, r.Enabled)
		}
	}

	custom := models.LogDetectionRule{Key: "oom", Name: "OOM", Query: `"Out of memory"`, WindowSeconds: 600, Enabled: true}
	if created, err := db.CreateLogDetectionRule(ctx, custom); err != nil || !created {
		t.Fatalf("create: %v %v", created, err)
	}
	if created, _ := db.CreateLogDetectionRule(ctx, custom); created {
		t.Fatal("a second create with the same key must report not created")
	}
	custom.Name = "OOM killer"
	if ok, err := db.UpdateLogDetectionRule(ctx, custom); err != nil || !ok {
		t.Fatalf("update: %v %v", ok, err)
	}
	if ok, _ := db.UpdateLogDetectionRule(ctx, models.LogDetectionRule{Key: "missing", Name: "x", Query: "x", WindowSeconds: 60}); ok {
		t.Fatal("updating a missing rule must report false")
	}
	got, err := db.GetLogDetectionRule(ctx, "oom")
	if err != nil || got == nil || got.Name != "OOM killer" || got.Builtin {
		t.Fatalf("get: %+v %v", got, err)
	}
	if missing, err := db.GetLogDetectionRule(ctx, "nope"); err != nil || missing != nil {
		t.Fatalf("missing rule: %+v %v", missing, err)
	}
	if ok, _ := db.DeleteLogDetectionRule(ctx, "ssh_root_login"); ok {
		t.Fatal("a built-in rule must survive a delete")
	}
	if ok, err := db.DeleteLogDetectionRule(ctx, "oom"); err != nil || !ok {
		t.Fatalf("delete custom: %v %v", ok, err)
	}
}

func TestReplaceLogDetectionCounts(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()
	for _, id := range []string{"a", "b"} {
		if err := db.RegisterHost(ctx, &models.Host{ID: id, Name: id, Hostname: id, Status: "online"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.ReplaceLogDetectionCounts(ctx, "sudo_denied", map[string]int64{"a": 5, "b": 2}); err != nil {
		t.Fatal(err)
	}
	// The next evaluation replaces the previous one: b no longer matches.
	if err := db.ReplaceLogDetectionCounts(ctx, "sudo_denied", map[string]int64{"a": 1}); err != nil {
		t.Fatal(err)
	}
	if n, ok, _ := db.LogDetectionCount(ctx, "sudo_denied", "a"); !ok || n != 1 {
		t.Fatalf("a = %d %v, want 1 true", n, ok)
	}
	if n, ok, _ := db.LogDetectionCount(ctx, "sudo_denied", "b"); !ok || n != 0 {
		t.Fatalf("b = %d %v, want 0 true (evaluated, no match)", n, ok)
	}
	if _, ok, _ := db.LogDetectionCount(ctx, "agent_restart", "a"); ok {
		t.Fatal("a rule never evaluated must stay unknown")
	}
}

func TestHostLogActivity(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()
	if err := db.RegisterHost(ctx, &models.Host{ID: "a", Name: "a", Hostname: "a", Status: "online"}); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := db.HostLogSilenceSeconds(ctx, "a"); err != nil || ok {
		t.Fatalf("a host that never shipped logs must be unknown, got ok=%v err=%v", ok, err)
	}
	if err := db.TouchHostLogActivity(ctx, []string{"a", "not-a-host"}); err != nil {
		t.Fatalf("unregistered ids must be ignored: %v", err)
	}
	if err := db.TouchHostLogActivity(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `UPDATE host_log_activity SET last_seen = NOW() - INTERVAL '10 minutes' WHERE host_id='a'`); err != nil {
		t.Fatal(err)
	}
	secs, ok, err := db.HostLogSilenceSeconds(ctx, "a")
	if err != nil || !ok || secs < 590 || secs > 700 {
		t.Fatalf("silence = %v ok=%v err=%v, want about 600", secs, ok, err)
	}
}
