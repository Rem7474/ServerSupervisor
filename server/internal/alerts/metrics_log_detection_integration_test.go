package alerts_test

import (
	"context"
	"testing"

	"github.com/serversupervisor/server/internal/alerts"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/testutil"
)

func TestGetMetricValue_LogDetection(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()
	host := models.Host{ID: "h1", Name: "h1", Hostname: "h1", Status: "online"}
	if err := db.RegisterHost(ctx, &host); err != nil {
		t.Fatal(err)
	}
	rule := models.AlertRule{SourceType: models.AlertSourceAgent, Metric: "log_detection:ssh_root_login", Operator: ">", Enabled: true}

	if _, ok := alerts.GetMetricValue(ctx, db, host, rule); ok {
		t.Fatal("a rule that never ran must read as unknown, not as zero hits")
	}
	if err := db.ReplaceLogDetectionCounts(ctx, "ssh_root_login", map[string]int64{"h1": 3, "ghost": 9}); err != nil {
		t.Fatal(err)
	}
	if v, ok := alerts.GetMetricValue(ctx, db, host, rule); !ok || v != 3 {
		t.Fatalf("count = %v ok=%v, want 3 true", v, ok)
	}
	other := models.Host{ID: "h2", Name: "h2", Hostname: "h2", Status: "online"}
	if err := db.RegisterHost(ctx, &other); err != nil {
		t.Fatal(err)
	}
	if v, ok := alerts.GetMetricValue(ctx, db, other, rule); !ok || v != 0 {
		t.Fatalf("host without matches = %v ok=%v, want 0 true", v, ok)
	}
	rule.Metric = "log_detection:unknown_rule"
	if _, ok := alerts.GetMetricValue(ctx, db, host, rule); ok {
		t.Fatal("an unknown detection rule must read as unknown")
	}
}

func TestGetMetricValue_LogSilence(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()
	host := models.Host{ID: "h1", Name: "h1", Hostname: "h1", Status: "online"}
	if err := db.RegisterHost(ctx, &host); err != nil {
		t.Fatal(err)
	}
	rule := models.AlertRule{SourceType: models.AlertSourceAgent, Metric: "log_silence_seconds", Operator: ">", Enabled: true}
	if _, ok := alerts.GetMetricValue(ctx, db, host, rule); ok {
		t.Fatal("a host that never shipped logs must not read as silent")
	}
	if err := db.TouchHostLogActivity(ctx, []string{"h1"}); err != nil {
		t.Fatal(err)
	}
	if v, ok := alerts.GetMetricValue(ctx, db, host, rule); !ok || v < 0 || v > 30 {
		t.Fatalf("fresh activity = %v ok=%v, want a few seconds", v, ok)
	}
}
