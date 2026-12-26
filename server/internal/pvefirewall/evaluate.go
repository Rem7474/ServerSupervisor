package pvefirewall

import (
	"net/netip"
	"strconv"
	"strings"

	"github.com/serversupervisor/server/internal/proxmoxclient"
)

// Verdict results.
const (
	ResultAllowed    = "allowed"
	ResultDenied     = "denied"
	ResultUnknown    = "unknown"
	ResultUnfiltered = "unfiltered" // the guest firewall is not active: nothing is filtered
)

// Query asks whether a connection reaches a guest.
type Query struct {
	Src   netip.Addr
	Proto string // tcp, udp, icmp
	DPort int    // 0 for icmp
}

// Verdict is the outcome for a Query, with the rule that decided it. Unknown is
// returned, never a guess, whenever a rule that precedes the decision cannot be
// evaluated (an unrecognised macro, an address range, a service name).
type Verdict struct {
	Result  string `json:"result"`
	Rule    string `json:"rule,omitempty"`
	Default bool   `json:"default,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

type tri int

const (
	no tri = iota
	yes
	maybe
)

func and3(a, b tri) tri {
	if a == no || b == no {
		return no
	}
	if a == maybe || b == maybe {
		return maybe
	}
	return yes
}

func flag(f *proxmoxclient.FlexInt) bool { return f != nil && *f == 1 }

// GuestActive reports whether the guest's firewall filters anything: the
// datacenter firewall is on, the guest's own switch is on, and at least one
// network device carries firewall=1. PVE defaults all of these to off.
func GuestActive(cluster, guest Snapshot) bool {
	if !flag(optEnable(cluster)) || !flag(optEnable(guest)) {
		return false
	}
	for _, on := range guest.NICs {
		if on {
			return true
		}
	}
	return false
}

func optEnable(s Snapshot) *proxmoxclient.FlexInt {
	if s.Options == nil {
		return nil
	}
	return s.Options.Enable
}

// GuestPolicyIn is the default verdict for inbound traffic no rule matched.
// PVE defaults to DROP when the option is absent.
func GuestPolicyIn(guest Snapshot) string {
	if guest.Options != nil && guest.Options.PolicyIn != "" {
		return strings.ToUpper(guest.Options.PolicyIn)
	}
	return "DROP"
}

// Evaluate walks the guest's inbound rules in order and returns the first
// definite match, falling back to the guest's default inbound policy.
//
// Only the guest chain is evaluated: traffic to a guest crosses that guest's
// own rules, while datacenter and node rules protect the host itself. Security
// group rules are expanded from the datacenter groups.
func Evaluate(guest, cluster Snapshot, q Query) Verdict {
	if !GuestActive(cluster, guest) {
		return Verdict{Result: ResultUnfiltered, Reason: "guest firewall inactive"}
	}
	groups := map[string][]proxmoxclient.PVEFirewallRule{}
	for _, g := range cluster.Groups {
		groups[g.Group] = g.Rules
	}
	var flat []proxmoxclient.PVEFirewallRule
	for _, r := range guest.Rules {
		if r.Enable != 1 {
			continue
		}
		if r.Type == "group" {
			for _, gr := range groups[r.Action] {
				if gr.Enable == 1 {
					flat = append(flat, gr)
				}
			}
			continue
		}
		flat = append(flat, r)
	}

	unverifiable := ""
	for _, r := range flat {
		if r.Type != "in" {
			continue
		}
		switch ruleMatches(r, guest, cluster, q) {
		case no:
			continue
		case maybe:
			if unverifiable == "" {
				unverifiable = describeRule(r)
			}
			continue
		}
		if unverifiable != "" {
			return Verdict{Result: ResultUnknown, Rule: describeRule(r),
				Reason: "rule \"" + unverifiable + "\" could not be evaluated and precedes the match"}
		}
		return Verdict{Result: actionResult(r.Action), Rule: describeRule(r)}
	}
	if unverifiable != "" {
		return Verdict{Result: ResultUnknown, Reason: "rule \"" + unverifiable + "\" could not be evaluated"}
	}
	return Verdict{Result: actionResult(GuestPolicyIn(guest)), Default: true}
}

func actionResult(a string) string {
	if strings.EqualFold(a, "ACCEPT") {
		return ResultAllowed
	}
	return ResultDenied
}

func ruleMatches(r proxmoxclient.PVEFirewallRule, guest, cluster Snapshot, q Query) tri {
	res := yes
	if r.Iface != "" {
		res = maybe // the query carries no device
	}
	res = and3(res, matchAddr(r.Source, guest, cluster, q.Src))
	proto, ports, known := ruleService(r)
	if !known {
		return and3(res, maybe)
	}
	return and3(res, and3(matchProto(proto, q.Proto), matchPorts(ports, q.DPort, q.Proto)))
}

// macros maps the common PVE macros to their protocol and destination ports.
// A macro missing here makes the rule unevaluable rather than guessed at.
var macros = map[string]struct{ proto, ports string }{
	"HTTP":       {"tcp", "80"},
	"HTTPS":      {"tcp", "443"},
	"Web":        {"tcp", "80,443"},
	"SSH":        {"tcp", "22"},
	"SMTP":       {"tcp", "25"},
	"DNS":        {"any-dns", "53"},
	"Ping":       {"icmp", ""},
	"PostgreSQL": {"tcp", "5432"},
	"MySQL":      {"tcp", "3306"},
	"Redis":      {"tcp", "6379"},
	"MQTT":       {"tcp", "1883"},
	"RDP":        {"tcp", "3389"},
	"NTP":        {"udp", "123"},
}

func ruleService(r proxmoxclient.PVEFirewallRule) (proto, ports string, known bool) {
	if r.Macro != "" {
		m, ok := macros[r.Macro]
		if !ok {
			return "", "", false
		}
		return m.proto, m.ports, true
	}
	return strings.ToLower(r.Proto), r.Dport, true
}

func matchProto(rule, query string) tri {
	switch rule {
	case "", "any-dns":
		if rule == "any-dns" && query != "tcp" && query != "udp" {
			return no
		}
		return yes
	}
	if rule == strings.ToLower(query) {
		return yes
	}
	return no
}

func matchPorts(spec string, port int, proto string) tri {
	if spec == "" || strings.EqualFold(proto, "icmp") {
		return yes
	}
	res := no
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		lo, hi, ok := parsePortRange(part)
		if !ok {
			res = maybe // a service name such as "ssh"
			continue
		}
		if port >= lo && port <= hi {
			return yes
		}
	}
	return res
}

func parsePortRange(s string) (int, int, bool) {
	a, b, isRange := strings.Cut(s, ":")
	lo, err := strconv.Atoi(a)
	if err != nil {
		return 0, 0, false
	}
	if !isRange {
		return lo, lo, true
	}
	hi, err := strconv.Atoi(b)
	if err != nil {
		return 0, 0, false
	}
	return lo, hi, true
}

// matchAddr evaluates a rule's source against an address. An empty spec means
// any; a list is a union.
func matchAddr(spec string, guest, cluster Snapshot, ip netip.Addr) tri {
	if strings.TrimSpace(spec) == "" {
		return yes
	}
	res := no
	for _, part := range strings.Split(spec, ",") {
		switch matchOne(strings.TrimSpace(part), guest, cluster, ip) {
		case yes:
			return yes
		case maybe:
			res = maybe
		}
	}
	return res
}

func matchOne(part string, guest, cluster Snapshot, ip netip.Addr) tri {
	switch {
	case strings.HasPrefix(part, "+"):
		set, ok := findIPSet(strings.TrimPrefix(part, "+"), guest, cluster)
		if !ok {
			return maybe
		}
		return matchSet(set, ip)
	case isLiteral(part):
		return matchCIDR(part, ip)
	case strings.Contains(part, "-"):
		return maybe // address range
	}
	// Otherwise an alias name.
	if cidr, ok := findAlias(part, guest, cluster); ok {
		return matchOne(cidr, guest, cluster, ip)
	}
	return maybe
}

func isLiteral(s string) bool {
	if _, err := netip.ParsePrefix(s); err == nil {
		return true
	}
	_, err := netip.ParseAddr(s)
	return err == nil
}

func matchCIDR(s string, ip netip.Addr) tri {
	if p, err := netip.ParsePrefix(s); err == nil {
		if p.Contains(ip) {
			return yes
		}
		return no
	}
	if a, err := netip.ParseAddr(s); err == nil && a == ip {
		return yes
	}
	return no
}

// objectScopes resolves the name of an alias or IP set the way pve-firewall
// does: "guest/x" and "dc/x" name one level, a bare name is looked up in the
// guest first, then in the datacenter.
func objectScopes(name string, guest, cluster Snapshot) (string, []Snapshot) {
	if n, ok := strings.CutPrefix(name, "dc/"); ok {
		return n, []Snapshot{cluster}
	}
	if n, ok := strings.CutPrefix(name, "guest/"); ok {
		return n, []Snapshot{guest}
	}
	return name, []Snapshot{guest, cluster}
}

func findIPSet(name string, guest, cluster Snapshot) (proxmoxclient.PVEFirewallIPSet, bool) {
	name, scopes := objectScopes(name, guest, cluster)
	for _, src := range scopes {
		for _, s := range src.IPSets {
			if s.Name == name {
				return s, true
			}
		}
	}
	return proxmoxclient.PVEFirewallIPSet{}, false
}

// findAlias ignores case, as pve-firewall lowercases alias names.
func findAlias(name string, guest, cluster Snapshot) (string, bool) {
	name, scopes := objectScopes(name, guest, cluster)
	for _, src := range scopes {
		for _, a := range src.Aliases {
			if strings.EqualFold(a.Name, name) {
				return a.CIDR, true
			}
		}
	}
	return "", false
}

// matchSet applies PVE's set semantics: an address is in the set when a plain
// entry matches and no "!" (nomatch) entry does.
func matchSet(set proxmoxclient.PVEFirewallIPSet, ip netip.Addr) tri {
	in := no
	for _, e := range set.Entries {
		m := matchCIDR(e.CIDR, ip)
		if !isLiteral(e.CIDR) {
			m = maybe // alias or hostname inside the set
		}
		switch {
		case e.NoMatch != 0 && m == yes:
			return no
		case e.NoMatch != 0 && m == maybe:
			return maybe
		case e.NoMatch == 0 && m == yes:
			in = yes
		case e.NoMatch == 0 && m == maybe && in == no:
			in = maybe
		}
	}
	return in
}
