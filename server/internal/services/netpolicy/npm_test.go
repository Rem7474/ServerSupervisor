package netpolicy

import (
	"context"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
)

type fakeNPM struct {
	conns []models.NPMConnection
	hosts map[string][]models.NPMProxyHost
	local []models.Host
	topo  *models.NetworkTopologyConfig
}

func (f *fakeNPM) ListNPMConnections(context.Context) ([]models.NPMConnection, error) {
	return f.conns, nil
}
func (f *fakeNPM) ListNPMProxyHosts(_ context.Context, id string) ([]models.NPMProxyHost, error) {
	return f.hosts[id], nil
}
func (f *fakeNPM) GetAllHosts(context.Context) ([]models.Host, error) { return f.local, nil }
func (f *fakeNPM) GetNetworkTopologyConfig(context.Context) (*models.NetworkTopologyConfig, error) {
	return f.topo, nil
}

func ph(id, domain, fwd string, port int, enabled bool) models.NPMProxyHost {
	return models.NPMProxyHost{ID: id, ConnectionID: "c1", DomainNames: []string{domain}, ForwardHost: fwd, ForwardPort: port, NPMEnabled: enabled}
}

// npmSetup builds a service where apps holds 10.0.0.0/24 and admin holds 10.0.9.0/24.
func npmSetup(t *testing.T) (*Service, *fakeRepo, *fakeNPM, *time.Time) {
	t.Helper()
	repo := newFake()
	repo.zones["apps"].NPMAllowed = true
	repo.zones["apps"].Members = []database.NetworkZoneMember{{Kind: "cidr", Ref: "10.0.0.0/24"}}
	repo.zones["admin"].NPMAllowed = true // even so, admin must never be automatic
	repo.zones["admin"].Members = []database.NetworkZoneMember{{Kind: "cidr", Ref: "10.0.9.0/24"}}
	repo.zones["iot"].Members = []database.NetworkZoneMember{{Kind: "ip", Ref: "10.0.5.5"}}
	src := fakeNPM{
		conns: []models.NPMConnection{{ID: "c1", APIURL: "http://10.0.1.100:81", Enabled: true}},
		hosts: map[string][]models.NPMProxyHost{},
		local: []models.Host{{ID: "h1", Name: "Wiki", Hostname: "wiki-ct", IPAddress: "10.0.0.20"}},
	}
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	svc := NewService(repo)
	svc.now = func() time.Time { return now }
	svc.EnableNPM(&src, nil, 30*time.Minute)
	return svc, repo, &src, &now
}

func flowByOwner(repo *fakeRepo, owner string) *database.NetworkFlowRule {
	for _, f := range repo.flows {
		if f.Owner == owner {
			return f
		}
	}
	return nil
}

