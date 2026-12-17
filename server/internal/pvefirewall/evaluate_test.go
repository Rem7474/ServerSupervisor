package pvefirewall

import (
	"net/netip"
	"testing"

	"github.com/serversupervisor/server/internal/proxmoxclient"
)

func on() *proxmoxclient.PVEFirewallOptions {
	return &proxmoxclient.PVEFirewallOptions{Enable: one(1)}
}

func clusterOn() Snapshot { return Snapshot{Options: on()} }

func guest(rules ...proxmoxclient.PVEFirewallRule) Snapshot {
	return Snapshot{Options: on(), Rules: rules, NICs: map[string]bool{"net0": true}}
}

func in(action, src, proto, dport string) proxmoxclient.PVEFirewallRule {
	return proxmoxclient.PVEFirewallRule{Type: "in", Action: action, Enable: 1, Source: src, Proto: proto, Dport: dport}
}

func q(ip, proto string, port int) Query {
	return Query{Src: netip.MustParseAddr(ip), Proto: proto, DPort: port}
}

func TestEvaluateActivation(t *testing.T) {
	cases := map[string]struct {
		cluster, guest Snapshot
		want           bool
	}{
		"all on":             {clusterOn(), guest(), true},
		"cluster off":        {Snapshot{Options: &proxmoxclient.PVEFirewallOptions{Enable: one(0)}}, guest(), false},
		"cluster absent":     {Snapshot{}, guest(), false},
		"guest switch off":   {clusterOn(), Snapshot{Options: &proxmoxclient.PVEFirewallOptions{Enable: one(0)}, NICs: map[string]bool{"net0": true}}, false},
		"no nic flag":        {clusterOn(), Snapshot{Options: on(), NICs: map[string]bool{"net0": false}}, false},
		"no nic at all":      {clusterOn(), Snapshot{Options: on()}, false},
		"second nic flagged": {clusterOn(), Snapshot{Options: on(), NICs: map[string]bool{"net0": false, "net1": true}}, true},
	}
	for name, c := range cases {
		if got := GuestActive(c.cluster, c.guest); got != c.want {
			t.Errorf("%s: want %v got %v", name, c.want, got)
		}
	}
	if v := Evaluate(guest(), Snapshot{}, q("1.1.1.1", "tcp", 80)); v.Result != ResultUnfiltered {
		t.Fatalf("inactive guest is unfiltered, got %+v", v)
	}
}

func TestEvaluateFirstMatchAndDefault(t *testing.T) {
	g := guest(in("ACCEPT", "192.168.1.100", "tcp", "80,443"), in("DROP", "", "tcp", "80:90"))
	if v := Evaluate(g, clusterOn(), q("192.168.1.100", "tcp", 443)); v.Result != ResultAllowed || v.Default {
		t.Fatalf("got %+v", v)
	}
	// Same port from elsewhere: first rule skipped, second drops.
	if v := Evaluate(g, clusterOn(), q("192.168.1.9", "tcp", 80)); v.Result != ResultDenied || v.Default {
		t.Fatalf("got %+v", v)
	}
	// Nothing matches: default DROP.
	if v := Evaluate(g, clusterOn(), q("192.168.1.9", "tcp", 5432)); v.Result != ResultDenied || !v.Default {
		t.Fatalf("got %+v", v)
	}
	// Policy ACCEPT flips the default.
	g.Options.PolicyIn = "ACCEPT"
	if v := Evaluate(g, clusterOn(), q("192.168.1.9", "tcp", 5432)); v.Result != ResultAllowed || !v.Default {
		t.Fatalf("got %+v", v)
	}
}

func TestEvaluateSkipsDisabledAndNonInboundRules(t *testing.T) {
	off := in("ACCEPT", "", "tcp", "22")
	off.Enable = 0
	out := in("ACCEPT", "", "tcp", "22")
	out.Type = "out"
	g := guest(off, out)
	if v := Evaluate(g, clusterOn(), q("1.2.3.4", "tcp", 22)); v.Result != ResultDenied || !v.Default {
		t.Fatalf("got %+v", v)
	}
}

func TestEvaluateIPSetsAliasesAndNoMatch(t *testing.T) {
	g := guest(in("ACCEPT", "+apps", "tcp", "80"), in("ACCEPT", "npm", "tcp", "81"), in("ACCEPT", "+dc/trusted", "tcp", "82"))
	g.IPSets = []proxmoxclient.PVEFirewallIPSet{{Name: "apps", Entries: []proxmoxclient.PVEFirewallIPSetItem{
		{CIDR: "10.0.0.0/24"}, {CIDR: "10.0.0.5", NoMatch: 1},
	}}}
	g.Aliases = []proxmoxclient.PVEFirewallAlias{{Name: "npm", CIDR: "192.168.1.100"}}
	c := clusterOn()
	c.IPSets = []proxmoxclient.PVEFirewallIPSet{{Name: "trusted", Entries: []proxmoxclient.PVEFirewallIPSetItem{{CIDR: "172.16.0.1"}}}}

	cases := []struct {
		q    Query
		want string
	}{
		{q("10.0.0.7", "tcp", 80), ResultAllowed},
		{q("10.0.0.5", "tcp", 80), ResultDenied}, // excluded by the "!" entry
		{q("192.168.1.100", "tcp", 81), ResultAllowed},
		{q("192.168.1.101", "tcp", 81), ResultDenied},
		{q("172.16.0.1", "tcp", 82), ResultAllowed},
	}
	for _, tc := range cases {
		if v := Evaluate(g, c, tc.q); v.Result != tc.want {
			t.Errorf("%+v: want %s got %+v", tc.q, tc.want, v)
		}
	}
}

