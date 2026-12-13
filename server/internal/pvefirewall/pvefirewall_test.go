package pvefirewall

import (
	"testing"

	"github.com/serversupervisor/server/internal/proxmoxclient"
)

func one(v int) *proxmoxclient.FlexInt { f := proxmoxclient.FlexInt(v); return &f }

func rule(action, src, dport string) proxmoxclient.PVEFirewallRule {
	return proxmoxclient.PVEFirewallRule{Type: "in", Action: action, Enable: 1, Source: src, Proto: "tcp", Dport: dport}
}

func base() Snapshot {
	return Snapshot{
		Options: &proxmoxclient.PVEFirewallOptions{Enable: one(1), PolicyIn: "DROP", Digest: "aaa"},
		Rules:   []proxmoxclient.PVEFirewallRule{rule("ACCEPT", "+apps", "443"), rule("DROP", "", "22")},
		IPSets: []proxmoxclient.PVEFirewallIPSet{
			{Name: "apps", Entries: []proxmoxclient.PVEFirewallIPSetItem{{CIDR: "10.0.0.2"}, {CIDR: "10.0.0.1"}}},
		},
		Aliases: []proxmoxclient.PVEFirewallAlias{{Name: "npm", CIDR: "192.168.1.100"}},
	}
}

func TestHashIgnoresDigestsPositionsAndListingOrder(t *testing.T) {
	a := base()
	b := base()
	b.Options.Digest = "zzz"
	b.Rules[0].Pos, b.Rules[0].Digest = 7, "d1"
	b.IPSets[0].Entries = []proxmoxclient.PVEFirewallIPSetItem{{CIDR: "10.0.0.1"}, {CIDR: "10.0.0.2"}}
	b.IPSets[0].Digest = "set-digest"
	if a.Hash() != b.Hash() {
		t.Fatal("hash must not depend on digests, positions or entry order")
	}
	if d := Diff(a, b); d != nil {
		t.Fatalf("equivalent snapshots must not diff, got %+v", d)
	}
}

func TestHashSeesRuleOrder(t *testing.T) {
	a := base()
	b := base()
	b.Rules[0], b.Rules[1] = b.Rules[1], b.Rules[0]
	if a.Hash() == b.Hash() {
		t.Fatal("reordered rules change the verdict and must change the hash")
	}
	d := Diff(a, b)
	if len(d) != 1 || d[0].Kind != ChangeRulesReorder {
		t.Fatalf("want a single reorder change, got %+v", d)
	}
}

func TestDiffOptions(t *testing.T) {
	a, b := base(), base()
	b.Options.Enable = one(0)
	b.Options.PolicyIn = "ACCEPT"
	d := Diff(a, b)
	if len(d) != 2 {
		t.Fatalf("want 2 option changes, got %+v", d)
	}
	got := map[string]string{}
	for _, c := range d {
		if c.Kind != ChangeOptionChanged {
			t.Fatalf("unexpected kind %s", c.Kind)
		}
		got[c.Ref] = c.Detail
	}
	if got["enable"] != "1 -> 0" || got["policy_in"] != "DROP -> ACCEPT" {
		t.Fatalf("details: %+v", got)
	}
}

func TestDiffOptionAbsentIsNotZero(t *testing.T) {
	a, b := base(), base()
	b.Options.Enable = nil
	d := Diff(a, b)
	if len(d) != 1 || d[0].Detail != "1 -> (absent)" {
		t.Fatalf("absent must be reported as absent, got %+v", d)
	}
}

func TestDiffRulesAddedRemoved(t *testing.T) {
	a, b := base(), base()
	b.Rules = append(b.Rules, rule("ACCEPT", "", "5432"))
	b.Rules = b.Rules[1:]
	d := Diff(a, b)
	kinds := map[string]int{}
	for _, c := range d {
		kinds[c.Kind]++
	}
	if kinds[ChangeRuleAdded] != 1 || kinds[ChangeRuleRemoved] != 1 || len(d) != 2 {
		t.Fatalf("got %+v", d)
	}
}

