package handlers_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/serversupervisor/server/internal/handlers"
	"github.com/serversupervisor/server/internal/models"
	sslsvc "github.com/serversupervisor/server/internal/services/ssl"
	uptimesvc "github.com/serversupervisor/server/internal/services/uptime"
	"github.com/serversupervisor/server/internal/testutil"
)

// Switching a linked probe or certificate from its own form moves the proxy
// host toggles with it.
func TestProbeAndCertificateFormsKeepNPMTogglesInStep(t *testing.T) {
	db, _ := testutil.NewPostgresDBWithConfig(t)
	ctx := context.Background()
	uptime := handlers.NewUptimeHandler(uptimesvc.NewService(db))
	ssl := handlers.NewSSLHandler(sslsvc.NewService(db))
	r := gin.New()
	r.PUT("/uptime/probes/:id", uptime.Update)
	r.PUT("/ssl/certificates/:id", ssl.Update)

	conn, err := db.CreateNPMConnection(ctx, models.NPMConnectionRequest{Name: "npm", APIURL: "http://npm", Identity: "a@b.c", Secret: "s"})
	if err != nil {
		t.Fatal(err)
	}
	host, err := db.UpsertNPMProxyHost(ctx, models.NPMProxyHost{ConnectionID: conn.ID, NPMID: 1, DomainNames: []string{"a.example.com", "b.example.com"}, ForwardHost: "10.0.0.1", ForwardPort: 80, SSLEnabled: true, NPMEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	probe, err := db.CreateUptimeProbe(ctx, models.UptimeProbe{Name: "a", Type: "http", Target: "https://a.example.com", IntervalSec: 60, TimeoutSec: 10})
	if err != nil {
		t.Fatal(err)
	}
	cert, err := db.CreateSSLCertificate(ctx, models.SSLCertificate{Name: "a", Host: "a.example.com", Port: 443})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.LinkUptimeProbe(ctx, probe.ID, host.ID, "a.example.com"); err != nil {
		t.Fatal(err)
	}
	if err := db.LinkSSLCertificate(ctx, cert.ID, host.ID, "a.example.com"); err != nil {
		t.Fatal(err)
	}
	// The second domain follows the same switch.
	second, err := db.CreateUptimeProbe(ctx, models.UptimeProbe{Name: "b", Type: "http", Target: "https://b.example.com", IntervalSec: 60, TimeoutSec: 10, NPMProxyHostID: &host.ID, NPMDomain: "b.example.com"})
	if err != nil {
		t.Fatal(err)
	}

	// Their pages redirect to the page of the domain, which they only know from here.
	gotProbe, err := db.GetUptimeProbe(ctx, probe.ID)
	if err != nil || gotProbe.NPMProxyHostID == nil || *gotProbe.NPMProxyHostID != host.ID || len(gotProbe.NPMProxyHostDomains) != 2 {
		t.Errorf("probe read alone = %+v (%v), want its proxy host %s", gotProbe, err, host.ID)
	}
	gotCert, err := db.GetSSLCertificate(ctx, cert.ID)
	if err != nil || gotCert.NPMProxyHostID == nil || *gotCert.NPMProxyHostID != host.ID || len(gotCert.NPMProxyHostDomains) != 2 {
		t.Errorf("certificate read alone = %+v (%v), want its proxy host %s", gotCert, err, host.ID)
	}

	expect := func(step string, monitoring, up, tls bool) {
		t.Helper()
		got, err := db.GetNPMProxyHostByID(ctx, host.ID)
		if err != nil {
			t.Fatal(err)
		}
		if b, err := db.GetUptimeProbe(ctx, second.ID); err != nil || b.Enabled != up {
			t.Errorf("%s: probe of the second domain = %+v (%v), want enabled %v", step, b, err, up)
		}
		if got.MonitoringEnabled != monitoring || got.UptimeMonitoringEnabled != up || got.SSLMonitoringEnabled != tls {
			t.Errorf("%s: monitoring/uptime/ssl = %v/%v/%v, want %v/%v/%v", step,
				got.MonitoringEnabled, got.UptimeMonitoringEnabled, got.SSLMonitoringEnabled, monitoring, up, tls)
		}
	}
	put := func(path string, body map[string]any) {
		t.Helper()
		if w := doJSON(t, r, http.MethodPut, path, body); w.Code != http.StatusOK {
			t.Fatalf("PUT %s = %d, body = %s", path, w.Code, w.Body.String())
		}
	}
	probeBody := func(enabled bool) map[string]any {
		return map[string]any{"type": "http", "name": "a", "target": "https://a.example.com", "enabled": enabled}
	}
	certBody := func(enabled bool) map[string]any {
		return map[string]any{"name": "a", "host": "a.example.com", "enabled": enabled}
	}

	put("/uptime/probes/"+probe.ID, probeBody(true))
	expect("probe on", true, true, false)
	put("/ssl/certificates/"+cert.ID, certBody(true))
	expect("certificate on", true, true, true)
	put("/uptime/probes/"+probe.ID, probeBody(false))
	expect("probe off", true, false, true)
	put("/ssl/certificates/"+cert.ID, certBody(false))
	expect("certificate off", false, false, false)
}
