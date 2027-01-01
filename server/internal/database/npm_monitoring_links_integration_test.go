package database_test

import (
	"context"
	"os"
	"testing"

	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/testutil"
)

// Migration 128 moves the link from the proxy host to its probe and
// certificate, and a switch that was off on one side stays off.
func TestMigration128_KeepsTheLinks(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}

	conn, err := db.CreateNPMConnection(ctx, models.NPMConnectionRequest{Name: "npm", APIURL: "https://npm.local", Identity: "a", Secret: "b"})
	if err != nil {
		t.Fatal(err)
	}
	host, err := db.UpsertNPMProxyHost(ctx, models.NPMProxyHost{
		ConnectionID: conn.ID, NPMID: 1, DomainNames: []string{"a.example.com", "b.example.com"}, SSLEnabled: true, NPMEnabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	probe, err := db.CreateUptimeProbe(ctx, models.UptimeProbe{Name: "a", Type: "http", Target: "https://a.example.com", IntervalSec: 60, TimeoutSec: 10})
	if err != nil {
		t.Fatal(err)
	}
	cert, err := db.CreateSSLCertificate(ctx, models.SSLCertificate{Name: "a", Host: "a.example.com", Port: 443, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}

	// The state before the migration: the probe was paused from its own form.
	exec(`ALTER TABLE uptime_probes DROP COLUMN npm_proxy_host_id, DROP COLUMN npm_domain`)
	exec(`ALTER TABLE ssl_certificates DROP COLUMN npm_proxy_host_id, DROP COLUMN npm_domain`)
	exec(`UPDATE npm_proxy_hosts SET monitoring_enabled=true, uptime_monitoring_enabled=true, ssl_monitoring_enabled=true,
	      uptime_probe_id=$1, ssl_certificate_id=$2`, probe.ID, cert.ID)

	migration, err := os.ReadFile("migrations/128_monitoring_each_domain.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(string(migration))

	all, err := db.ListAllNPMProxyHostsEnriched(ctx)
	if err != nil || len(all) != 1 {
		t.Fatalf("hosts = %+v, %v", all, err)
	}
	got := all[0]
	if got.UptimeMonitoringEnabled || !got.SSLMonitoringEnabled || !got.MonitoringEnabled {
		t.Errorf("switches = %v/%v/%v, want availability off and certificate on", got.UptimeMonitoringEnabled, got.SSLMonitoringEnabled, got.MonitoringEnabled)
	}
	if len(got.Monitors) != 2 {
		t.Fatalf("monitors = %+v", got.Monitors)
	}
	first, second := got.Monitors[0], got.Monitors[1]
	if first.UptimeProbeID == nil || *first.UptimeProbeID != probe.ID || first.SSLCertificateID == nil || *first.SSLCertificateID != cert.ID {
		t.Errorf("first domain = %+v, want its probe and certificate kept", first)
	}
	if second.Domain != "b.example.com" || second.UptimeProbeID != nil || second.SSLCertificateID != nil {
		t.Errorf("second domain = %+v, want nothing yet", second)
	}

	// A probe added by hand for the second domain is found, once.
	byHand, err := db.CreateUptimeProbe(ctx, models.UptimeProbe{Name: "b", Type: "http", Target: "https://b.example.com/", IntervalSec: 60, TimeoutSec: 10, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if id, err := db.FindFreeUptimeProbe(ctx, "https://b.example.com"); err != nil || id != byHand.ID {
		t.Errorf("free probe = %q, %v, want %q", id, err, byHand.ID)
	}
	if err := db.LinkUptimeProbe(ctx, byHand.ID, host.ID, "b.example.com"); err != nil {
		t.Fatal(err)
	}
	if id, err := db.FindFreeUptimeProbe(ctx, "https://b.example.com"); err != nil || id != "" {
		t.Errorf("a linked probe is offered again: %q, %v", id, err)
	}

	// Its failure is the state of the proxy host, and its name reaches the alert.
	exec(`UPDATE uptime_probes SET last_status='down' WHERE id=$1`, byHand.ID)
	all, err = db.ListAllNPMProxyHostsEnriched(ctx)
	if err != nil || all[0].UptimeStatus != "down" || *all[0].UptimeProbeID != byHand.ID {
		t.Errorf("host state = %+v, %v, want the probe that is down", all, err)
	}
	if names, err := db.ListDownProbeNames(ctx); err != nil || len(names) != 1 || names[0] != "b" {
		t.Errorf("down = %v, %v", names, err)
	}

	// A domain that left NPM keeps its history, switched off and on its own.
	if err := db.ReleaseUptimeProbe(ctx, byHand.ID); err != nil {
		t.Fatal(err)
	}
	if p, err := db.GetUptimeProbe(ctx, byHand.ID); err != nil || p.Enabled || p.NPMProxyHostID != nil {
		t.Errorf("released probe = %+v, %v", p, err)
	}
}