func TestEvaluateGroupsExpandedFromDatacenter(t *testing.T) {
	g := guest(proxmoxclient.PVEFirewallRule{Type: "group", Action: "web", Enable: 1})
	c := clusterOn()
	c.Groups = []proxmoxclient.PVEFirewallGroup{{Group: "web", Rules: []proxmoxclient.PVEFirewallRule{in("ACCEPT", "", "tcp", "443")}}}
	if v := Evaluate(g, c, q("8.8.8.8", "tcp", 443)); v.Result != ResultAllowed {
		t.Fatalf("got %+v", v)
	}
	g.Rules[0].Enable = 0
	if v := Evaluate(g, c, q("8.8.8.8", "tcp", 443)); v.Result != ResultDenied {
		t.Fatalf("a disabled group rule must not apply, got %+v", v)
	}
}

func TestEvaluateMacros(t *testing.T) {
	https := proxmoxclient.PVEFirewallRule{Type: "in", Action: "ACCEPT", Enable: 1, Macro: "HTTPS"}
	ping := proxmoxclient.PVEFirewallRule{Type: "in", Action: "ACCEPT", Enable: 1, Macro: "Ping"}
	dns := proxmoxclient.PVEFirewallRule{Type: "in", Action: "ACCEPT", Enable: 1, Macro: "DNS"}
	g := guest(https, ping, dns)
	if v := Evaluate(g, clusterOn(), q("1.1.1.1", "tcp", 443)); v.Result != ResultAllowed {
		t.Fatalf("https: %+v", v)
	}
	if v := Evaluate(g, clusterOn(), q("1.1.1.1", "icmp", 0)); v.Result != ResultAllowed {
		t.Fatalf("ping: %+v", v)
	}
	if v := Evaluate(g, clusterOn(), q("1.1.1.1", "udp", 53)); v.Result != ResultAllowed {
		t.Fatalf("dns: %+v", v)
	}
	if v := Evaluate(g, clusterOn(), q("1.1.1.1", "tcp", 22)); v.Result != ResultDenied {
		t.Fatalf("ssh not opened: %+v", v)
	}
}

func TestEvaluateUnknownNeverGuesses(t *testing.T) {
	unknownMacro := proxmoxclient.PVEFirewallRule{Type: "in", Action: "DROP", Enable: 1, Macro: "SomethingRare"}
	g := guest(unknownMacro, in("ACCEPT", "", "tcp", "22"))
	v := Evaluate(g, clusterOn(), q("1.1.1.1", "tcp", 22))
	if v.Result != ResultUnknown || v.Reason == "" {
		t.Fatalf("an unevaluable rule before the match makes the verdict unknown, got %+v", v)
	}
	// Unevaluable rule and nothing else matches.
	g = guest(unknownMacro)
	if v := Evaluate(g, clusterOn(), q("1.1.1.1", "tcp", 22)); v.Result != ResultUnknown {
		t.Fatalf("got %+v", v)
	}
	// An unevaluable rule AFTER a definite match does not matter.
	g = guest(in("ACCEPT", "", "tcp", "22"), unknownMacro)
	if v := Evaluate(g, clusterOn(), q("1.1.1.1", "tcp", 22)); v.Result != ResultAllowed {
		t.Fatalf("got %+v", v)
	}
	// Address ranges, service names, unresolvable sets/aliases, iface filters.
	for name, r := range map[string]proxmoxclient.PVEFirewallRule{
		"range":    in("ACCEPT", "10.0.0.1-10.0.0.9", "tcp", "22"),
		"service":  in("ACCEPT", "", "tcp", "ssh"),
		"no set":   in("ACCEPT", "+missing", "tcp", "22"),
		"no alias": in("ACCEPT", "ghost", "tcp", "22"),
		"iface":    {Type: "in", Action: "ACCEPT", Enable: 1, Iface: "net0", Proto: "tcp", Dport: "22"},
	} {
		if v := Evaluate(guest(r), clusterOn(), q("10.0.0.2", "tcp", 22)); v.Result != ResultUnknown {
			t.Errorf("%s: got %+v", name, v)
		}
	}
	// A definite non-match on another condition still rules a rule out.
	if v := Evaluate(guest(in("ACCEPT", "10.0.0.1-10.0.0.9", "tcp", "80")), clusterOn(), q("10.0.0.2", "tcp", 22)); v.Result != ResultDenied {
		t.Fatalf("port mismatch excludes the rule whatever the source, got %+v", v)
	}
}

