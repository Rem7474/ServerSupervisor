package npm

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/npmclient"
)

// fakeRepo is an in-memory Repository fake covering only what these tests
// exercise; every method has a working implementation so the service's real
// control flow runs against it.
type fakeRepo struct {
	connections map[string]models.NPMConnection
	hosts       map[string]models.NPMProxyHost
	probes      map[string]bool // id -> enabled
	probeRows   map[string]models.UptimeProbe
	certs       map[string]bool // id -> enabled
	certRows    map[string]models.SSLCertificate
	certEvents  []models.SSLCertificateEvent
	deletedConn string
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		connections: map[string]models.NPMConnection{},
		hosts:       map[string]models.NPMProxyHost{},
		probes:      map[string]bool{},
		probeRows:   map[string]models.UptimeProbe{},
		certs:       map[string]bool{},
		certRows:    map[string]models.SSLCertificate{},
	}
}

func (f *fakeRepo) CreateNPMConnection(context.Context, models.NPMConnectionRequest) (*models.NPMConnection, error) {
	return nil, nil
}
func (f *fakeRepo) ListNPMConnections(context.Context) ([]models.NPMConnection, error) {
	return nil, nil
}
func (f *fakeRepo) GetNPMConnectionByID(_ context.Context, id string) (*models.NPMConnection, error) {
	c := f.connections[id]
	return &c, nil
}
func (f *fakeRepo) GetEnabledNPMConnections(context.Context) ([]database.NPMConnectionFull, error) {
	return nil, nil
}
func (f *fakeRepo) GetNPMConnectionSecret(context.Context, string) (string, error) {
	return "secret", nil
}
func (f *fakeRepo) UpdateNPMConnection(_ context.Context, id string, _ models.NPMConnectionRequest) (*models.NPMConnection, error) {
	c := f.connections[id]
	return &c, nil
}
func (f *fakeRepo) DeleteNPMConnection(_ context.Context, id string) error {
	f.deletedConn = id
	delete(f.connections, id)
	for hid, h := range f.hosts {
		if h.ConnectionID == id {
			delete(f.hosts, hid)
		}
	}
	return nil
}
func (f *fakeRepo) UpdateNPMConnectionSuccess(context.Context, string) error       { return nil }
func (f *fakeRepo) UpdateNPMConnectionError(context.Context, string, string) error { return nil }

func (f *fakeRepo) UpsertNPMProxyHost(_ context.Context, h models.NPMProxyHost) (*models.NPMProxyHost, error) {
	for id, existing := range f.hosts {
		if existing.ConnectionID == h.ConnectionID && existing.NPMID == h.NPMID {
			existing.NPMEnabled = h.NPMEnabled
			existing.SSLEnabled = h.SSLEnabled
			existing.DomainNames = h.DomainNames
			existing.LocalOnly = h.LocalOnly
			f.hosts[id] = existing
			cp := existing
			return &cp, nil
		}
	}
	h.ID = h.ConnectionID + "-" + time.Now().Format("150405.000000000") + "-" + itoa(h.NPMID)
	f.hosts[h.ID] = h
	cp := h
	return &cp, nil
}
func (f *fakeRepo) ListNPMProxyHosts(_ context.Context, connectionID string) ([]models.NPMProxyHost, error) {
	var out []models.NPMProxyHost
	for _, h := range f.hosts {
		if h.ConnectionID == connectionID {
			out = append(out, h)
		}
	}
	return out, nil
}
func (f *fakeRepo) ListAllNPMProxyHostsEnriched(context.Context) ([]models.NPMProxyHostEnriched, error) {
	return nil, nil
}
func (f *fakeRepo) GetNPMProxyHostByID(_ context.Context, id string) (*models.NPMProxyHost, error) {
	h := f.hosts[id]
	return &h, nil
}
func (f *fakeRepo) UpdateNPMProxyHostLinks(_ context.Context, id string, probeID, certID *string) error {
	h := f.hosts[id]
	h.UptimeProbeID = probeID
	h.SSLCertificateID = certID
	f.hosts[id] = h
	return nil
}
func (f *fakeRepo) UpdateNPMProxyHostSettings(_ context.Context, id string, monitoring, uptime, ssl bool) error {
	h := f.hosts[id]
	h.MonitoringEnabled = monitoring
	h.UptimeMonitoringEnabled = uptime
	h.SSLMonitoringEnabled = ssl
	f.hosts[id] = h
	return nil
}
func (f *fakeRepo) UpdateNPMProxyHostNPMEnabled(_ context.Context, id string, enabled bool) error {
	h := f.hosts[id]
	h.NPMEnabled = enabled
	f.hosts[id] = h
	return nil
}
func (f *fakeRepo) GetNPMProxyHostsByConnectionNPMIDs(_ context.Context, connectionID string) (map[int]models.NPMProxyHost, error) {
	out := map[int]models.NPMProxyHost{}
	for _, h := range f.hosts {
		if h.ConnectionID == connectionID {
			out[h.NPMID] = h
		}
	}
	return out, nil
}
func (f *fakeRepo) RefreshNPMProxyHostSeen(context.Context, string, int, bool, time.Time) error {
	return nil
}

