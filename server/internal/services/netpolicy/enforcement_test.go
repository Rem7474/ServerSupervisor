package netpolicy

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/proxmoxclient"
	"github.com/serversupervisor/server/internal/pvefirewall"
)

func fx(v int) *proxmoxclient.FlexInt { f := proxmoxclient.FlexInt(v); return &f }

func snapRow(kind, ref, access string, s pvefirewall.Snapshot) database.PVEFirewallSnapshot {
	data, _ := json.Marshal(s)
	return database.PVEFirewallSnapshot{ConnectionID: "c1", ScopeKind: kind, ScopeRef: ref, AccessStatus: access, Data: data, Hash: "x"}
}

func guestSnap(nic bool, rules ...proxmoxclient.PVEFirewallRule) pvefirewall.Snapshot {
	return pvefirewall.Snapshot{Options: &proxmoxclient.PVEFirewallOptions{Enable: fx(1)}, Rules: rules, NICs: map[string]bool{"net0": nic}}
}

func acceptFrom(src, dport string) proxmoxclient.PVEFirewallRule {
	return proxmoxclient.PVEFirewallRule{Type: "in", Action: "ACCEPT", Enable: 1, Source: src, Proto: "tcp", Dport: dport}
}

var clusterOn = pvefirewall.Snapshot{Options: &proxmoxclient.PVEFirewallOptions{Enable: fx(1)}}

// enforcementSetup: wiki (10.0.0.20) is the guest 100 behind a confirmed link; admin holds 192.168.1.200.
func enforcementSetup(guest database.PVEFirewallSnapshot) (*Service, *fakeCompliance) {
	svc, repo, src := complianceSetup()
	repo.zones["admin"].Members = []database.NetworkZoneMember{{Kind: "ip", Ref: "192.168.1.200"}}
	src.listeners = map[string][]models.HostListener{}
	src.hosts = src.hosts[:1]
	src.refs = []database.GuestFirewallRef{{HostID: "h1", ConnectionID: "c1", NodeName: "pve", GuestType: "lxc", VMID: 100}}
	src.snaps = map[string][]database.PVEFirewallSnapshot{"c1": {snapRow("cluster", "", "ok", clusterOn), guest}}
	repo.flows["f1"] = &database.NetworkFlowRule{ID: "f1", SrcKind: "zone", SrcRef: "admin", DstKind: "zone", DstRef: "apps",
		Proto: "tcp", Ports: "8080", Enabled: true, Status: "active", Reason: "supervision"}
	return svc, src
}

