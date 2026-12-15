package database_test

import (
	"context"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/testutil"
)

func TestWebLogHourlyRollup(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()
	hostID := "rollup-host"
	if err := db.RegisterHost(ctx, &models.Host{ID: hostID, Name: "edge", Hostname: "edge.local", Status: "online"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if n, err := db.RefreshWebLogHourly(ctx, now); err != nil || n != 0 {
		t.Fatalf("refresh on empty table = %d, %v; want 0, nil", n, err)
	}
	old := now.Add(-10 * time.Hour).Truncate(time.Hour).Add(20 * time.Minute)
	recent := now.Add(-30 * time.Minute)
	seed := func(at time.Time, reqs ...models.WebRequest) {
		t.Helper()
		err := db.InsertWebLogSnapshot(ctx, hostID, &models.WebLogReport{
			Source: "npm", Traffic: &models.TrafficSummary{}, Threats: &models.ThreatSummary{},
			CollectedAt: at, Requests: reqs,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	seed(old,
		models.WebRequest{IP: "1.1.1.1", Method: "GET", Path: "/", Status: 200, Bytes: 10, Domain: "a.example"},
		models.WebRequest{IP: "1.1.1.2", Method: "GET", Path: "/x", Status: 502, Bytes: 5, Domain: "a.example"},
		models.WebRequest{IP: "1.1.1.3", Method: "GET", Path: "/y", Status: 404, Bytes: 5, Domain: "a.example"},
	)
	seed(recent, models.WebRequest{IP: "2.2.2.2", Method: "GET", Path: "/", Status: 200, Bytes: 1, Domain: "a.example"})

	since := now.Add(-12 * time.Hour)

	// Before any rollup exists the hourly series is served from raw rows.
	series, err := db.GetWebLogsTimeseries(ctx, since, time.Time{}, "", "", "hour")
	if err != nil {
		t.Fatal(err)
	}
	if got := sumTotal(series); got != 4 {
		t.Fatalf("raw total = %d, want 4", got)
	}

	if n, err := db.RefreshWebLogHourly(ctx, now); err != nil || n == 0 {
		t.Fatalf("refresh = %d, %v", n, err)
	}
	// Refresh is idempotent: buckets are replaced, not summed.
	if _, err := db.RefreshWebLogHourly(ctx, now); err != nil {
		t.Fatal(err)
	}

	// Drop the raw rows of the settled hour: it must still be answered from the rollup.
	if _, err := db.Exec(ctx, `DELETE FROM web_log_requests WHERE captured_at < $1`, now.Add(-5*time.Hour)); err != nil {
		t.Fatal(err)
	}
	series, err = db.GetWebLogsTimeseries(ctx, since, time.Time{}, "", "", "hour")
	if err != nil {
		t.Fatal(err)
	}
	if got := sumTotal(series); got != 4 {
		t.Fatalf("rollup+tail total = %d, want 4", got)
	}
	var s2, s4, s5 int64
	for _, p := range series {
		s2 += p["status_2xx"].(int64)
		s4 += p["status_4xx"].(int64)
		s5 += p["status_5xx"].(int64)
	}
	if s2 != 2 || s4 != 1 || s5 != 1 {
		t.Fatalf("status split = %d/%d/%d, want 2/1/1", s2, s4, s5)
	}

	// A host filter that matches nothing reads from the rollup too.
	series, err = db.GetWebLogsTimeseries(ctx, since, time.Time{}, "other", "", "hour")
	if err != nil {
		t.Fatal(err)
	}
	if got := sumTotal(series); got != 0 {
		t.Fatalf("other host total = %d, want 0", got)
	}

	// Source filter and an explicit upper bound are honoured on the rollup path.
	series, err = db.GetWebLogsTimeseries(ctx, since, now.Add(-4*time.Hour), hostID, "npm", "hour")
	if err != nil {
		t.Fatal(err)
	}
	if got := sumTotal(series); got != 3 {
		t.Fatalf("npm source up to -4h total = %d, want 3", got)
	}
	series, err = db.GetWebLogsTimeseries(ctx, since, time.Time{}, hostID, "other-source", "hour")
	if err != nil {
		t.Fatal(err)
	}
	if got := sumTotal(series); got != 0 {
		t.Fatalf("unknown source total = %d, want 0", got)
	}

	// After a gap the job fills every missing bucket, not only the last hours.
	later := now.Add(48 * time.Hour)
	if _, err := db.RefreshWebLogHourly(ctx, later); err != nil {
		t.Fatal(err)
	}

	if _, err := db.CleanOldWebLogHourly(ctx, now.Add(500*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
}

func sumTotal(series []map[string]any) int64 {
	var n int64
	for _, p := range series {
		n += p["total"].(int64)
	}
	return n
}
