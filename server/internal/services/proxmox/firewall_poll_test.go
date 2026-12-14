package proxmox

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/proxmoxclient"
	"github.com/serversupervisor/server/internal/pvefirewall"
	"github.com/serversupervisor/server/internal/testutil"
)

// fakeFirewall serves canned firewall data per scope reference and fails the
// scopes listed in errs.
type fakeFirewall struct {
	rules map[string][]proxmoxclient.PVEFirewallRule
	errs  map[string]error
	calls []string
}

func (f *fakeFirewall) key(s proxmoxclient.FirewallScope) string {
	return string(s.Kind) + ":" + scopeRef(s)
}

func (f *fakeFirewall) GetFirewallOptions(s proxmoxclient.FirewallScope) (*proxmoxclient.PVEFirewallOptions, error) {
	f.calls = append(f.calls, f.key(s))
	if err := f.errs[f.key(s)]; err != nil {
		return nil, err
	}
	on := proxmoxclient.FlexInt(1)
	return &proxmoxclient.PVEFirewallOptions{Enable: &on, PolicyIn: "DROP", Digest: "volatile"}, nil
}

func (f *fakeFirewall) GetFirewallRules(s proxmoxclient.FirewallScope) ([]proxmoxclient.PVEFirewallRule, error) {
	return f.rules[f.key(s)], nil
}

func (f *fakeFirewall) GetFirewallIPSets(proxmoxclient.FirewallScope) ([]proxmoxclient.PVEFirewallIPSet, error) {
	return nil, nil
}

func (f *fakeFirewall) GetFirewallAliases(proxmoxclient.FirewallScope) ([]proxmoxclient.PVEFirewallAlias, error) {
	return nil, nil
}

func (f *fakeFirewall) GetLXCConfig(node string, vmid int) (map[string]any, error) {
	return map[string]any{"net0": "name=eth0,bridge=vmbr0,firewall=1,ip=dhcp", "net1": "name=eth1,bridge=vmbr1", "memory": 512}, nil
}

func (f *fakeFirewall) GetVMConfig(node string, vmid int) (map[string]any, error) {
	return nil, errors.New("vm config unavailable")
}

func (f *fakeFirewall) GetFirewallGroups() ([]proxmoxclient.PVEFirewallGroup, error) { return nil, nil }

func TestScopeRef(t *testing.T) {
	cases := map[string]proxmoxclient.FirewallScope{
		"":        {Kind: proxmoxclient.FirewallCluster},
		"pve":     {Kind: proxmoxclient.FirewallNode, Node: "pve"},
		"pve/101": {Kind: proxmoxclient.FirewallLXC, Node: "pve", VMID: 101},
		"pve/200": {Kind: proxmoxclient.FirewallQEMU, Node: "pve", VMID: 200},
	}
	for want, scope := range cases {
		if got := scopeRef(scope); got != want {
			t.Errorf("%+v: want %q got %q", scope, want, got)
		}
	}
}

func TestCollectFirewallSkipsObjectsWhereAbsent(t *testing.T) {
	f := &fakeFirewall{}
	snap, err := collectFirewall(f, proxmoxclient.FirewallScope{Kind: proxmoxclient.FirewallNode, Node: "pve"})
	if err != nil || snap.Options == nil {
		t.Fatalf("snap=%+v err=%v", snap, err)
	}
	boom := errors.New("boom")
	f.errs = map[string]error{"lxc:pve/1": boom}
	if _, err := collectFirewall(f, proxmoxclient.FirewallScope{Kind: proxmoxclient.FirewallLXC, Node: "pve", VMID: 1}); !errors.Is(err, boom) {
		t.Fatalf("collect must wrap and surface the read error, got %v", err)
	}
}

func TestFirewallDueThrottles(t *testing.T) {
	p := &Poller{}
	now := time.Now()
	if !p.firewallDue("c1", now) {
		t.Fatal("first read is always due")
	}
	if p.firewallDue("c1", now.Add(firewallPollInterval-time.Second)) {
		t.Fatal("must wait for the interval")
	}
	if !p.firewallDue("c1", now.Add(firewallPollInterval)) {
		t.Fatal("due once the interval elapsed")
	}
	if !p.firewallDue("c2", now) {
		t.Fatal("connections are throttled independently")
	}
}