func TestComplianceReportsFlowsTheFirewallDrops(t *testing.T) {
	// The guest firewall is active and only lets 192.168.1.9 reach 8080.
	svc, _ := enforcementSetup(snapRow("lxc", "pve/100", "ok", guestSnap(true, acceptFrom("192.168.1.9", "8080"))))
	rep, err := svc.Compliance(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := codes(rep.Findings)
	f, ok := got["flow_declared_not_enforced|f1:h1:tcp/8080"]
	if !ok || len(rep.Findings) != 1 || f.Detail["src"] != "192.168.1.200" {
		t.Fatalf("findings = %+v", rep.Findings)
	}
}

func TestComplianceAcceptsEnforcedFlow(t *testing.T) {
	svc, _ := enforcementSetup(snapRow("lxc", "pve/100", "ok", guestSnap(true, acceptFrom("192.168.1.200", "8080"))))
	if rep, _ := svc.Compliance(context.Background()); len(rep.Findings) != 0 {
		t.Fatalf("findings = %+v", rep.Findings)
	}
}

func TestComplianceFlagsMemberWithInactiveFirewall(t *testing.T) {
	// NIC firewall flag off: the guest firewall filters nothing.
	svc, _ := enforcementSetup(snapRow("lxc", "pve/100", "ok", guestSnap(false)))
	rep, _ := svc.Compliance(context.Background())
	f, ok := codes(rep.Findings)["zone_member_unfiltered|h1"]
	if !ok || len(rep.Findings) != 1 || f.Detail["guest"] != "pve/100" {
		t.Fatalf("findings = %+v", rep.Findings)
	}
}

func TestComplianceStaysSilentWhenTheFirewallIsNotReadable(t *testing.T) {
	for name, row := range map[string]database.PVEFirewallSnapshot{
		"forbidden": snapRow("lxc", "pve/100", "forbidden", pvefirewall.Snapshot{}),
		"missing":   snapRow("lxc", "pve/999", "ok", guestSnap(true)),
		"corrupt":   {ConnectionID: "c1", ScopeKind: "lxc", ScopeRef: "pve/100", AccessStatus: "ok", Data: []byte("{"), Hash: "x"},
	} {
		svc, _ := enforcementSetup(row)
		if rep, err := svc.Compliance(context.Background()); err != nil || len(rep.Findings) != 0 {
			t.Errorf("%s: findings=%+v err=%v", name, rep.Findings, err)
		}
	}
}

func TestEnforcementRepositoryFailure(t *testing.T) {
	svc, src := enforcementSetup(snapRow("lxc", "pve/100", "ok", guestSnap(true)))
	src.failSnaps = true
	if _, err := svc.Compliance(context.Background()); status(err) != 500 {
		t.Fatalf("err = %v", err)
	}
}

func TestNotEnforcedFlowsSkipsWhatCannotBeChecked(t *testing.T) {
	zones := []database.NetworkZone{
		{Key: "apps", Members: []database.NetworkZoneMember{{Kind: "cidr", Ref: "10.0.0.0/24"}}},
		{Key: "admin", Members: []database.NetworkZoneMember{{Kind: "ip", Ref: "192.168.1.200"}, {Kind: "host", Ref: "hs"}, {Kind: "cidr", Ref: "172.16.0.0/16"}}},
	}
	hosts := []models.Host{{ID: "h1", Name: "wiki", IPAddress: "10.0.0.20"}, {ID: "hs", Name: "ss", IPAddress: "192.168.1.201"}}
	idx := newZoneIndex(zones, hosts)
	e := Enforcement{Guest: "pve/100", Readable: true, Active: true, GuestSnap: guestSnap(true), ClusterSnap: clusterOn}
	enf := map[string]Enforcement{"h1": e}
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	base := database.NetworkFlowRule{ID: "f", SrcKind: "zone", SrcRef: "admin", DstKind: "zone", DstRef: "apps", Proto: "tcp", Ports: "8080", Enabled: true, Status: "active"}
	run := func(mut func(*database.NetworkFlowRule), e map[string]Enforcement) int {
		f := base
		mut(&f)
		return len(notEnforcedFlows([]database.NetworkFlowRule{f}, hosts, idx, e, now))
	}
	// Both concrete sources (ip + host members) are denied by default, one finding per port.
	if n := run(func(*database.NetworkFlowRule) {}, enf); n != 1 {
		t.Fatalf("baseline = %d", n)
	}
	cases := map[string]func(*database.NetworkFlowRule){
		"disabled":          func(f *database.NetworkFlowRule) { f.Enabled = false },
		"pending":           func(f *database.NetworkFlowRule) { f.Status = "pending" },
		"icmp":              func(f *database.NetworkFlowRule) { f.Proto = "icmp" },
		"too many ports":    func(f *database.NetworkFlowRule) { f.Ports = "1:200" },
		"no ports":          func(f *database.NetworkFlowRule) { f.Ports = "" },
		"cidr source only":  func(f *database.NetworkFlowRule) { f.SrcKind, f.SrcRef = "cidr", "172.16.0.0/16" },
		"other destination": func(f *database.NetworkFlowRule) { f.DstRef = "admin" },
	}
	for name, mut := range cases {
		if n := run(mut, enf); n != 0 {
			t.Errorf("%s: %d findings", name, n)
		}
	}
	if n := run(func(*database.NetworkFlowRule) {}, map[string]Enforcement{"h1": {Readable: true, Active: false}}); n != 0 {
		t.Errorf("inactive firewall must not report a drop: %d", n)
	}
	if n := run(func(*database.NetworkFlowRule) {}, nil); n != 0 {
		t.Errorf("no enforcement info: %d", n)
	}
	// Source kinds: a single host and a single ip.
	if n := run(func(f *database.NetworkFlowRule) { f.SrcKind, f.SrcRef = "host", "hs" }, enf); n != 1 {
		t.Errorf("host source = %d", n)
	}
	if n := run(func(f *database.NetworkFlowRule) { f.SrcKind, f.SrcRef = "ip", "192.168.1.200" }, enf); n != 1 {
		t.Errorf("ip source = %d", n)
	}
	if n := run(func(f *database.NetworkFlowRule) { f.SrcKind, f.SrcRef = "ip", "nope" }, enf); n != 0 {
		t.Errorf("bad ip source = %d", n)
	}
}

func TestExpandPorts(t *testing.T) {
	if got := expandPorts("80,443,8000:8002"); len(got) != 5 || got[4] != 8002 {
		t.Fatalf("got %v", got)
	}
	if expandPorts("1:100") != nil {
		t.Fatal("a wide range must not be enumerated")
	}
	if got := expandPorts("x,5:y,22"); len(got) != 1 || got[0] != 22 {
		t.Fatalf("malformed parts are skipped, got %v", got)
	}
}