func TestEvaluateSourceLists(t *testing.T) {
	g := guest(in("ACCEPT", "10.0.0.1,192.168.0.0/16", "tcp", "22"))
	if v := Evaluate(g, clusterOn(), q("192.168.5.5", "tcp", 22)); v.Result != ResultAllowed {
		t.Fatalf("got %+v", v)
	}
	if v := Evaluate(g, clusterOn(), q("11.0.0.1", "tcp", 22)); v.Result != ResultDenied {
		t.Fatalf("got %+v", v)
	}
}

func TestFindings(t *testing.T) {
	cluster := ScopeSnapshot{Kind: "cluster", Access: "ok", Snap: clusterOn()}
	open := ScopeSnapshot{Kind: "lxc", Ref: "pve/101", Access: "ok", Snap: guest(
		in("ACCEPT", "", "tcp", "2375"), in("ACCEPT", "192.168.1.100", "tcp", "22"), in("ACCEPT", "", "tcp", "8000:9000"))}
	open.Snap.IPSets = []proxmoxclient.PVEFirewallIPSet{{Name: "orphan"}}
	accept := ScopeSnapshot{Kind: "lxc", Ref: "pve/102", Access: "ok", Snap: guest()}
	accept.Snap.Options.PolicyIn = "ACCEPT"
	inactive := ScopeSnapshot{Kind: "lxc", Ref: "pve/103", Access: "ok", Snap: Snapshot{Options: on()}}
	denied := ScopeSnapshot{Kind: "qemu", Ref: "pve/200", Access: "forbidden"}

	got := Findings([]ScopeSnapshot{cluster, open, accept, inactive, denied})
	by := map[string][]Finding{}
	for _, f := range got {
		by[f.Code] = append(by[f.Code], f)
	}
	if len(by[FindingDisabled]) != 0 {
		t.Fatal("cluster is on")
	}
	if f := by[FindingSensitiveOpen]; len(f) != 2 {
		// 2375 (any source) and 8006 inside 8000:9000; 22 is source-restricted.
		t.Fatalf("sensitive: %+v", f)
	}
	if len(by[FindingGuestPolicyIn]) != 1 || by[FindingGuestPolicyIn][0].ScopeRef != "pve/102" {
		t.Fatalf("policy: %+v", by[FindingGuestPolicyIn])
	}
	if f := by[FindingGuestInactive]; len(f) != 1 || f[0].ScopeRef != "pve/103" {
		t.Fatalf("inactive: %+v", f)
	}
	if f := by[FindingUnreadable]; len(f) != 1 || f[0].ScopeRef != "pve/200" {
		t.Fatalf("unreadable: %+v", f)
	}
	if f := by[FindingUnusedIPSet]; len(f) != 1 || f[0].ScopeRef != "pve/101" {
		t.Fatalf("unused ipset: %+v", f)
	}
	if got[0].Severity != SeverityHigh || got[len(got)-1].Severity != SeverityLow {
		t.Fatalf("findings must be ordered high to low: %+v", got)
	}
}

func TestFindingsClusterDisabledCollapsesGuestNoise(t *testing.T) {
	off := ScopeSnapshot{Kind: "cluster", Access: "ok", Snap: Snapshot{Options: &proxmoxclient.PVEFirewallOptions{Enable: one(0)}}}
	g1 := ScopeSnapshot{Kind: "lxc", Ref: "pve/1", Access: "ok", Snap: Snapshot{Options: on()}}
	g2 := ScopeSnapshot{Kind: "lxc", Ref: "pve/2", Access: "ok", Snap: Snapshot{Options: on()}}
	got := Findings([]ScopeSnapshot{off, g1, g2})
	if len(got) != 1 || got[0].Code != FindingDisabled {
		t.Fatalf("one datacenter finding expected, got %+v", got)
	}
}

func TestFindingsUnreadableClusterIsNotDisabled(t *testing.T) {
	c := ScopeSnapshot{Kind: "cluster", Access: "forbidden"}
	got := Findings([]ScopeSnapshot{c})
	if len(got) != 1 || got[0].Code != FindingUnreadable {
		t.Fatalf("an unreadable datacenter must not be reported as disabled: %+v", got)
	}
}

func TestFindingsSensitiveViaGroupAndMacro(t *testing.T) {
	c := ScopeSnapshot{Kind: "cluster", Access: "ok", Snap: clusterOn()}
	c.Snap.Groups = []proxmoxclient.PVEFirewallGroup{{Group: "db", Rules: []proxmoxclient.PVEFirewallRule{
		{Type: "in", Action: "ACCEPT", Enable: 1, Macro: "PostgreSQL"}}}}
	g := ScopeSnapshot{Kind: "lxc", Ref: "pve/9", Access: "ok", Snap: guest(
		proxmoxclient.PVEFirewallRule{Type: "group", Action: "db", Enable: 1},
		proxmoxclient.PVEFirewallRule{Type: "in", Action: "ACCEPT", Enable: 1, Macro: "Unlisted"})}
	got := Findings([]ScopeSnapshot{c, g})
	if len(got) != 1 || got[0].Code != FindingSensitiveOpen {
		t.Fatalf("got %+v", got)
	}
}
