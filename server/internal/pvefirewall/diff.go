package pvefirewall

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/serversupervisor/server/internal/proxmoxclient"
)

// Change kinds reported by Diff.
const (
	ChangeOptionChanged = "option_changed"
	ChangeRuleAdded     = "rule_added"
	ChangeRuleRemoved   = "rule_removed"
	ChangeRulesReorder  = "rules_reordered"
	ChangeIPSetAdded    = "ipset_added"
	ChangeIPSetRemoved  = "ipset_removed"
	ChangeIPSetEntries  = "ipset_entries_changed"
	ChangeAliasAdded    = "alias_added"
	ChangeAliasRemoved  = "alias_removed"
	ChangeAliasChanged  = "alias_changed"
	ChangeGroupAdded    = "group_added"
	ChangeGroupRemoved  = "group_removed"
	ChangeGroupRules    = "group_rules_changed"
	ChangeNICFirewall   = "nic_firewall_changed"
)

// Change is one semantic difference between two snapshots. Ref names the
// object (option name, rule key, set/alias/group name) and Detail is a short
// human-readable description meant for an audit trail.
type Change struct {
	Kind   string `json:"kind"`
	Ref    string `json:"ref"`
	Detail string `json:"detail,omitempty"`
}

// Diff lists what changed from old to next. Both sides are normalized first,
// so PVE digests and rule positions never show up as changes. A nil result
// means the two snapshots are equivalent.
func Diff(old, next Snapshot) []Change {
	o, n := old.Normalize(), next.Normalize()
	var out []Change

	out = append(out, diffOptions(o.Options, n.Options)...)
	out = append(out, diffRules("", o.Rules, n.Rules, ChangeRuleAdded, ChangeRuleRemoved, ChangeRulesReorder)...)
	out = append(out, diffIPSets(o.IPSets, n.IPSets)...)
	out = append(out, diffAliases(o.Aliases, n.Aliases)...)
	out = append(out, diffGroups(o.Groups, n.Groups)...)
	out = append(out, diffNICs(o.NICs, n.NICs)...)
	return out
}

// RuleKey renders a rule as a compact, order-independent identity: two rules
// with the same key match the same traffic with the same verdict.
func RuleKey(r proxmoxclient.PVEFirewallRule) string {
	r.Pos, r.Digest = 0, ""
	b, _ := json.Marshal(r)
	return string(b)
}

func optionMap(o *proxmoxclient.PVEFirewallOptions) map[string]any {
	m := map[string]any{}
	if o == nil {
		return m
	}
	b, _ := json.Marshal(o)
	_ = json.Unmarshal(b, &m)
	return m
}

func diffOptions(o, n *proxmoxclient.PVEFirewallOptions) []Change {
	om, nm := optionMap(o), optionMap(n)
	keys := map[string]bool{}
	for k := range om {
		keys[k] = true
	}
	for k := range nm {
		keys[k] = true
	}
	names := make([]string, 0, len(keys))
	for k := range keys {
		names = append(names, k)
	}
	sort.Strings(names)
	var out []Change
	for _, k := range names {
		ov, nv := fmt.Sprint(valueOrAbsent(om, k)), fmt.Sprint(valueOrAbsent(nm, k))
		if ov != nv {
			out = append(out, Change{Kind: ChangeOptionChanged, Ref: k, Detail: ov + " -> " + nv})
		}
	}
	return out
}

func valueOrAbsent(m map[string]any, k string) any {
	if v, ok := m[k]; ok {
		return v
	}
	return "(absent)"
}

// diffRules compares two ordered rule lists as multisets of RuleKey, then
// reports a pure reorder when the multisets match but the sequence differs
// (order decides the verdict, so a reorder is a real change).
func diffRules(scope string, o, n []proxmoxclient.PVEFirewallRule, added, removed, reorder string) []Change {
	count := map[string]int{}
	for _, r := range o {
		count[RuleKey(r)]++
	}
	var out []Change
	for _, r := range n {
		k := RuleKey(r)
		if count[k] > 0 {
			count[k]--
			continue
		}
		out = append(out, Change{Kind: added, Ref: scope + describeRule(r), Detail: k})
	}
	left := map[string]int{}
	for _, r := range n {
		left[RuleKey(r)]++
	}
	for _, r := range o {
		k := RuleKey(r)
		if left[k] > 0 {
			left[k]--
			continue
		}
		out = append(out, Change{Kind: removed, Ref: scope + describeRule(r), Detail: k})
	}
	if len(out) == 0 && len(o) == len(n) {
		for i := range o {
			if RuleKey(o[i]) != RuleKey(n[i]) {
				return []Change{{Kind: reorder, Ref: scope}}
			}
		}
	}
	return out
}