func TestPollFirewallRecordsChangesAndAccess(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()
	connID, err := db.CreateProxmoxConnection(ctx, models.ProxmoxConnectionRequest{
		Name: "fw", APIURL: "https://pve.example.com:8006", TokenID: "r@pam!t", TokenSecret: "s", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	conn := database.ProxmoxConnectionFull{}
	conn.ID, conn.Name = connID, "fw"

	p := NewPoller(db, nil)
	f := &fakeFirewall{
		rules: map[string][]proxmoxclient.PVEFirewallRule{
			"lxc:pve/101": {{Type: "in", Action: "ACCEPT", Enable: 1, Dport: "443", Proto: "tcp"}},
		},
		errs: map[string]error{
			"node:pve":    &proxmoxclient.APIError{Path: "/nodes/pve/firewall/options", Status: http.StatusForbidden},
			"lxc:pve/102": errors.New("timeout"),
		},
	}
	guests := []fwGuest{
		{node: "pve", kind: proxmoxclient.FirewallLXC, vmid: 101},
		{node: "pve", kind: proxmoxclient.FirewallLXC, vmid: 102},
	}

	p.pollFirewall(ctx, f, conn, []string{"pve"}, guests)

	snaps, _ := db.ListPVEFirewallSnapshots(ctx, connID)
	status := map[string]string{}
	for _, s := range snaps {
		status[s.ScopeKind+":"+s.ScopeRef] = s.AccessStatus
	}
	want := map[string]string{"cluster:": "ok", "lxc:pve/101": "ok", "node:pve": "forbidden", "lxc:pve/102": "error"}
	for k, v := range want {
		if status[k] != v {
			t.Fatalf("%s: want %s got %q (%v)", k, v, status[k], status)
		}
	}
	if c, _ := db.ListPVEFirewallChanges(ctx, connID, 0); len(c) != 0 {
		t.Fatalf("a first read is not a change: %+v", c)
	}

	// Unchanged config (PVE digest churn only) records nothing.
	p.pollFirewall(ctx, f, conn, []string{"pve"}, guests)
	if c, _ := db.ListPVEFirewallChanges(ctx, connID, 0); len(c) != 0 {
		t.Fatalf("unchanged firewall produced a change: %+v", c)
	}

	// A rule is added to CT 101.
	f.rules["lxc:pve/101"] = append(f.rules["lxc:pve/101"], proxmoxclient.PVEFirewallRule{Type: "in", Action: "ACCEPT", Enable: 1, Dport: "2375", Proto: "tcp"})
	p.pollFirewall(ctx, f, conn, []string{"pve"}, guests)
	changes, _ := db.ListPVEFirewallChanges(ctx, connID, 0)
	if len(changes) != 1 || changes[0].ScopeKind != "lxc" || changes[0].ScopeRef != "pve/101" {
		t.Fatalf("want one lxc change, got %+v", changes)
	}
	if string(changes[0].Diff) == "[]" || string(changes[0].Diff) == "null" {
		t.Fatalf("empty diff recorded: %s", changes[0].Diff)
	}

	// A permission failure after a good read keeps the data and does not
	// pretend the firewall was reset: the later recovery diffs against it.
	f.errs["lxc:pve/101"] = &proxmoxclient.APIError{Status: http.StatusForbidden}
	p.pollFirewall(ctx, f, conn, nil, guests[:1])
	s, _ := db.GetPVEFirewallSnapshot(ctx, connID, "lxc", "pve/101")
	var kept pvefirewall.Snapshot
	if s.AccessStatus != "forbidden" || s.Hash == "" || len(s.Data) == 0 {
		t.Fatalf("last good data must survive: %+v", s)
	}
	if err := json.Unmarshal(s.Data, &kept); err != nil || len(kept.Rules) != 2 {
		t.Fatalf("kept=%+v err=%v", kept, err)
	}
	delete(f.errs, "lxc:pve/101")
	p.pollFirewall(ctx, f, conn, nil, guests[:1])
	if c, _ := db.ListPVEFirewallChanges(ctx, connID, 0); len(c) != 1 {
		t.Fatalf("recovery with identical rules must not add a change, got %d", len(c))
	}
}

func TestNICFirewallFlags(t *testing.T) {
	got := nicFirewallFlags(map[string]any{
		"net0":   "name=eth0,bridge=vmbr0,firewall=1",
		"net1":   "virtio=AA:BB,bridge=vmbr0,firewall=0",
		"net2":   "virtio=AA:BB,bridge=vmbr0",
		"net3":   42, // not a string: counted as off, never a panic
		"memory": "firewall=1",
	})
	want := map[string]bool{"net0": true, "net1": false, "net2": false, "net3": false}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: want %v got %v", k, v, got[k])
		}
	}
}

func TestCollectFirewallReadsGuestNICs(t *testing.T) {
	f := &fakeFirewall{}
	snap, err := collectFirewall(f, proxmoxclient.FirewallScope{Kind: proxmoxclient.FirewallLXC, Node: "pve", VMID: 1})
	if err != nil || !snap.NICs["net0"] || snap.NICs["net1"] {
		t.Fatalf("snap=%+v err=%v", snap.NICs, err)
	}
	if _, err := collectFirewall(f, proxmoxclient.FirewallScope{Kind: proxmoxclient.FirewallQEMU, Node: "pve", VMID: 2}); err == nil {
		t.Fatal("a failing guest config read must surface")
	}
}