func TestSyncNPMDecidesActiveOrPending(t *testing.T) {
	svc, repo, src, _ := npmSetup(t)
	src.hosts["c1"] = []models.NPMProxyHost{
		ph("ok", "wiki.example.org", "10.0.0.10", 8080, true),      // apps, NPM allowed: active
		ph("byname", "wiki2.example.org", "wiki-ct", 3000, true),   // resolved through the host inventory
		ph("admin", "pve.example.org", "10.0.9.2", 8006, true),     // admin zone: pending
		ph("sens", "db.example.org", "10.0.0.11", 5432, true),      // sensitive port: pending
		ph("iot", "mqtt.example.org", "10.0.5.5", 8123, true),      // zone not NPM-allowed: pending
		ph("none", "lost.example.org", "10.0.7.7", 80, true),       // no zone: pending
		ph("off", "off.example.org", "10.0.0.12", 80, false),       // disabled: no flow
		ph("ghost", "ghost.example.org", "no-such-host", 80, true), // unresolved
		ph("badport", "bad.example.org", "10.0.0.13", 0, true),     // invalid port: unresolved
	}
	res, err := svc.SyncNPM(context.Background(), admin)
	if err != nil {
		t.Fatal(err)
	}
	if res.Created != 6 || res.Pending != 4 || len(res.Unresolved) != 2 {
		t.Fatalf("res=%+v", res)
	}
	for owner, wantStatus := range map[string]string{
		"npm:ok": "active", "npm:byname": "active", "npm:admin": "pending",
		"npm:sens": "pending", "npm:iot": "pending", "npm:none": "pending",
	} {
		f := flowByOwner(repo, owner)
		if f == nil || f.Status != wantStatus || f.Enabled != (wantStatus == "active") {
			t.Errorf("%s: %+v", owner, f)
		}
	}
	if f := flowByOwner(repo, "npm:off"); f != nil {
		t.Fatal("a disabled proxy host must not open a flow")
	}
	f := flowByOwner(repo, "npm:ok")
	if f.SrcRef != "10.0.1.100" || f.DstRef != "10.0.0.10" || f.Ports != "8080" || f.Proto != "tcp" || f.Origin != "npm" {
		t.Fatalf("flow: %+v", f)
	}
	if flowByOwner(repo, "npm:byname").DstRef != "10.0.0.20" {
		t.Fatal("name not resolved through the inventory")
	}
	if svc.LastNPMSync() != res {
		t.Fatal("last result not kept")
	}
	// Every creation is audited, with the dedicated action.
	n := 0
	for _, a := range repo.audits {
		if a == "netpolicy_npm_derived:success" {
			n++
		}
	}
	if n != 6 {
		t.Fatalf("audits=%v", repo.audits)
	}
}

func TestSyncNPMIsIdempotentAndFollowsChanges(t *testing.T) {
	svc, repo, src, _ := npmSetup(t)
	src.hosts["c1"] = []models.NPMProxyHost{ph("a", "a.example.org", "10.0.0.10", 8080, true)}
	ctx := context.Background()
	if _, err := svc.SyncNPM(ctx, admin); err != nil {
		t.Fatal(err)
	}
	res, _ := svc.SyncNPM(ctx, admin)
	if res.Created+res.Updated+res.Removed != 0 || len(repo.flows) != 1 {
		t.Fatalf("second sync must be a no-op: %+v", res)
	}

	// The port changes: the rule follows.
	src.hosts["c1"][0].ForwardPort = 9090
	res, _ = svc.SyncNPM(ctx, admin)
	if res.Updated != 1 || flowByOwner(repo, "npm:a").Ports != "9090" {
		t.Fatalf("res=%+v flow=%+v", res, flowByOwner(repo, "npm:a"))
	}

	// The backend moves to the admin zone: an earlier approval no longer
	// stands, the flow goes back to pending.
	src.hosts["c1"][0].ForwardHost = "10.0.9.7"
	res, _ = svc.SyncNPM(ctx, admin)
	f := flowByOwner(repo, "npm:a")
	if f.Status != "pending" || f.Enabled || res.Pending != 1 {
		t.Fatalf("f=%+v res=%+v", f, res)
	}
}

