package database_test

import (
	"context"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/testutil"
)

// Window totals come from the rollup for settled hours and from the raw table
// for the rest: they must equal what the raw rows alone say.
func TestWebLogWindowTotals(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()
	hostID := "totals-host"
	if err := db.RegisterHost(ctx, &models.Host{ID: hostID, Name: "edge", Hostname: "edge.local", Status: "online"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	settled := now.Add(-10 * time.Hour).Truncate(time.Hour).Add(20 * time.Minute)
	seed := func(at time.Time, reqs ...models.WebRequest) {
		t.Helper()
		if err := db.InsertWebLogSnapshot(ctx, hostID, &models.WebLogReport{
			Source: "npm", Traffic: &models.TrafficSummary{}, Threats: &models.ThreatSummary{},
			CollectedAt: at, Requests: reqs,
		}); err != nil {
			t.Fatal(err)
		}
	}
	seed(settled,
		models.WebRequest{IP: "1.1.1.1", Method: "GET", Path: "/", Status: 200, Bytes: 10, Domain: "a.example"},
		models.WebRequest{IP: "9.9.9.9", Method: "GET", Path: "/wp-login.php", Status: 404, Bytes: 5, Category: "WordPress", Blocked: true},
		models.WebRequest{IP: "9.9.9.9", Method: "GET", Path: "/.env", Status: 502, Bytes: 5, Category: "AdminPanel"},
	)
	seed(now.Add(-30*time.Minute),
		models.WebRequest{IP: "2.2.2.2", Method: "GET", Path: "/", Status: 301, Bytes: 5, Domain: "a.example"},
		models.WebRequest{IP: "8.8.8.8", Method: "GET", Path: "/admin", Status: 404, Bytes: 2, Category: "WordPress", Blocked: true},
	)

	since := now.Add(-12 * time.Hour)
	check := func(label string) {
		t.Helper()
		kpi, err := db.GetWebLogsKPIWindow(ctx, since, time.Time{}, "", "")
		if err != nil {
			t.Fatal(err)
		}
		if kpi["total_requests"].(int64) != 5 || kpi["total_bytes"].(int64) != 27 || kpi["suspicious_ips"].(int64) != 2 || kpi["ratio_5xx"].(float64) != 0.2 {
			t.Fatalf("%s kpi = %v", label, kpi)
		}
		sum, err := db.GetWebLogsSummary(ctx, since, time.Time{}, hostID, "npm")
		if err != nil {
			t.Fatal(err)
		}
		for key, want := range map[string]int64{"total_requests": 5, "total_bytes": 27, "errors_4xx": 2, "errors_5xx": 1} {
			if got := sum["traffic"].(map[string]any)[key].(int64); got != want {
				t.Errorf("%s %s = %d, want %d", label, key, got, want)
			}
		}
		traffic := sum["traffic"].(map[string]any)
		domains := traffic["top_domains"].([]map[string]any)
		if len(domains) != 2 || domains[0]["domain"] != "(unknown)" || domains[0]["hits"].(int64) != 3 ||
			domains[1]["domain"] != "a.example" || domains[1]["bytes"].(int64) != 15 ||
			domains[1]["methods"].(map[string]int64)["GET"] != 2 {
			t.Fatalf("%s top domains = %v", label, domains)
		}
		hosts := traffic["top_hosts"].([]map[string]any)
		if len(hosts) != 1 || hosts[0]["hits"].(int64) != 5 || hosts[0]["bytes"].(int64) != 27 {
			t.Fatalf("%s top hosts = %v", label, hosts)
		}
	}
	check("raw")
	if _, err := db.RefreshWebLogHourly(ctx, now); err != nil {
		t.Fatal(err)
	}
	check("rollup")

	threats, err := db.GetWebLogsThreats(ctx, since, time.Time{}, "", "")
	if err != nil || threats["blocked_ips"].(int64) != 2 {
		t.Fatalf("blocked ips = %v (%v)", threats["blocked_ips"], err)
	}

	// An upper bound stops both the rollup and the raw parts.
	kpi, err := db.GetWebLogsKPIWindow(ctx, since, now.Add(-4*time.Hour), "", "")
	if err != nil || kpi["total_requests"].(int64) != 3 {
		t.Fatalf("bounded window = %v %v", kpi, err)
	}
	// A window with no settled hour is answered from the raw rows alone.
	kpi, err = db.GetWebLogsKPIWindow(ctx, now.Add(-time.Hour), time.Time{}, "", "")
	if err != nil || kpi["total_requests"].(int64) != 2 {
		t.Fatalf("recent window = %v %v", kpi, err)
	}

	// After an upgrade the hourly rollup is ahead of the new domain one: the
	// job backfills the latter from the raw rows.
	if _, err := db.Exec(ctx, `DELETE FROM web_log_domain_hourly`); err != nil {
		t.Fatal(err)
	}
	check("domain rollup empty")
	if _, err := db.RefreshWebLogHourly(ctx, now); err != nil {
		t.Fatal(err)
	}
	var filled int
	if err := db.QueryRow(ctx, `SELECT COALESCE(SUM(requests),0) FROM web_log_domain_hourly`).Scan(&filled); err != nil || filled != 5 {
		t.Fatalf("domain backfill = %d (%v)", filled, err)
	}
	check("domain rollup backfilled")

	// A deleted host leaves no rollup behind.
	if err := db.DeleteHost(ctx, hostID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.CleanOldWebLogHourly(ctx, now); err != nil {
		t.Fatal(err)
	}
	kpi, err = db.GetWebLogsKPIWindow(ctx, since, time.Time{}, "", "")
	if err != nil || kpi["total_requests"].(int64) != 0 {
		t.Fatalf("after delete = %v %v", kpi, err)
	}
}