func TestDiffDuplicateRulesCounted(t *testing.T) {
	a, b := base(), base()
	b.Rules = append(b.Rules, rule("DROP", "", "22")) // second identical rule
	d := Diff(a, b)
	if len(d) != 1 || d[0].Kind != ChangeRuleAdded {
		t.Fatalf("a duplicated rule is an addition, got %+v", d)
	}
}

func TestDiffIPSets(t *testing.T) {
	a, b := base(), base()
	b.IPSets[0].Entries = []proxmoxclient.PVEFirewallIPSetItem{{CIDR: "10.0.0.1"}, {CIDR: "10.0.0.9"}, {CIDR: "10.0.0.3", NoMatch: 1}}
	b.IPSets = append(b.IPSets, proxmoxclient.PVEFirewallIPSet{Name: "new"})
	d := Diff(a, b)
	if len(d) != 2 {
		t.Fatalf("got %+v", d)
	}
	byKind := map[string]Change{}
	for _, c := range d {
		byKind[c.Kind] = c
	}
	if byKind[ChangeIPSetAdded].Ref != "new" {
		t.Fatalf("added: %+v", d)
	}
	if byKind[ChangeIPSetEntries].Detail != "+!10.0.0.3 +10.0.0.9 -10.0.0.2" {
		t.Fatalf("entries delta: %q", byKind[ChangeIPSetEntries].Detail)
	}
	// And the reverse direction reports the removal.
	r := Diff(b, a)
	found := false
	for _, c := range r {
		if c.Kind == ChangeIPSetRemoved && c.Ref == "new" {
			found = true
		}
	}
	if !found {
		t.Fatalf("removal not reported: %+v", r)
	}
}

func TestDiffAliasesAndGroups(t *testing.T) {
	a, b := base(), base()
	b.Aliases = []proxmoxclient.PVEFirewallAlias{{Name: "npm", CIDR: "192.168.1.101"}, {Name: "x", CIDR: "1.2.3.4"}}
	a.Groups = []proxmoxclient.PVEFirewallGroup{{Group: "old"}, {Group: "keep", Rules: []proxmoxclient.PVEFirewallRule{rule("ACCEPT", "", "80")}}}
	b.Groups = []proxmoxclient.PVEFirewallGroup{{Group: "new"}, {Group: "keep", Rules: []proxmoxclient.PVEFirewallRule{rule("ACCEPT", "", "81")}}}
	kinds := map[string]int{}
	for _, c := range Diff(a, b) {
		kinds[c.Kind]++
	}
	want := map[string]int{
		ChangeAliasChanged: 1, ChangeAliasAdded: 1,
		ChangeGroupAdded: 1, ChangeGroupRemoved: 1, ChangeGroupRules: 2,
	}
	for k, v := range want {
		if kinds[k] != v {
			t.Fatalf("kind %s: want %d got %d (%+v)", k, v, kinds[k], kinds)
		}
	}
	// Alias removal.
	c := Diff(b, a)
	hasRemoved := false
	for _, ch := range c {
		if ch.Kind == ChangeAliasRemoved && ch.Ref == "x" {
			hasRemoved = true
		}
	}
	if !hasRemoved {
		t.Fatalf("alias removal missing: %+v", c)
	}
}

func TestNormalizeDoesNotMutateInput(t *testing.T) {
	a := base()
	a.Rules[0].Digest = "keep"
	_ = a.Hash()
	if a.Rules[0].Digest != "keep" || a.Options.Digest != "aaa" {
		t.Fatal("Normalize mutated its receiver")
	}
}

func TestDiffNICFirewall(t *testing.T) {
	a, b := base(), base()
	a.NICs = map[string]bool{"net0": true, "net1": false, "net2": true}
	b.NICs = map[string]bool{"net0": false, "net1": false, "net3": true}
	got := map[string]string{}
	for _, c := range Diff(a, b) {
		if c.Kind != ChangeNICFirewall {
			t.Fatalf("unexpected %+v", c)
		}
		got[c.Ref] = c.Detail
	}
	want := map[string]string{
		"net0": "firewall=1 -> firewall=0",
		"net2": "firewall=1 -> (absent)",
		"net3": "(absent) -> firewall=1",
	}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: want %q got %q", k, v, got[k])
		}
	}
	if a.Hash() == b.Hash() {
		t.Fatal("a NIC flag change must change the hash")
	}
}