func TestSyncNPMKeepsApprovalWhileTargetIsUnchanged(t *testing.T) {
	svc, repo, src, _ := npmSetup(t)
	src.hosts["c1"] = []models.NPMProxyHost{ph("s", "s.example.org", "10.0.0.11", 5432, true)}
	ctx := context.Background()
	_, _ = svc.SyncNPM(ctx, admin)
	f := flowByOwner(repo, "npm:s")
	if f.Status != "pending" {
		t.Fatalf("expected pending, got %+v", f)
	}
	if _, err := svc.ApproveFlow(ctx, admin, f.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SyncNPM(ctx, admin); err != nil {
		t.Fatal(err)
	}
	if got := flowByOwner(repo, "npm:s"); got.Status != "active" || !got.Enabled {
		t.Fatalf("an approval must survive a sync that changes nothing: %+v", got)
	}
}

func TestSyncNPMGracePeriodThenRemoval(t *testing.T) {
	svc, repo, src, now := npmSetup(t)
	src.hosts["c1"] = []models.NPMProxyHost{ph("a", "a.example.org", "10.0.0.10", 8080, true)}
	ctx := context.Background()
	_, _ = svc.SyncNPM(ctx, admin)

	// Disabled in NPM: scheduled for removal, not removed.
	src.hosts["c1"][0].NPMEnabled = false
	res, _ := svc.SyncNPM(ctx, admin)
	f := flowByOwner(repo, "npm:a")
	if res.Removed != 0 || f == nil || f.ExpiresAt == nil || !f.ExpiresAt.Equal(now.Add(30*time.Minute)) {
		t.Fatalf("res=%+v f=%+v", res, f)
	}
	// Re-enabled within the grace: removal cancelled.
	src.hosts["c1"][0].NPMEnabled = true
	_, _ = svc.SyncNPM(ctx, admin)
	if f = flowByOwner(repo, "npm:a"); f.ExpiresAt != nil {
		t.Fatalf("removal not cancelled: %+v", f)
	}
	// Gone for good: scheduled, still there, then removed after the grace.
	src.hosts["c1"] = nil
	_, _ = svc.SyncNPM(ctx, admin)
	*now = now.Add(10 * time.Minute)
	if res, _ = svc.SyncNPM(ctx, admin); res.Removed != 0 || flowByOwner(repo, "npm:a") == nil {
		t.Fatalf("removed during the grace: %+v", res)
	}
	*now = now.Add(25 * time.Minute)
	if res, _ = svc.SyncNPM(ctx, admin); res.Removed != 1 || flowByOwner(repo, "npm:a") != nil {
		t.Fatalf("not removed after the grace: %+v", res)
	}
}

func TestSyncNPMNeverTouchesOtherOrigins(t *testing.T) {
	svc, repo, src, _ := npmSetup(t)
	repo.flows["m"] = &database.NetworkFlowRule{ID: "m", Origin: "manual", Owner: "npm:fake"}
	repo.flows["o"] = &database.NetworkFlowRule{ID: "o", Origin: "npm", Owner: "someone"}
	src.hosts["c1"] = nil
	_, _ = svc.SyncNPM(context.Background(), admin)
	if repo.flows["m"] == nil || repo.flows["m"].ExpiresAt != nil || repo.flows["o"].ExpiresAt != nil {
		t.Fatal("a flow not derived from a proxy host must be left alone")
	}
}

func TestSyncNPMResolverFallbackAndDisabledConnection(t *testing.T) {
	svc, repo, src, _ := npmSetup(t)
	svc.EnableNPM(src, func(_ context.Context, name string) (netip.Addr, bool) {
		if name == "dns-only" {
			return netip.MustParseAddr("10.0.0.40"), true
		}
		return netip.Addr{}, false
	}, 0)
	src.hosts["c1"] = []models.NPMProxyHost{ph("d", "d.example.org", "dns-only", 80, true)}
	_, _ = svc.SyncNPM(context.Background(), admin)
	if f := flowByOwner(repo, "npm:d"); f == nil || f.DstRef != "10.0.0.40" {
		t.Fatalf("resolver fallback: %+v", f)
	}
	// A disabled NPM connection contributes nothing: its flows are scheduled out.
	src.conns[0].Enabled = false
	_, _ = svc.SyncNPM(context.Background(), admin)
	if f := flowByOwner(repo, "npm:d"); f.ExpiresAt == nil {
		t.Fatal("flows of a disabled connection must be scheduled for removal")
	}
}

func TestSyncNPMUnknownNPMAddressIsReported(t *testing.T) {
	svc, repo, src, _ := npmSetup(t)
	src.conns[0].APIURL = "http://npm.local:81" // not an address, no linked host
	src.hosts["c1"] = []models.NPMProxyHost{ph("a", "a.example.org", "10.0.0.10", 80, true)}
	res, _ := svc.SyncNPM(context.Background(), admin)
	if len(res.Unresolved) != 1 || len(repo.flows) != 0 {
		t.Fatalf("res=%+v flows=%d", res, len(repo.flows))
	}
	// Linked host provides the address.
	hid := "h1"
	src.conns[0].HostID = &hid
	res, _ = svc.SyncNPM(context.Background(), admin)
	if len(res.Unresolved) != 0 || flowByOwner(repo, "npm:a").SrcRef != "10.0.0.20" {
		t.Fatalf("res=%+v", res)
	}
}

func TestSyncNPMFallsBackToTopologyProxyAddress(t *testing.T) {
	svc, repo, src, _ := npmSetup(t)
	src.conns[0].APIURL = "http://npm.local:81" // a name: no address of its own
	src.hosts["c1"] = []models.NPMProxyHost{ph("a", "a.example.org", "10.0.0.10", 80, true)}
	src.topo = &models.NetworkTopologyConfig{RootIP: "10.0.1.50"}
	res, _ := svc.SyncNPM(context.Background(), admin)
	if len(res.Unresolved) != 0 || flowByOwner(repo, "npm:a").SrcRef != "10.0.1.50" {
		t.Fatalf("typed proxy IP not used: %+v", res)
	}
	// A linked topology host wins over the typed address.
	src.topo = &models.NetworkTopologyConfig{RootIP: "10.0.1.50", RootHostID: "h1"}
	_, _ = svc.SyncNPM(context.Background(), admin)
	if got := flowByOwner(repo, "npm:a").SrcRef; got != "10.0.0.20" {
		t.Fatalf("SrcRef = %s, want the linked host's address", got)
	}
	// The connection's own address still takes precedence.
	src.conns[0].APIURL = "http://10.0.1.100:81"
	_, _ = svc.SyncNPM(context.Background(), admin)
	if got := flowByOwner(repo, "npm:a").SrcRef; got != "10.0.1.100" {
		t.Fatalf("SrcRef = %s, want the API URL address", got)
	}
}

func TestSyncNPMUnresolvedNamesTheMissingAddress(t *testing.T) {
	svc, _, src, _ := npmSetup(t)
	src.hosts["c1"] = []models.NPMProxyHost{
		ph("a", "a.example.org", "no-such-host", 80, true),
		ph("b", "b.example.org", "10.0.0.10", 0, true),
	}
	res, _ := svc.SyncNPM(context.Background(), admin)
	got := strings.Join(res.Unresolved, "|")
	for _, want := range []string{"a.example.org (backend « no-such-host » introuvable)", "b.example.org (port 0 invalide)"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %q", want, got)
		}
	}
	src.conns[0].APIURL = "http://npm.local:81"
	res, _ = svc.SyncNPM(context.Background(), admin)
	if !strings.Contains(strings.Join(res.Unresolved, "|"), "a.example.org (adresse de NPM inconnue)") {
		t.Fatalf("unresolved = %v", res.Unresolved)
	}
}