func describeRule(r proxmoxclient.PVEFirewallRule) string {
	s := r.Type + " " + r.Action
	if r.Macro != "" {
		s += " " + r.Macro
	}
	if r.Source != "" {
		s += " from " + r.Source
	}
	if r.Dest != "" {
		s += " to " + r.Dest
	}
	if r.Proto != "" {
		s += " " + r.Proto
	}
	if r.Dport != "" {
		s += ":" + r.Dport
	}
	return s
}

func diffIPSets(o, n []proxmoxclient.PVEFirewallIPSet) []Change {
	om := map[string]proxmoxclient.PVEFirewallIPSet{}
	for _, s := range o {
		om[s.Name] = s
	}
	nm := map[string]proxmoxclient.PVEFirewallIPSet{}
	for _, s := range n {
		nm[s.Name] = s
	}
	var out []Change
	for _, s := range n {
		prev, ok := om[s.Name]
		if !ok {
			out = append(out, Change{Kind: ChangeIPSetAdded, Ref: s.Name})
			continue
		}
		if d := entriesDelta(prev.Entries, s.Entries); d != "" {
			out = append(out, Change{Kind: ChangeIPSetEntries, Ref: s.Name, Detail: d})
		}
	}
	for _, s := range o {
		if _, ok := nm[s.Name]; !ok {
			out = append(out, Change{Kind: ChangeIPSetRemoved, Ref: s.Name})
		}
	}
	return out
}

func entryKey(e proxmoxclient.PVEFirewallIPSetItem) string {
	if e.NoMatch != 0 {
		return "!" + e.CIDR
	}
	return e.CIDR
}

func entriesDelta(o, n []proxmoxclient.PVEFirewallIPSetItem) string {
	oset := map[string]bool{}
	for _, e := range o {
		oset[entryKey(e)] = true
	}
	nset := map[string]bool{}
	for _, e := range n {
		nset[entryKey(e)] = true
	}
	var add, del []string
	for k := range nset {
		if !oset[k] {
			add = append(add, k)
		}
	}
	for k := range oset {
		if !nset[k] {
			del = append(del, k)
		}
	}
	sort.Strings(add)
	sort.Strings(del)
	var d string
	for _, k := range add {
		d += "+" + k + " "
	}
	for _, k := range del {
		d += "-" + k + " "
	}
	if len(d) > 0 {
		d = d[:len(d)-1]
	}
	return d
}

func diffAliases(o, n []proxmoxclient.PVEFirewallAlias) []Change {
	om := map[string]string{}
	for _, a := range o {
		om[a.Name] = a.CIDR
	}
	nm := map[string]string{}
	for _, a := range n {
		nm[a.Name] = a.CIDR
	}
	var out []Change
	for _, a := range n {
		prev, ok := om[a.Name]
		switch {
		case !ok:
			out = append(out, Change{Kind: ChangeAliasAdded, Ref: a.Name, Detail: a.CIDR})
		case prev != a.CIDR:
			out = append(out, Change{Kind: ChangeAliasChanged, Ref: a.Name, Detail: prev + " -> " + a.CIDR})
		}
	}
	for _, a := range o {
		if _, ok := nm[a.Name]; !ok {
			out = append(out, Change{Kind: ChangeAliasRemoved, Ref: a.Name, Detail: a.CIDR})
		}
	}
	return out
}

func diffGroups(o, n []proxmoxclient.PVEFirewallGroup) []Change {
	om := map[string]proxmoxclient.PVEFirewallGroup{}
	for _, g := range o {
		om[g.Group] = g
	}
	nm := map[string]bool{}
	for _, g := range n {
		nm[g.Group] = true
	}
	var out []Change
	for _, g := range n {
		prev, ok := om[g.Group]
		if !ok {
			out = append(out, Change{Kind: ChangeGroupAdded, Ref: g.Group})
			continue
		}
		if sub := diffRules(g.Group+": ", prev.Rules, g.Rules, ChangeGroupRules, ChangeGroupRules, ChangeGroupRules); len(sub) > 0 {
			out = append(out, sub...)
		}
	}
	for _, g := range o {
		if !nm[g.Group] {
			out = append(out, Change{Kind: ChangeGroupRemoved, Ref: g.Group})
		}
	}
	return out
}

func diffNICs(o, n map[string]bool) []Change {
	names := map[string]bool{}
	for k := range o {
		names[k] = true
	}
	for k := range n {
		names[k] = true
	}
	sorted := make([]string, 0, len(names))
	for k := range names {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)
	var out []Change
	for _, k := range sorted {
		ov, oOK := o[k]
		nv, nOK := n[k]
		if oOK && nOK && ov == nv {
			continue
		}
		out = append(out, Change{Kind: ChangeNICFirewall, Ref: k, Detail: nicState(ov, oOK) + " -> " + nicState(nv, nOK)})
	}
	return out
}

func nicState(v, present bool) string {
	switch {
	case !present:
		return "(absent)"
	case v:
		return "firewall=1"
	default:
		return "firewall=0"
	}
}
