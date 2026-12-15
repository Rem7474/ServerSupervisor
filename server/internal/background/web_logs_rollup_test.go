package background

import (
	"context"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/testutil"
)

func TestWebLogsRollupJobFillsRollup(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := db.RegisterHost(ctx, &models.Host{ID: "h1", Name: "edge", Hostname: "edge.local", Status: "online"}); err != nil {
		t.Fatal(err)
	}
	err := db.InsertWebLogSnapshot(ctx, "h1", &models.WebLogReport{
		Source: "npm", Traffic: &models.TrafficSummary{}, Threats: &models.ThreatSummary{},
		CollectedAt: time.Now().Add(-6 * time.Hour),
		Requests:    []models.WebRequest{{IP: "1.1.1.1", Method: "GET", Path: "/", Status: 200, Domain: "a.example"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		NewWebLogsRollupJob(db).Run(ctx)
	}()

	deadline := time.Now().Add(10 * time.Second)
	for {
		var n int
		rows, err := db.Query(ctx, `SELECT COUNT(*) FROM web_log_hourly`)
		if err == nil {
			if rows.Next() {
				_ = rows.Scan(&n)
			}
			_ = rows.Close()
		}
		if n > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("rollup job did not fill web_log_hourly")
		}
		time.Sleep(100 * time.Millisecond)
	}
	cancel()
	<-done
}