func TestDNSResolverResolvesLiteralAndRejectsUnknown(t *testing.T) {
	r := DNSResolver()
	if a, ok := r(context.Background(), "127.0.0.1"); !ok || a.String() != "127.0.0.1" {
		t.Fatalf("literal: %v %v", a, ok)
	}
	if _, ok := r(context.Background(), "no-such-host.invalid"); ok {
		t.Fatal("an unresolvable name must not yield an address")
	}
}

func TestSyncNPMNotConfigured(t *testing.T) {
	if _, err := NewService(newFake()).SyncNPM(context.Background(), admin); status(err) != 400 {
		t.Fatalf("got %v", err)
	}
}

func TestZoneOfPrefersExactThenMostSpecificCIDR(t *testing.T) {
	zones := []database.NetworkZone{
		{Key: "wide", Members: []database.NetworkZoneMember{{Kind: "cidr", Ref: "10.0.0.0/8"}}},
		{Key: "narrow", Members: []database.NetworkZoneMember{{Kind: "cidr", Ref: "10.0.1.0/24"}}},
		{Key: "exact", Members: []database.NetworkZoneMember{{Kind: "ip", Ref: "10.0.1.9"}}},
		{Key: "byhost", Members: []database.NetworkZoneMember{{Kind: "host", Ref: "h9"}}},
	}
	idx := newZoneIndex(zones, []models.Host{{ID: "h9", IPAddress: "10.0.1.77"}})
	for ip, want := range map[string]string{"10.0.1.9": "exact", "10.0.1.5": "narrow", "10.2.0.1": "wide", "10.0.1.77": "byhost", "192.168.0.1": ""} {
		z := idx.zoneOf(netip.MustParseAddr(ip))
		got := ""
		if z != nil {
			got = z.Key
		}
		if got != want {
			t.Errorf("%s: want %q got %q", ip, want, got)
		}
	}
}