func (f *fakeRepo) CreateUptimeProbe(_ context.Context, p models.UptimeProbe) (*models.UptimeProbe, error) {
	p.ID = "probe-" + p.Name
	f.probes[p.ID] = true
	f.probeRows[p.ID] = p
	cp := p
	return &cp, nil
}
func (f *fakeRepo) GetUptimeProbe(_ context.Context, id string) (*models.UptimeProbe, error) {
	p, ok := f.probeRows[id]
	if !ok {
		return nil, errors.New("probe not found")
	}
	return &p, nil
}
func (f *fakeRepo) UpdateUptimeProbe(_ context.Context, p models.UptimeProbe) error {
	f.probeRows[p.ID] = p
	f.probes[p.ID] = p.Enabled
	return nil
}
func (f *fakeRepo) CreateSSLCertificate(_ context.Context, c models.SSLCertificate) (*models.SSLCertificate, error) {
	c.ID = "cert-" + c.Name
	f.certs[c.ID] = true
	f.certRows[c.ID] = c
	cp := c
	return &cp, nil
}
func (f *fakeRepo) GetSSLCertificate(_ context.Context, id string) (*models.SSLCertificate, error) {
	c, ok := f.certRows[id]
	if !ok {
		return nil, errors.New("cert not found")
	}
	return &c, nil
}
func (f *fakeRepo) UpdateSSLCertificate(_ context.Context, c models.SSLCertificate) error {
	existing := f.certRows[c.ID]
	existing.Name = c.Name
	existing.Host = c.Host
	existing.Port = c.Port
	existing.ServerName = c.ServerName
	existing.Enabled = c.Enabled
	f.certRows[c.ID] = existing
	f.certs[c.ID] = c.Enabled
	return nil
}
func (f *fakeRepo) UpdateSSLCertificateCheckResult(_ context.Context, c models.SSLCertificate) error {
	existing := f.certRows[c.ID]
	existing.LastCheckedAt = c.LastCheckedAt
	existing.ValidFrom = c.ValidFrom
	existing.ValidTo = c.ValidTo
	existing.Issuer = c.Issuer
	existing.Subject = c.Subject
	existing.SerialNumber = c.SerialNumber
	existing.DNSNames = c.DNSNames
	existing.LastError = c.LastError
	f.certRows[c.ID] = existing
	return nil
}
func (f *fakeRepo) InsertSSLCertificateEventIfNew(_ context.Context, ev models.SSLCertificateEvent) error {
	f.certEvents = append(f.certEvents, ev)
	return nil
}
func (f *fakeRepo) SetUptimeProbeEnabled(_ context.Context, id string, enabled bool) error {
	f.probes[id] = enabled
	if p, ok := f.probeRows[id]; ok {
		p.Enabled = enabled
		f.probeRows[id] = p
	}
	return nil
}
func (f *fakeRepo) SetSSLCertificateEnabled(_ context.Context, id string, enabled bool) error {
	f.certs[id] = enabled
	if c, ok := f.certRows[id]; ok {
		c.Enabled = enabled
		f.certRows[id] = c
	}
	return nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// TestDeleteConnection_DisablesLinkedMonitoring guards against the orphaned-cert
// regression: deleting a connection must disable every linked SSL cert / uptime
// probe, not just cascade-delete the npm_proxy_hosts rows (which SET NULL the
// link the other way, leaving the cert/probe enabled forever with no UI back to it).
func TestDeleteConnection_DisablesLinkedMonitoring(t *testing.T) {
	repo := newFakeRepo()
	repo.connections["conn1"] = models.NPMConnection{ID: "conn1"}
	repo.hosts["host1"] = models.NPMProxyHost{
		ID: "host1", ConnectionID: "conn1", NPMID: 1,
		UptimeProbeID: strPtr("probe-a"), SSLCertificateID: strPtr("cert-a"),
	}
	repo.probes["probe-a"] = true
	repo.certs["cert-a"] = true

	svc := NewService(repo)
	if err := svc.DeleteConnection(context.Background(), "conn1"); err != nil {
		t.Fatalf("DeleteConnection: %v", err)
	}

	if repo.probes["probe-a"] {
		t.Error("uptime probe should be disabled when its connection is deleted")
	}
	if repo.certs["cert-a"] {
		t.Error("SSL certificate should be disabled when its connection is deleted")
	}
	if repo.deletedConn != "conn1" {
		t.Error("connection itself should still be deleted")
	}
}

// TestRefreshSync_DisablesMonitoringForHostRemovedFromNPM guards against a host
// deleted from NPM outright (absent from the fetched list, not just Enabled=false)
// leaving its monitoring on forever, since the old loop only ever inspected hosts
// NPM still returned.
func TestRefreshSync_DisablesMonitoringForHostRemovedFromNPM(t *testing.T) {
	repo := newFakeRepo()
	repo.connections["conn1"] = models.NPMConnection{ID: "conn1", APIURL: "https://npm.local"}
	repo.hosts["host1"] = models.NPMProxyHost{
		ID: "host1", ConnectionID: "conn1", NPMID: 42,
		MonitoringEnabled: true, UptimeMonitoringEnabled: true,
		UptimeProbeID: strPtr("probe-a"),
	}
	repo.probes["probe-a"] = true

	svc := NewService(repo)
	svc.authFn = func(context.Context, string, string, string) (string, error) { return "tok", nil }
	// NPM no longer returns npm_id=42 at all (host deleted server-side in NPM).
	svc.listFn = func(context.Context, string, string) ([]npmclient.ProxyHost, error) {
		return []npmclient.ProxyHost{}, nil
	}

	if err := svc.RefreshSync(context.Background(), "conn1"); err != nil {
		t.Fatalf("RefreshSync: %v", err)
	}

	if repo.hosts["host1"].MonitoringEnabled {
		t.Error("monitoring should be cascaded off for a host no longer returned by NPM")
	}
	if repo.probes["probe-a"] {
		t.Error("linked uptime probe should be disabled once its host disappears from NPM")
	}
}

// A domain deleted from NPM must stop reading as served, monitored or not. An NPM
// that cannot be read says nothing of its hosts.
func TestRefreshSync_DisablesHostRemovedFromNPM(t *testing.T) {
	cases := []struct {
		name    string
		readErr error
		enabled bool
	}{
		{"absent from a successful read", nil, false},
		{"unreadable NPM", errors.New("boom"), true},
	}
	for _, c := range cases {
		repo := newFakeRepo()
		repo.connections["conn1"] = models.NPMConnection{ID: "conn1", APIURL: "https://npm.local"}
		repo.hosts["host1"] = models.NPMProxyHost{ID: "host1", ConnectionID: "conn1", NPMID: 42, NPMEnabled: true}

		svc := NewService(repo)
		svc.authFn = func(context.Context, string, string, string) (string, error) { return "tok", nil }
		svc.listFn = func(context.Context, string, string) ([]npmclient.ProxyHost, error) { return nil, c.readErr }

		if err := svc.RefreshSync(context.Background(), "conn1"); !errors.Is(err, c.readErr) {
			t.Fatalf("%s: RefreshSync: %v", c.name, err)
		}
		if got := repo.hosts["host1"].NPMEnabled; got != c.enabled {
			t.Errorf("%s: NPMEnabled = %v, want %v", c.name, got, c.enabled)
		}
	}
}

// What an access list says is recorded, survives a list that cannot be read, and
// goes away with the list. No host with a list, no request for them.
func TestRefreshSync_AccessLists(t *testing.T) {
	repo := newFakeRepo()
	repo.connections["conn1"] = models.NPMConnection{ID: "conn1", APIURL: "https://npm.local"}
	svc := NewService(repo)
	svc.authFn = func(context.Context, string, string, string) (string, error) { return "tok", nil }

	listID, reads := 7, 0
	var lists []npmclient.AccessList
	var listsErr error
	svc.listFn = func(context.Context, string, string) ([]npmclient.ProxyHost, error) {
		return []npmclient.ProxyHost{{ID: 1, Enabled: true, AccessListID: listID}}, nil
	}
	svc.aclFn = func(context.Context, string, string) ([]npmclient.AccessList, error) {
		reads++
		return lists, listsErr
	}
	localOnly := func(step string) bool {
		t.Helper()
		if err := svc.RefreshSync(context.Background(), "conn1"); err != nil {
			t.Fatalf("%s: RefreshSync: %v", step, err)
		}
		stored, _ := repo.GetNPMProxyHostsByConnectionNPMIDs(context.Background(), "conn1")
		return stored[1].LocalOnly
	}

	listsErr = errors.New("forbidden")
	if localOnly("new host, unreadable") {
		t.Error("a new host whose list cannot be read is not said to be local")
	}
	listsErr, lists = nil, []npmclient.AccessList{{ID: 7, Clients: []npmclient.AccessClient{{Address: "10.0.0.0/8", Directive: "allow"}}}}
	if !localOnly("local list") {
		t.Error("a local list should be recorded")
	}
	listsErr, lists = errors.New("forbidden"), nil
	if !localOnly("unreadable") {
		t.Error("the last value should survive a failed read")
	}
	listsErr = nil
	if !localOnly("list missing from the answer") {
		t.Error("the last value should survive a list left out of the answer")
	}
	listID, reads = 0, 0
	if localOnly("no list") {
		t.Error("a host without a list is not local only")
	}
	if reads != 0 {
		t.Errorf("no host has a list, yet they were read %d times", reads)
	}
}

func strPtr(s string) *string { return &s }

// TestRefreshSync_SyncsRenamedDomainToLinkedMonitoring verifies that when a
// proxy host's domain changes in NPM (e.g. bike.remcorp.fr -> plumea.remcorp.fr),
// the linked SSL certificate and uptime probe are updated to the new domain,
// stale certificate details are cleared, and a fresh check runs when enabled.
func TestRefreshSync_SyncsRenamedDomainToLinkedMonitoring(t *testing.T) {
	repo := newFakeRepo()
	repo.connections["conn1"] = models.NPMConnection{ID: "conn1", APIURL: "https://npm.local"}
	expiredAt := time.Now().Add(-150 * 24 * time.Hour)
	repo.hosts["host1"] = models.NPMProxyHost{
		ID: "host1", ConnectionID: "conn1", NPMID: 7,
		DomainNames:             []string{"bike.remcorp.fr"},
		SSLEnabled:              true,
		NPMEnabled:              true,
		MonitoringEnabled:       true,
		UptimeMonitoringEnabled: true,
		SSLMonitoringEnabled:    true,
		UptimeProbeID:           strPtr("probe-1"),
		SSLCertificateID:        strPtr("cert-1"),
	}
	repo.probeRows["probe-1"] = models.UptimeProbe{
		ID: "probe-1", Name: "bike.remcorp.fr", Target: "https://bike.remcorp.fr", Enabled: true,
	}
	repo.probes["probe-1"] = true
	repo.certRows["cert-1"] = models.SSLCertificate{
		ID:           "cert-1",
		Name:         "bike.remcorp.fr",
		Host:         "bike.remcorp.fr",
		Port:         443,
		Enabled:      true,
		Subject:      "CN=bike.remcorp.fr",
		SerialNumber: "old-serial",
		DNSNames:     []string{"bike.remcorp.fr"},
		ValidTo:      &expiredAt,
	}
	repo.certs["cert-1"] = true

	svc := NewService(repo)
	svc.authFn = func(context.Context, string, string, string) (string, error) { return "tok", nil }
	svc.listFn = func(context.Context, string, string) ([]npmclient.ProxyHost, error) {
		return []npmclient.ProxyHost{{
			ID:          7,
			DomainNames: []string{"plumea.remcorp.fr"},
			SSLForced:   true,
			Enabled:     true,
		}}, nil
	}
	freshExpiry := time.Now().Add(60 * 24 * time.Hour)
	var checkedHost string
	svc.checkCertFn = func(_ context.Context, c models.SSLCertificate) models.SSLCertificate {
		checkedHost = c.Host
		c.Subject = "CN=plumea.remcorp.fr"
		c.SerialNumber = "new-serial"
		c.DNSNames = []string{"plumea.remcorp.fr"}
		c.ValidTo = &freshExpiry
		return c
	}

	if err := svc.RefreshSync(context.Background(), "conn1"); err != nil {
		t.Fatalf("RefreshSync: %v", err)
	}

	cert := repo.certRows["cert-1"]
	if cert.Host != "plumea.remcorp.fr" || cert.Name != "plumea.remcorp.fr" {
		t.Errorf("cert host/name = %q/%q, want plumea.remcorp.fr", cert.Host, cert.Name)
	}
	if checkedHost != "plumea.remcorp.fr" {
		t.Errorf("checkCertFn called with host %q, want plumea.remcorp.fr", checkedHost)
	}
	if cert.Subject != "CN=plumea.remcorp.fr" || cert.SerialNumber != "new-serial" {
		t.Errorf("cert details not refreshed: subject=%q serial=%q", cert.Subject, cert.SerialNumber)
	}
	if len(repo.certEvents) != 1 || repo.certEvents[0].SerialNumber != "new-serial" {
		t.Errorf("expected renewal event for new-serial, got %+v", repo.certEvents)
	}

	probe := repo.probeRows["probe-1"]
	if probe.Name != "plumea.remcorp.fr" || probe.Target != "https://plumea.remcorp.fr" {
		t.Errorf("probe name/target = %q/%q, want plumea.remcorp.fr / https://plumea.remcorp.fr", probe.Name, probe.Target)
	}
}

// TestRefreshSync_DisablesSSLMonitoringWhenSSLRemovedInNPM verifies that
// removing SSL from an NPM proxy host disables its SSL monitoring and updates
// the uptime probe scheme back to http://.
func TestRefreshSync_DisablesSSLMonitoringWhenSSLRemovedInNPM(t *testing.T) {
	repo := newFakeRepo()
	repo.connections["conn1"] = models.NPMConnection{ID: "conn1", APIURL: "https://npm.local"}
	repo.hosts["host1"] = models.NPMProxyHost{
		ID: "host1", ConnectionID: "conn1", NPMID: 8,
		DomainNames:             []string{"plumea.remcorp.fr"},
		SSLEnabled:              true,
		NPMEnabled:              true,
		MonitoringEnabled:       true,
		UptimeMonitoringEnabled: true,
		SSLMonitoringEnabled:    true,
		UptimeProbeID:           strPtr("probe-1"),
		SSLCertificateID:        strPtr("cert-1"),
	}
	repo.probeRows["probe-1"] = models.UptimeProbe{
		ID: "probe-1", Name: "plumea.remcorp.fr", Target: "https://plumea.remcorp.fr", Enabled: true,
	}
	repo.probes["probe-1"] = true
	repo.certRows["cert-1"] = models.SSLCertificate{
		ID: "cert-1", Name: "plumea.remcorp.fr", Host: "plumea.remcorp.fr", Port: 443, Enabled: true,
	}
	repo.certs["cert-1"] = true

	svc := NewService(repo)
	svc.authFn = func(context.Context, string, string, string) (string, error) { return "tok", nil }
	svc.listFn = func(context.Context, string, string) ([]npmclient.ProxyHost, error) {
		return []npmclient.ProxyHost{{
			ID:          8,
			DomainNames: []string{"plumea.remcorp.fr"},
			SSLForced:   false,
			Enabled:     true,
		}}, nil
	}

	if err := svc.RefreshSync(context.Background(), "conn1"); err != nil {
		t.Fatalf("RefreshSync: %v", err)
	}

	if repo.hosts["host1"].SSLMonitoringEnabled {
		t.Error("SSLMonitoringEnabled should be disabled when SSL is removed in NPM")
	}
	if repo.certs["cert-1"] {
		t.Error("linked SSL cert should be disabled when SSL is removed in NPM")
	}
	if !repo.hosts["host1"].UptimeMonitoringEnabled || !repo.probes["probe-1"] {
		t.Error("uptime monitoring should remain enabled")
	}
	if got := repo.probeRows["probe-1"].Target; got != "http://plumea.remcorp.fr" {
		t.Errorf("probe target = %q, want http://plumea.remcorp.fr", got)
	}
}

// TestUpdateProxyHostMonitoring_ChecksUncheckedCertImmediately verifies that
// activating SSL monitoring for a host whose certificate has never been checked
// runs an immediate TLS check instead of leaving the cert in "Unknown" state
// until the next periodic worker cycle.
func TestUpdateProxyHostMonitoring_ChecksUncheckedCertImmediately(t *testing.T) {
	repo := newFakeRepo()
	repo.hosts["host1"] = models.NPMProxyHost{
		ID: "host1", ConnectionID: "conn1", NPMID: 9,
		DomainNames: []string{"plumea.remcorp.fr"},
		SSLEnabled:  true,
		NPMEnabled:  true,
	}

	svc := NewService(repo)
	expiry := time.Now().Add(45 * 24 * time.Hour)
	now := time.Now()
	called := 0
	svc.checkCertFn = func(_ context.Context, c models.SSLCertificate) models.SSLCertificate {
		called++
		c.LastCheckedAt = &now
		c.ValidTo = &expiry
		c.Subject = "CN=plumea.remcorp.fr"
		c.SerialNumber = "ser-1"
		return c
	}

	trueVal := true
	if _, err := svc.UpdateProxyHostMonitoring(context.Background(), "host1", models.NPMProxyHostUpdateRequest{
		SSLMonitoringEnabled: &trueVal,
	}); err != nil {
		t.Fatalf("UpdateProxyHostMonitoring: %v", err)
	}

	if called != 1 {
		t.Fatalf("checkCertFn called %d times, want 1", called)
	}
	cert := repo.certRows["cert-plumea.remcorp.fr"]
	if cert.Subject != "CN=plumea.remcorp.fr" || cert.LastCheckedAt == nil {
		t.Errorf("expected immediate check result persisted, got %+v", cert)
	}
}
