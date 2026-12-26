package proxmox

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/proxmoxclient"
	"github.com/serversupervisor/server/internal/pvefirewall"
	"github.com/serversupervisor/server/internal/testutil"
)

// fakeClusterServer serves a datacenter firewall with one group and records the
// write requests it accepts.
type fakeClusterServer struct {
	mu      sync.Mutex
	writes  []string
	options map[string]any
	rules   []map[string]any
	group   []map[string]any
}

func (f *fakeClusterServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	data := func(v any) {
		b, _ := json.Marshal(map[string]any{"data": v})
		_, _ = w.Write(b)
	}
	if r.Method != http.MethodGet {
		_ = r.ParseForm()
		f.writes = append(f.writes, r.Method+" "+r.URL.EscapedPath()+" "+r.PostForm.Encode())
		data(nil)
		return
	}
	switch r.URL.Path {
	case "/cluster/firewall/options":
		data(f.options)
	case "/cluster/firewall/rules":
		data(f.rules)
	case "/cluster/firewall/ipset", "/cluster/firewall/aliases":
		data([]any{})
	case "/cluster/firewall/groups":
		data([]any{map[string]any{"group": "web"}})
	case "/cluster/firewall/groups/web":
		data(f.group)
	case "/cluster/firewall/macros":
		data([]any{map[string]any{"macro": "HTTPS", "descr": "web"}})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

type clusterFixture struct {
	svc  *Service
	tgt  FirewallTarget
	db   *database.DB
	fake *fakeClusterServer
}

// newClusterFixture stores a datacenter scope matching what the fake serves,
// plus a guest scope that includes the group.
func newClusterFixture(t *testing.T) clusterFixture {
	t.Helper()
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()
	fake := &fakeClusterServer{
		options: map[string]any{"enable": 0},
		rules:   []map[string]any{{"pos": 0, "type": "in", "action": "ACCEPT", "enable": 1, "source": "+trusted", "dest": "dc/lan"}},
		group:   []map[string]any{{"pos": 0, "type": "in", "action": "ACCEPT", "enable": 1, "proto": "tcp", "dport": "443"}},
	}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	connID, err := db.CreateProxmoxConnection(ctx, models.ProxmoxConnectionRequest{
		Name: "fw", APIURL: srv.URL, TokenID: "r@pam!t", TokenSecret: "s", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	f := clusterFixture{svc: NewService(db, nil, nil), tgt: FirewallTarget{ConnectionID: connID, Kind: "cluster"}, db: db, fake: fake}
	f.svc.poller.pollFirewallScope(ctx, proxmoxclient.New(srv.URL, "r@pam!t", "s", false),
		database.ProxmoxConnectionFull{ProxmoxConnection: models.ProxmoxConnection{ID: connID, Name: "fw"}}, proxmoxclient.FirewallScope{Kind: proxmoxclient.FirewallCluster})
	one := proxmoxclient.FlexInt(1)
	guest := pvefirewall.Snapshot{
		Options: &proxmoxclient.PVEFirewallOptions{Enable: &one}, NICs: map[string]bool{"net0": true},
		Rules: []proxmoxclient.PVEFirewallRule{{Type: "group", Action: "web", Enable: 1}},
	}
	data, _ := json.Marshal(guest)
	if err := db.SavePVEFirewallSnapshot(ctx, database.PVEFirewallSnapshot{
		ConnectionID: connID, ScopeKind: "lxc", ScopeRef: "pve/101", Data: data, Hash: guest.Hash(),
	}, nil); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f clusterFixture) revision(t *testing.T) string {
	t.Helper()
	d, err := f.svc.FirewallScope(context.Background(), f.tgt.ConnectionID, "cluster", "")
	if err != nil {
		t.Fatal(err)
	}
	return d.Revision
}

func wantStatus(t *testing.T, name string, err error, code string) {
	t.Helper()
	e, ok := err.(*apperr.Error)
	if !ok || e.Code != code {
		t.Errorf("%s: err = %v, want %s", name, err, code)
	}
}

func TestFirewallSetOptions(t *testing.T) {
	f := newClusterFixture(t)
	ctx := context.Background()
	on, off := true, false

	wantStatus(t, "no field", f.svc.FirewallSetOptions(ctx, f.tgt, FirewallOptionsInput{}, Actor{}), "validation")
	wantStatus(t, "guest option", f.svc.FirewallSetOptions(ctx, f.tgt, FirewallOptionsInput{DHCP: &on}, Actor{}), "validation")
	wantStatus(t, "forward reject", f.svc.FirewallSetOptions(ctx, f.tgt, FirewallOptionsInput{PolicyForward: "REJECT"}, Actor{}), "validation")
	group := f.tgt
	group.Group = "web"
	wantStatus(t, "group", f.svc.FirewallSetOptions(ctx, group, FirewallOptionsInput{Enable: &on}, Actor{}), "validation")
	wantStatus(t, "no revision", f.svc.FirewallSetOptions(ctx, f.tgt, FirewallOptionsInput{Enable: &on}, Actor{}), "validation")
	wantStatus(t, "stale", f.svc.FirewallSetOptions(ctx, f.tgt, FirewallOptionsInput{Enable: &on, Revision: "x"}, Actor{}), "conflict")

	// The only ACCEPT rule is restricted but opens everything, so 8006 is open.
	rev := f.revision(t)
	if err := f.svc.FirewallSetOptions(ctx, f.tgt, FirewallOptionsInput{Enable: &on, Revision: rev}, Actor{Username: "a"}); err != nil {
		t.Fatal(err)
	}
	// Without such a rule, turning the firewall on asks for a confirmation.
	f.fake.rules = []map[string]any{}
	f.svc.FirewallSetOptions(ctx, f.tgt, FirewallOptionsInput{Enable: &off, Revision: "force-refresh"}, Actor{}) //nolint:errcheck // refreshes the stored view
	rev = f.revision(t)
	err := f.svc.FirewallSetOptions(ctx, f.tgt, FirewallOptionsInput{Enable: &on, Revision: rev}, Actor{})
	wantStatus(t, "lockout", err, "confirmation_required")
	if err := f.svc.FirewallSetOptions(ctx, f.tgt, FirewallOptionsInput{Enable: &on, ConfirmLockout: true, Revision: rev}, Actor{}); err != nil {
		t.Fatal(err)
	}
	if len(f.fake.writes) != 2 || !strings.Contains(f.fake.writes[1], "PUT /cluster/firewall/options enable=1") {
		t.Fatalf("writes = %v", f.fake.writes)
	}
	if st := auditStatus(t, f.db, "proxmox_firewall_options_update"); len(st) != 2 {
		t.Fatalf("audit = %v", st)
	}
}

func TestFirewallOptionValuesPerKind(t *testing.T) {
	on, off := true, false
	v, err := FirewallOptionsInput{Enable: &off, DHCP: &on, PolicyIn: "REJECT"}.values("qemu")
	if err != nil || v.Encode() != "dhcp=1&enable=0&policy_in=REJECT" {
		t.Fatalf("guest values = %q, %v", v.Encode(), err)
	}
	if v, err := (FirewallOptionsInput{NFTables: &on}).values("node"); err != nil || v.Get("nftables") != "1" {
		t.Fatalf("node values = %v, %v", v, err)
	}
	for _, c := range []struct {
		kind string
		in   FirewallOptionsInput
	}{{"node", FirewallOptionsInput{PolicyIn: "DROP"}}, {"lxc", FirewallOptionsInput{EBTables: &on}}, {"cluster", FirewallOptionsInput{PolicyIn: "NOPE"}}} {
		if _, err := c.in.values(c.kind); err == nil {
			t.Errorf("%s %+v must be refused", c.kind, c.in)
		}
	}
}

func TestFirewallObjects(t *testing.T) {
	f := newClusterFixture(t)
	ctx := context.Background()
	admin := Actor{Username: "admin"}
	alias := FirewallObjectInput{Name: "office", CIDR: "10.0.0.0/24"}

	for _, err := range []error{
		f.svc.FirewallAlias(ctx, f.tgt, FirewallCreate, alias, admin),
		f.svc.FirewallAlias(ctx, f.tgt, FirewallUpdate, alias, admin),
		f.svc.FirewallAlias(ctx, f.tgt, FirewallDelete, alias, admin),
		f.svc.FirewallIPSet(ctx, f.tgt, FirewallCreate, FirewallObjectInput{Name: "blocked"}, admin),
		f.svc.FirewallIPSet(ctx, f.tgt, FirewallDelete, FirewallObjectInput{Name: "blocked"}, admin),
		f.svc.FirewallIPSetEntry(ctx, f.tgt, "blocked", FirewallCreate, FirewallObjectInput{CIDR: "dc/office"}, admin),
		f.svc.FirewallIPSetEntry(ctx, f.tgt, "blocked", FirewallUpdate, FirewallObjectInput{CIDR: "10.0.0.1", NoMatch: true}, admin),
		f.svc.FirewallIPSetEntry(ctx, f.tgt, "blocked", FirewallDelete, FirewallObjectInput{CIDR: "10.0.0.1"}, admin),
		f.svc.FirewallIPSetEntry(ctx, f.tgt, managementIPSet, FirewallCreate, FirewallObjectInput{CIDR: "10.0.0.1"}, admin),
		f.svc.FirewallIPSetEntry(ctx, f.tgt, managementIPSet, FirewallDelete, FirewallObjectInput{CIDR: "10.0.0.1", ConfirmLockout: true}, admin),
		f.svc.FirewallGroup(ctx, f.tgt, FirewallCreate, FirewallObjectInput{Name: "db"}, admin),
		f.svc.FirewallGroup(ctx, f.tgt, FirewallDelete, FirewallObjectInput{Name: "db"}, admin),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(f.fake.writes) != 12 {
		t.Fatalf("writes = %d %v", len(f.fake.writes), f.fake.writes)
	}
	if st := auditStatus(t, f.db, "proxmox_firewall_alias_create"); len(st) != 1 || st[0] != "success" {
		t.Fatalf("audit = %v", st)
	}

	// Still referenced: by a rule (IP set, alias), by a guest (group).
	wantStatus(t, "used ipset", f.svc.FirewallIPSet(ctx, f.tgt, FirewallDelete, FirewallObjectInput{Name: "trusted"}, admin), "conflict")
	wantStatus(t, "used alias", f.svc.FirewallAlias(ctx, f.tgt, FirewallDelete, FirewallObjectInput{Name: "lan"}, admin), "conflict")
	wantStatus(t, "included group", f.svc.FirewallGroup(ctx, f.tgt, FirewallDelete, FirewallObjectInput{Name: "web"}, admin), "conflict")
	wantStatus(t, "narrow management", f.svc.FirewallIPSetEntry(ctx, f.tgt, managementIPSet, FirewallUpdate, FirewallObjectInput{CIDR: "10.0.0.1"}, admin), "confirmation_required")

	guest := FirewallTarget{ConnectionID: f.tgt.ConnectionID, Kind: "lxc", Ref: "pve/101"}
	node := FirewallTarget{ConnectionID: f.tgt.ConnectionID, Kind: "node", Ref: "pve"}
	inGroup := f.tgt
	inGroup.Group = "web"
	for name, err := range map[string]error{
		"name":            f.svc.FirewallAlias(ctx, f.tgt, FirewallCreate, FirewallObjectInput{Name: "1x", CIDR: "10.0.0.1"}, admin),
		"cidr":            f.svc.FirewallAlias(ctx, f.tgt, FirewallCreate, FirewallObjectInput{Name: "ok", CIDR: "nope"}, admin),
		"comment":         f.svc.FirewallAlias(ctx, f.tgt, FirewallCreate, FirewallObjectInput{Name: "ok", CIDR: "10.0.0.1", Comment: "a\nb"}, admin),
		"alias op":        f.svc.FirewallAlias(ctx, f.tgt, "x", alias, admin),
		"ipset name":      f.svc.FirewallIPSet(ctx, f.tgt, FirewallCreate, FirewallObjectInput{Name: "-"}, admin),
		"ipset comment":   f.svc.FirewallIPSet(ctx, f.tgt, FirewallCreate, FirewallObjectInput{Name: "ok", Comment: "a\nb"}, admin),
		"ipset op":        f.svc.FirewallIPSet(ctx, f.tgt, FirewallUpdate, FirewallObjectInput{Name: "ok"}, admin),
		"set name":        f.svc.FirewallIPSetEntry(ctx, f.tgt, "", FirewallCreate, FirewallObjectInput{CIDR: "10.0.0.1"}, admin),
		"entry cidr":      f.svc.FirewallIPSetEntry(ctx, f.tgt, "blocked", FirewallCreate, FirewallObjectInput{CIDR: "a b"}, admin),
		"entry comment":   f.svc.FirewallIPSetEntry(ctx, f.tgt, "blocked", FirewallCreate, FirewallObjectInput{CIDR: "10.0.0.1", Comment: "a\nb"}, admin),
		"entry op":        f.svc.FirewallIPSetEntry(ctx, f.tgt, "blocked", "x", FirewallObjectInput{CIDR: "10.0.0.1"}, admin),
		"group name":      f.svc.FirewallGroup(ctx, f.tgt, FirewallCreate, FirewallObjectInput{Name: "a b"}, admin),
		"group comment":   f.svc.FirewallGroup(ctx, f.tgt, FirewallCreate, FirewallObjectInput{Name: "ok", Comment: "a\nb"}, admin),
		"group op":        f.svc.FirewallGroup(ctx, f.tgt, FirewallUpdate, FirewallObjectInput{Name: "ok"}, admin),
		"group on guest":  f.svc.FirewallGroup(ctx, guest, FirewallCreate, FirewallObjectInput{Name: "ok"}, admin),
		"node object":     f.svc.FirewallIPSet(ctx, node, FirewallCreate, FirewallObjectInput{Name: "ok"}, admin),
		"object in group": f.svc.FirewallIPSet(ctx, inGroup, FirewallCreate, FirewallObjectInput{Name: "ok"}, admin),
	} {
		wantStatus(t, name, err, "validation")
	}
	if len(f.fake.writes) != 12 {
		t.Fatalf("a refused write reached PVE: %v", f.fake.writes[12:])
	}
}

func TestFirewallGroupRulesAndInclusion(t *testing.T) {
	f := newClusterFixture(t)
	ctx := context.Background()
	group := f.tgt
	group.Group = "web"

	if err := f.svc.FirewallRuleUpdate(ctx, group, 0,
		FirewallRuleInput{Type: "in", Action: "DROP", Enable: true, Proto: "tcp", Dport: "80", Revision: f.revision(t)}, Actor{}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.FirewallRuleDelete(ctx, group, 0, f.revision(t), Actor{}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.FirewallRuleCreate(ctx, f.tgt,
		FirewallRuleInput{Type: "group", Action: "web", Enable: true, Pos: new(int)}, Actor{}); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(f.fake.writes, "\n")
	for _, want := range []string{"PUT /cluster/firewall/groups/web/0", "DELETE /cluster/firewall/groups/web/0", "POST /cluster/firewall/rules action=web"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	// The stored datacenter scope still holds its own rules, not the group's.
	d, err := f.svc.FirewallScope(ctx, f.tgt.ConnectionID, "cluster", "")
	if err != nil || len(d.Snapshot.Rules) != 1 || d.Snapshot.Rules[0].Source != "+trusted" {
		t.Fatalf("cluster scope = %+v (%v)", d, err)
	}

	missing := f.tgt
	missing.Group = "nope"
	wantStatus(t, "unknown group",
		f.svc.FirewallRuleDelete(ctx, missing, 0, f.revision(t), Actor{}), "not_found")
	guestGroup := FirewallTarget{ConnectionID: f.tgt.ConnectionID, Kind: "lxc", Ref: "pve/101", Group: "web"}
	wantStatus(t, "group on guest", f.svc.FirewallRuleCreate(ctx, guestGroup, FirewallRuleInput{Type: "in", Action: "ACCEPT"}, Actor{}), "validation")
	for name, in := range map[string]FirewallRuleInput{
		"group name":       {Type: "group", Action: "a b"},
		"group with match": {Type: "group", Action: "web", Dport: "22"},
		"group iface":      {Type: "group", Action: "web", Iface: "net0"},
		"group comment":    {Type: "group", Action: "web", Comment: "a\nb"},
	} {
		wantStatus(t, name, f.svc.FirewallRuleCreate(ctx, f.tgt, in, Actor{}), "validation")
	}
	wantStatus(t, "nested", f.svc.FirewallRuleCreate(ctx, group, FirewallRuleInput{Type: "group", Action: "web"}, Actor{}), "validation")
}

// A group included by the datacenter is held to the host lockout checks.
func TestFirewallGroupUsedByHostIsSensitive(t *testing.T) {
	f := newClusterFixture(t)
	f.fake.rules = []map[string]any{{"pos": 0, "type": "group", "action": "web", "enable": 1}}
	ctx := context.Background()
	f.svc.poller.pollFirewallScope(ctx, proxmoxclient.New(connURL(t, f.db, f.tgt), "r@pam!t", "s", false),
		database.ProxmoxConnectionFull{ProxmoxConnection: models.ProxmoxConnection{ID: f.tgt.ConnectionID}}, proxmoxclient.FirewallScope{Kind: proxmoxclient.FirewallCluster})
	group := f.tgt
	group.Group = "web"
	err := f.svc.FirewallRuleCreate(ctx, group, FirewallRuleInput{Type: "in", Action: "DROP", Enable: true}, Actor{})
	wantStatus(t, "drop all in a host group", err, "validation")
}

func TestFirewallPreview(t *testing.T) {
	f := newClusterFixture(t)
	ctx := context.Background()
	// The datacenter firewall must be on for a guest to filter anything.
	f.fake.options = map[string]any{"enable": 1}
	f.svc.poller.pollFirewallScope(ctx, proxmoxclient.New(connURL(t, f.db, f.tgt), "r@pam!t", "s", false),
		database.ProxmoxConnectionFull{ProxmoxConnection: models.ProxmoxConnection{ID: f.tgt.ConnectionID}}, proxmoxclient.FirewallScope{Kind: proxmoxclient.FirewallCluster})
	guest := FirewallTarget{ConnectionID: f.tgt.ConnectionID, Kind: "lxc", Ref: "pve/101"}
	in := FirewallPreviewInput{
		Rule: FirewallRuleInput{Type: "in", Action: "ACCEPT", Enable: true, Proto: "tcp", Dport: "22"},
		Src:  "192.0.2.1", Proto: "tcp", DPort: 22,
	}
	out, err := f.svc.FirewallPreview(ctx, guest, in)
	if err != nil || out.Before.Result != pvefirewall.ResultDenied || out.After.Result != pvefirewall.ResultAllowed {
		t.Fatalf("new guest rule: %+v %v", out, err)
	}

	// Inside the group the guest includes: rewriting its HTTPS rule.
	group := f.tgt
	group.Group = "web"
	zero := 0
	in = FirewallPreviewInput{
		Rule: FirewallRuleInput{Type: "in", Action: "DROP", Enable: true, Proto: "tcp", Dport: "443"}, EditPos: &zero,
		Guest: "pve/101", Src: "192.0.2.1", Proto: "tcp", DPort: 443,
	}
	out, err = f.svc.FirewallPreview(ctx, group, in)
	if err != nil || out.Before.Result != pvefirewall.ResultAllowed || out.After.Result != pvefirewall.ResultDenied {
		t.Fatalf("group edit: %+v %v", out, err)
	}
	// The preview writes nothing and leaves the stored view alone.
	if len(f.fake.writes) != 0 {
		t.Fatalf("writes = %v", f.fake.writes)
	}

	bad := 5
	in.EditPos = &bad
	wantStatus(t, "position", func() error { _, err := f.svc.FirewallPreview(ctx, group, in); return err }(), "not_found")
	in.EditPos = nil
	missing := group
	missing.Group = "nope"
	wantStatus(t, "group", func() error { _, err := f.svc.FirewallPreview(ctx, missing, in); return err }(), "not_found")
	wantStatus(t, "host scope", func() error { _, err := f.svc.FirewallPreview(ctx, f.tgt, in); return err }(), "validation")
	in.Src = "nope"
	wantStatus(t, "source", func() error { _, err := f.svc.FirewallPreview(ctx, group, in); return err }(), "validation")
	in.Rule.Action = "NOPE"
	wantStatus(t, "rule", func() error { _, err := f.svc.FirewallPreview(ctx, group, in); return err }(), "validation")
}

func TestFirewallMacros(t *testing.T) {
	f := newClusterFixture(t)
	out, err := f.svc.FirewallMacros(context.Background(), f.tgt.ConnectionID)
	if err != nil || len(out) != 1 || out[0].Macro != "HTTPS" {
		t.Fatalf("macros = %+v %v", out, err)
	}
	_, err = f.svc.FirewallMacros(context.Background(), "00000000-0000-0000-0000-000000000000")
	wantStatus(t, "unknown", err, "not_found")
}
