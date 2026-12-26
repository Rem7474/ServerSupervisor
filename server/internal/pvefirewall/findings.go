package pvefirewall

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/serversupervisor/server/internal/proxmoxclient"
)

// Finding codes.
const (
	FindingDisabled      = "pve_firewall_disabled"
	FindingUnreadable    = "pve_firewall_unreadable"
	FindingGuestInactive = "guest_firewall_inactive"
	FindingGuestPolicyIn = "guest_policy_in_accept"
	FindingSensitiveOpen = "guest_sensitive_port_open"
	FindingUnusedIPSet   = "pve_rule_unused_ipset"
	SeverityHigh         = "high"
	SeverityMedium       = "medium"
	SeverityLow          = "low"
	scopeCluster         = "cluster"
	accessOK             = "ok"
)

// Finding is one thing worth the operator's attention.
type Finding struct {
	Code      string `json:"code"`
	Severity  string `json:"severity"`
	ScopeKind string `json:"scope_kind"`
	ScopeRef  string `json:"scope_ref"`
	Detail    string `json:"detail,omitempty"`
}

// ScopeSnapshot is a stored scope as the finding engine consumes it.
type ScopeSnapshot struct {
	Kind   string
	Ref    string
	Access string // ok, forbidden, error
	Snap   Snapshot
}

// sensitivePorts are services whose exposure to an unrestricted source is
// reported: SSH, Docker API, databases, Proxmox UI, MQTT, Redis, RDP.
var sensitivePorts = map[int]string{
	22: "SSH", 2375: "Docker API", 2376: "Docker API (TLS)", 3306: "MySQL",
	5432: "PostgreSQL", 6379: "Redis", 8006: "Proxmox UI", 1883: "MQTT", 3389: "RDP",
}

func isGuest(kind string) bool { return kind == "lxc" || kind == "qemu" }

// Findings derives the configuration findings from the stored scopes. It is a
// pure function of its input, computed on read, so a finding disappears the
// moment the configuration is fixed.
func Findings(scopes []ScopeSnapshot) []Finding {
	var cluster *ScopeSnapshot
	for i := range scopes {
		if scopes[i].Kind == scopeCluster {
			cluster = &scopes[i]
		}
	}
	var out []Finding

	clusterKnown := cluster != nil && cluster.Access == accessOK
	clusterOn := clusterKnown && flag(optEnable(cluster.Snap))
	if clusterKnown && !clusterOn {
		out = append(out, Finding{Code: FindingDisabled, Severity: SeverityHigh, ScopeKind: scopeCluster,
			Detail: "the datacenter firewall is off: no guest rule is applied"})
	}

	for _, sc := range scopes {
		if sc.Access != accessOK {
			out = append(out, Finding{Code: FindingUnreadable, Severity: SeverityMedium, ScopeKind: sc.Kind, ScopeRef: sc.Ref,
				Detail: "firewall not readable (" + sc.Access + "): its state is unknown, not disabled"})
			continue
		}
		out = append(out, unusedIPSets(sc)...)
		if !isGuest(sc.Kind) {
			continue
		}
		// With the datacenter firewall off every guest is unfiltered; the
		// datacenter finding already says so once instead of N times.
		if clusterOn && !GuestActive(cluster.Snap, sc.Snap) {
			out = append(out, Finding{Code: FindingGuestInactive, Severity: SeverityMedium, ScopeKind: sc.Kind, ScopeRef: sc.Ref,
				Detail: inactiveReason(sc.Snap)})
			continue
		}
		if clusterOn {
			if GuestPolicyIn(sc.Snap) == "ACCEPT" {
				out = append(out, Finding{Code: FindingGuestPolicyIn, Severity: SeverityHigh, ScopeKind: sc.Kind, ScopeRef: sc.Ref,
					Detail: "default inbound policy is ACCEPT"})
			}
			out = append(out, sensitiveOpen(sc, cluster.Snap)...)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return rank(out[i].Severity) < rank(out[j].Severity) })
	return out
}

func rank(sev string) int {
	switch sev {
	case SeverityHigh:
		return 0
	case SeverityMedium:
		return 1
	}
	return 2
}

func inactiveReason(g Snapshot) string {
	if !flag(optEnable(g)) {
		return "the guest firewall switch is off"
	}
	return "no network device has firewall=1"
}

// sensitiveOpen reports ACCEPT rules that expose a sensitive port to any
// source (no source restriction).
func sensitiveOpen(sc ScopeSnapshot, cluster Snapshot) []Finding {
	groups := map[string][]proxmoxclient.PVEFirewallRule{}
	for _, g := range cluster.Groups {
		groups[g.Group] = g.Rules
	}
	var rules []proxmoxclient.PVEFirewallRule
	for _, r := range sc.Snap.Rules {
		if r.Type == "group" && r.Enable == 1 {
			rules = append(rules, groups[r.Action]...)
		} else {
			rules = append(rules, r)
		}
	}
	seen := map[string]bool{}
	var out []Finding
	for _, r := range rules {
		if r.Enable != 1 || r.Type != "in" || !strings.EqualFold(r.Action, "ACCEPT") || strings.TrimSpace(r.Source) != "" {
			continue
		}
		_, ports, known := ruleService(r)
		if !known {
			continue
		}
		for port, name := range sensitivePorts {
			if matchPorts(ports, port, "tcp") != yes || ports == "" || seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, Finding{Code: FindingSensitiveOpen, Severity: SeverityHigh, ScopeKind: sc.Kind, ScopeRef: sc.Ref,
				Detail: fmt.Sprintf("%s (tcp/%s) is accepted from any source", name, strconv.Itoa(port))})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Detail < out[j].Detail })
	return out
}

// unusedIPSets reports IP sets no rule of the scope references. Datacenter
// sets are also referenced as "+dc/name" from guests, so they are only
// reported when no scope at all uses them; the caller passes one scope, so
// cluster-level sets are skipped here.
func unusedIPSets(sc ScopeSnapshot) []Finding {
	if sc.Kind == scopeCluster || len(sc.Snap.IPSets) == 0 {
		return nil
	}
	used := map[string]bool{}
	mark := func(spec string) {
		for _, p := range strings.Split(spec, ",") {
			p = strings.TrimSpace(p)
			if n, ok := strings.CutPrefix(p, "+"); ok {
				used[strings.TrimPrefix(n, "guest/")] = true
			}
		}
	}
	for _, r := range sc.Snap.Rules {
		mark(r.Source)
		mark(r.Dest)
	}
	var out []Finding
	for _, s := range sc.Snap.IPSets {
		if !used[s.Name] {
			out = append(out, Finding{Code: FindingUnusedIPSet, Severity: SeverityLow, ScopeKind: sc.Kind, ScopeRef: sc.Ref,
				Detail: "IP set " + s.Name + " is not referenced by any rule"})
		}
	}
	return out
}
