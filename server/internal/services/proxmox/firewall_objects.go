package proxmox

import (
	"context"
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"strings"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/proxmoxclient"
	"github.com/serversupervisor/server/internal/pvefirewall"
)

// Writes to the objects firewall rules refer to: scope options, aliases, IP
// sets and security groups. Rules are in firewall_write.go.

// managementIPSet is the datacenter IP set PVE opens the web interface and SSH
// to; narrowing it can lock the administrator out.
const managementIPSet = "management"

var (
	fwNameRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{1,63}$`)
	fwRefRe  = regexp.MustCompile(`^((dc|guest)/)?[A-Za-z][A-Za-z0-9_-]{1,63}$`)
)

// FirewallOptionsInput changes the options of a scope. Only the fields that are
// set are written; Revision is the one served with the scope.
type FirewallOptionsInput struct {
	Revision       string `json:"revision"`
	ConfirmLockout bool   `json:"confirm_lockout"`
	Enable         *bool  `json:"enable"`
	PolicyIn       string `json:"policy_in"`
	PolicyOut      string `json:"policy_out"`
	PolicyForward  string `json:"policy_forward"`
	DHCP           *bool  `json:"dhcp"`
	IPFilter       *bool  `json:"ipfilter"`
	MACFilter      *bool  `json:"macfilter"`
	NDP            *bool  `json:"ndp"`
	RADV           *bool  `json:"radv"`
	NFTables       *bool  `json:"nftables"`
	NoSmurfs       *bool  `json:"nosmurfs"`
	EBTables       *bool  `json:"ebtables"`
}

// FirewallObjectInput describes an alias, an IP set, a set member or a security
// group. Which fields matter depends on the operation.
type FirewallObjectInput struct {
	Name           string `json:"name"`
	CIDR           string `json:"cidr"`
	Comment        string `json:"comment"`
	NoMatch        bool   `json:"nomatch"`
	ConfirmLockout bool   `json:"confirm_lockout"`
}

// Operations on a firewall object.
const (
	FirewallCreate = "create"
	FirewallUpdate = "update"
	FirewallDelete = "delete"
)

func isGuestScope(kind string) bool { return isGuestKind(kind) }

// values turns the set fields into PVE parameters, refusing those the scope
// kind does not have.
func (in FirewallOptionsInput) values(kind string) (url.Values, error) {
	v := url.Values{}
	cluster := kind == string(proxmoxclient.FirewallCluster)
	node := kind == string(proxmoxclient.FirewallNode)
	guest := isGuestScope(kind)
	refuse := func(name string) error {
		return apperr.Validation(fmt.Sprintf("%s is not an option of this scope", name))
	}
	flags := []struct {
		name    string
		value   *bool
		allowed bool
	}{
		{"enable", in.Enable, true},
		{"dhcp", in.DHCP, guest}, {"ipfilter", in.IPFilter, guest}, {"macfilter", in.MACFilter, guest},
		{"ndp", in.NDP, guest}, {"radv", in.RADV, guest},
		{"nftables", in.NFTables, node}, {"nosmurfs", in.NoSmurfs, node},
		{"ebtables", in.EBTables, cluster},
	}
	for _, f := range flags {
		if f.value == nil {
			continue
		}
		if !f.allowed {
			return nil, refuse(f.name)
		}
		if *f.value {
			v.Set(f.name, "1")
		} else {
			v.Set(f.name, "0")
		}
	}
	policies := []struct {
		name, value string
		allowed     bool
		reject      bool
	}{
		{"policy_in", in.PolicyIn, cluster || guest, true},
		{"policy_out", in.PolicyOut, cluster || guest, true},
		{"policy_forward", in.PolicyForward, cluster, false},
	}
	for _, p := range policies {
		if p.value == "" {
			continue
		}
		if !p.allowed {
			return nil, refuse(p.name)
		}
		if !fwActions[p.value] || (!p.reject && p.value == "REJECT") {
			return nil, apperr.Validation("invalid " + p.name)
		}
		v.Set(p.name, p.value)
	}
	if len(v) == 0 {
		return nil, apperr.Validation("no option to change")
	}
	return v, nil
}

// opensWebUI reports whether an enabled inbound ACCEPT rule covers port 8006.
func opensWebUI(rules []proxmoxclient.PVEFirewallRule) bool {
	for _, r := range rules {
		if r.Enable != 1 || r.Type != "in" || r.Action != "ACCEPT" || r.Macro != "" {
			continue
		}
		if r.Proto != "" && r.Proto != "tcp" {
			continue
		}
		if r.Dport == "" || portCovered(r.Dport, 8006) {
			return true
		}
	}
	return false
}

// cutsWebAccess reports whether a datacenter option change makes the host
// firewall start dropping inbound traffic while no rule opens the web
// interface. PVE still lets the local network through its management set, so
// this asks for a confirmation rather than refusing.
func cutsWebAccess(before pvefirewall.Snapshot, in FirewallOptionsInput, hostRules []proxmoxclient.PVEFirewallRule) bool {
	enabled, policy := false, "DROP"
	if o := before.Options; o != nil {
		enabled = o.Enable != nil && *o.Enable == 1
		if o.PolicyIn != "" {
			policy = o.PolicyIn
		}
	}
	wasClosed := enabled && policy != "ACCEPT"
	if in.Enable != nil {
		enabled = *in.Enable
	}
	if in.PolicyIn != "" {
		policy = in.PolicyIn
	}
	return !wasClosed && enabled && policy != "ACCEPT" && !opensWebUI(hostRules)
}

// hostRules gathers the datacenter and node rules of a connection, security
// groups expanded.
func hostRules(scopes []pvefirewall.ScopeSnapshot) []proxmoxclient.PVEFirewallRule {
	groups := map[string][]proxmoxclient.PVEFirewallRule{}
	for _, sc := range scopes {
		for _, g := range sc.Snap.Groups {
			groups[g.Group] = g.Rules
		}
	}
	var out []proxmoxclient.PVEFirewallRule
	for _, sc := range scopes {
		if isGuestScope(sc.Kind) {
			continue
		}
		for _, r := range sc.Snap.Rules {
			if r.Type == "group" {
				if r.Enable == 1 {
					out = append(out, groups[r.Action]...)
				}
				continue
			}
			out = append(out, r)
		}
	}
	return out
}

// groupUsedByHost reports whether the datacenter or a node includes the group.
func groupUsedByHost(scopes []pvefirewall.ScopeSnapshot, group string) bool {
	for _, sc := range scopes {
		if isGuestScope(sc.Kind) {
			continue
		}
		for _, r := range sc.Snap.Rules {
			if r.Type == "group" && r.Action == group {
				return true
			}
		}
	}
	return false
}

// namesObject reports whether a rule address or set member refers to name.
func namesObject(spec, name string) bool {
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimPrefix(strings.TrimSpace(part), "+")
		part = strings.TrimPrefix(strings.TrimPrefix(part, "dc/"), "guest/")
		if part == name {
			return true
		}
	}
	return false
}

// objectUsedBy returns the first scope that still refers to an alias or IP set
// of the target scope. A datacenter object is visible everywhere, a guest one
// only to its guest.
func objectUsedBy(scopes []pvefirewall.ScopeSnapshot, t FirewallTarget, name string) string {
	for _, sc := range scopes {
		if t.Kind != string(proxmoxclient.FirewallCluster) && (sc.Kind != t.Kind || sc.Ref != t.Ref) {
			continue
		}
		rules := append([]proxmoxclient.PVEFirewallRule{}, sc.Snap.Rules...)
		for _, g := range sc.Snap.Groups {
			rules = append(rules, g.Rules...)
		}
		used := false
		for _, r := range rules {
			used = used || namesObject(r.Source, name) || namesObject(r.Dest, name)
		}
		for _, set := range sc.Snap.IPSets {
			for _, e := range set.Entries {
				used = used || namesObject(e.CIDR, name)
			}
		}
		if used {
			return strings.TrimSpace(sc.Kind + " " + sc.Ref)
		}
	}
	return ""
}

// FirewallSetOptions changes the options of a scope.
func (s *Service) FirewallSetOptions(ctx context.Context, t FirewallTarget, in FirewallOptionsInput, actor Actor) error {
	if t.Group != "" {
		return apperr.Validation("a security group has no options")
	}
	values, err := in.values(t.Kind)
	if err != nil {
		return err
	}
	client, conn, scope, err := s.firewallWriteTarget(ctx, t)
	if err != nil {
		return err
	}
	live, err := s.liveScope(ctx, client, conn, scope, in.Revision)
	if err != nil {
		return err
	}
	if scope.Kind == proxmoxclient.FirewallCluster && !in.ConfirmLockout {
		stored, _, err := s.loadFirewallScopes(ctx, t.ConnectionID)
		if err != nil {
			return err
		}
		if cutsWebAccess(live, in, hostRules(stored)) {
			return apperr.ConfirmationRequired("no rule opens the Proxmox web interface (8006): this change can cut remote access")
		}
	}
	werr := client.SetFirewallOptions(scope, values)
	details := fmt.Sprintf("connection=%s scope=%s/%s options=%s", t.ConnectionID, t.Kind, t.Ref, values.Encode())
	return s.finishFirewallWrite(ctx, actor, "proxmox_firewall_options_update", details, client, conn, scope, werr)
}

// objectWrite resolves the target, runs the checks, performs the write and
// audits it under action.
func (s *Service) objectWrite(ctx context.Context, t FirewallTarget, actor Actor, action, object string,
	check func([]pvefirewall.ScopeSnapshot) error,
	write func(*proxmoxclient.Client, proxmoxclient.FirewallScope) error) error {
	if t.Group != "" {
		return apperr.Validation("objects do not live in a security group")
	}
	if t.Kind == string(proxmoxclient.FirewallNode) {
		return apperr.Validation("a node has no aliases or IP sets")
	}
	client, conn, scope, err := s.firewallWriteTarget(ctx, t)
	if err != nil {
		return err
	}
	if check != nil {
		stored, _, err := s.loadFirewallScopes(ctx, t.ConnectionID)
		if err != nil {
			return err
		}
		if err := check(stored); err != nil {
			return err
		}
	}
	details := fmt.Sprintf("connection=%s scope=%s/%s %s", t.ConnectionID, t.Kind, t.Ref, object)
	return s.finishFirewallWrite(ctx, actor, action, details, client, conn, scope, write(client, scope))
}

func checkComment(c string) error {
	if len(c) > 255 || strings.ContainsAny(c, "\r\n") {
		return apperr.Validation("comment must be a single line of at most 255 characters")
	}
	return nil
}

func checkName(name string) error {
	if !fwNameRe.MatchString(name) {
		return apperr.Validation("name must start with a letter and hold 2 to 64 letters, digits, - or _")
	}
	return nil
}

func isAddress(s string) bool {
	if _, err := netip.ParsePrefix(s); err == nil {
		return true
	}
	_, err := netip.ParseAddr(s)
	return err == nil
}

// refuseIfUsed forbids removing an object that rules or sets still name.
func refuseIfUsed(t FirewallTarget, name string) func([]pvefirewall.ScopeSnapshot) error {
	return func(scopes []pvefirewall.ScopeSnapshot) error {
		if where := objectUsedBy(scopes, t, name); where != "" {
			return apperr.Conflict(fmt.Sprintf("%q is still used by the %s firewall", name, where))
		}
		return nil
	}
}

// FirewallAlias creates, updates or deletes an alias.
func (s *Service) FirewallAlias(ctx context.Context, t FirewallTarget, op string, in FirewallObjectInput, actor Actor) error {
	if err := checkName(in.Name); err != nil {
		return err
	}
	if err := checkComment(in.Comment); err != nil {
		return err
	}
	if op != FirewallDelete && !isAddress(in.CIDR) {
		return apperr.Validation("cidr must be an IP address or a network")
	}
	var check func([]pvefirewall.ScopeSnapshot) error
	var write func(*proxmoxclient.Client, proxmoxclient.FirewallScope) error
	switch op {
	case FirewallCreate:
		write = func(c *proxmoxclient.Client, sc proxmoxclient.FirewallScope) error {
			return c.CreateFirewallAlias(sc, in.Name, in.CIDR, in.Comment)
		}
	case FirewallUpdate:
		write = func(c *proxmoxclient.Client, sc proxmoxclient.FirewallScope) error {
			return c.UpdateFirewallAlias(sc, in.Name, in.CIDR, in.Comment)
		}
	case FirewallDelete:
		check = refuseIfUsed(t, in.Name)
		write = func(c *proxmoxclient.Client, sc proxmoxclient.FirewallScope) error {
			return c.DeleteFirewallAlias(sc, in.Name)
		}
	default:
		return apperr.Validation("unknown operation")
	}
	return s.objectWrite(ctx, t, actor, "proxmox_firewall_alias_"+op,
		fmt.Sprintf("alias=%s cidr=%s", in.Name, in.CIDR), check, write)
}

// FirewallIPSet creates or deletes an IP set.
func (s *Service) FirewallIPSet(ctx context.Context, t FirewallTarget, op string, in FirewallObjectInput, actor Actor) error {
	if err := checkName(in.Name); err != nil {
		return err
	}
	if err := checkComment(in.Comment); err != nil {
		return err
	}
	var check func([]pvefirewall.ScopeSnapshot) error
	var write func(*proxmoxclient.Client, proxmoxclient.FirewallScope) error
	switch op {
	case FirewallCreate:
		write = func(c *proxmoxclient.Client, sc proxmoxclient.FirewallScope) error {
			return c.CreateFirewallIPSet(sc, in.Name, in.Comment)
		}
	case FirewallDelete:
		check = refuseIfUsed(t, in.Name)
		write = func(c *proxmoxclient.Client, sc proxmoxclient.FirewallScope) error {
			return c.DeleteFirewallIPSet(sc, in.Name)
		}
	default:
		return apperr.Validation("unknown operation")
	}
	return s.objectWrite(ctx, t, actor, "proxmox_firewall_ipset_"+op, "ipset="+in.Name, check, write)
}

// FirewallIPSetEntry adds, updates or removes a member of an IP set.
func (s *Service) FirewallIPSetEntry(ctx context.Context, t FirewallTarget, set, op string, in FirewallObjectInput, actor Actor) error {
	if err := checkName(set); err != nil {
		return err
	}
	if err := checkComment(in.Comment); err != nil {
		return err
	}
	if !isAddress(in.CIDR) && !fwRefRe.MatchString(in.CIDR) {
		return apperr.Validation("cidr must be an IP address, a network or an alias")
	}
	var check func([]pvefirewall.ScopeSnapshot) error
	// Adding only widens the management set; changing it can narrow it.
	if set == managementIPSet && op != FirewallCreate && !in.ConfirmLockout {
		check = func([]pvefirewall.ScopeSnapshot) error {
			return apperr.ConfirmationRequired("the management set controls who reaches the Proxmox web interface and SSH")
		}
	}
	var write func(*proxmoxclient.Client, proxmoxclient.FirewallScope) error
	switch op {
	case FirewallCreate:
		write = func(c *proxmoxclient.Client, sc proxmoxclient.FirewallScope) error {
			return c.AddFirewallIPSetEntry(sc, set, in.CIDR, in.Comment, in.NoMatch)
		}
	case FirewallUpdate:
		write = func(c *proxmoxclient.Client, sc proxmoxclient.FirewallScope) error {
			return c.UpdateFirewallIPSetEntry(sc, set, in.CIDR, in.Comment, in.NoMatch)
		}
	case FirewallDelete:
		write = func(c *proxmoxclient.Client, sc proxmoxclient.FirewallScope) error {
			return c.DeleteFirewallIPSetEntry(sc, set, in.CIDR)
		}
	default:
		return apperr.Validation("unknown operation")
	}
	return s.objectWrite(ctx, t, actor, "proxmox_firewall_ipset_entry_"+op,
		fmt.Sprintf("ipset=%s cidr=%s nomatch=%t", set, in.CIDR, in.NoMatch), check, write)
}

// FirewallGroup creates or deletes a datacenter security group.
func (s *Service) FirewallGroup(ctx context.Context, t FirewallTarget, op string, in FirewallObjectInput, actor Actor) error {
	if t.Kind != string(proxmoxclient.FirewallCluster) {
		return apperr.Validation("security groups belong to the datacenter")
	}
	if err := checkName(in.Name); err != nil {
		return err
	}
	if err := checkComment(in.Comment); err != nil {
		return err
	}
	var check func([]pvefirewall.ScopeSnapshot) error
	var write func(*proxmoxclient.Client, proxmoxclient.FirewallScope) error
	switch op {
	case FirewallCreate:
		write = func(c *proxmoxclient.Client, _ proxmoxclient.FirewallScope) error {
			return c.CreateFirewallGroup(in.Name, in.Comment)
		}
	case FirewallDelete:
		check = func(scopes []pvefirewall.ScopeSnapshot) error {
			for _, sc := range scopes {
				for _, r := range sc.Snap.Rules {
					if r.Type == "group" && r.Action == in.Name {
						return apperr.Conflict(fmt.Sprintf("group %q is still included by the %s firewall",
							in.Name, strings.TrimSpace(sc.Kind+" "+sc.Ref)))
					}
				}
			}
			return nil
		}
		write = func(c *proxmoxclient.Client, _ proxmoxclient.FirewallScope) error {
			return c.DeleteFirewallGroup(in.Name)
		}
	default:
		return apperr.Validation("unknown operation")
	}
	return s.objectWrite(ctx, t, actor, "proxmox_firewall_group_"+op, "group="+in.Name, check, write)
}

// FirewallMacros returns the macros the connection's PVE version knows.
func (s *Service) FirewallMacros(ctx context.Context, connID string) ([]proxmoxclient.PVEFirewallMacro, error) {
	conns, err := s.repo.GetEnabledProxmoxConnections(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	var conn database.ProxmoxConnectionFull
	for _, c := range conns {
		if c.ID == connID {
			conn = c
		}
	}
	if conn.ID == "" || conn.TokenSecret == "" {
		return nil, apperr.NotFound("connection not found or disabled").I18n(apperr.CodeProxmoxConnectionGone, nil)
	}
	out, err := proxmoxclient.New(conn.APIURL, conn.TokenID, conn.TokenSecret, conn.InsecureSkipVerify).GetFirewallMacros()
	if err != nil {
		return nil, apperr.BadGateway(err.Error())
	}
	if out == nil {
		out = []proxmoxclient.PVEFirewallMacro{}
	}
	return out, nil
}