func TestAutoSyncNPMWaitsForAPolicy(t *testing.T) {
	ctx := context.Background()
	svc, repo, src, _ := npmSetup(t)
	src.hosts["c1"] = []models.NPMProxyHost{ph("a", "a.example.org", "10.0.0.10", 80, true)}

	// No zone has a member yet: nothing is derived, nothing is stored.
	for _, z := range repo.zones {
		z.Members = nil
	}
	if err := svc.AutoSyncNPM(ctx); err != nil || len(repo.flows) != 0 || svc.LastNPMSync() != nil {
		t.Fatalf("flows=%d err=%v", len(repo.flows), err)
	}
	// Once a zone has a member, the sync runs.
	repo.zones["apps"].Members = []database.NetworkZoneMember{{Kind: "cidr", Ref: "10.0.0.0/24"}}
	if err := svc.AutoSyncNPM(ctx); err != nil || len(repo.flows) != 1 {
		t.Fatalf("flows=%d err=%v", len(repo.flows), err)
	}
	// Not wired: a no-op, never an error.
	if err := NewService(newFake()).AutoSyncNPM(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestSyncNPMResolvesProxmoxGuestNames(t *testing.T) {
	svc, repo, src, _ := npmSetup(t)
	calls := 0
	svc.SetGuestLister(func(context.Context) ([]models.NetworkProxmoxGuestIP, error) {
		calls++
		return []models.NetworkProxmoxGuestIP{
			{Name: "Paperless", IPAddresses: []string{"fd00::1", "10.0.0.50"}},
			{Name: "twin", IPAddresses: []string{"10.0.0.51"}},
			{Name: "twin", IPAddresses: []string{"10.0.0.52"}},
		}, nil
	})
	src.hosts["c1"] = []models.NPMProxyHost{
		ph("g", "g.example.org", "paperless", 8000, true),
		ph("t", "t.example.org", "twin", 8000, true),
	}
	res, err := svc.SyncNPM(context.Background(), admin)
	if err != nil {
		t.Fatal(err)
	}
	if f := flowByOwner(repo, "npm:g"); f == nil || f.DstRef != "10.0.0.50" {
		t.Fatalf("guest name not resolved: %+v", f)
	}
	if flowByOwner(repo, "npm:t") != nil || len(res.Unresolved) != 1 {
		t.Fatalf("an ambiguous guest name must stay unresolved: %+v", res)
	}
	if calls != 1 {
		t.Errorf("guest inventory read %d times, want once per sync", calls)
	}

	// An address literal or a known host never reads the live inventory.
	calls = 0
	src.hosts["c1"] = []models.NPMProxyHost{ph("h", "h.example.org", "wiki-ct", 80, true)}
	_, _ = svc.SyncNPM(context.Background(), admin)
	if calls != 0 {
		t.Errorf("inventory read without need")
	}

	// An unreachable Proxmox leaves the name unresolved instead of failing.
	svc.SetGuestLister(func(context.Context) ([]models.NetworkProxmoxGuestIP, error) { return nil, context.DeadlineExceeded })
	src.hosts["c1"] = []models.NPMProxyHost{ph("x", "x.example.org", "paperless", 80, true)}
	if res, err = svc.SyncNPM(context.Background(), admin); err != nil || len(res.Unresolved) != 1 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}
