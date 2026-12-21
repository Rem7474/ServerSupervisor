package proxmox

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/proxmoxclient"
)

// FirewallTarget names the scope a rule write applies to: the connection, the
// scope kind (cluster, node, lxc, qemu) and its ref ("node" or "node/vmid",
// empty for the datacenter), as returned by FirewallScope.
type FirewallTarget struct {
	ConnectionID string `json:"connection_id"`
	Kind         string `json:"kind"`
	Ref          string `json:"ref"`
}

// errFirewallChanged refuses a write whose author looked at an older version of
// the firewall: rules are addressed by position, so writing blind could hit
// another rule than the one they chose.
var errFirewallChanged = apperr.Conflict("the firewall changed since it was loaded; reload and try again")

// FirewallRuleInput is the editable description of a rule. Pos on create
// inserts at that position (nil appends); MoveTo on update repositions the
// rule. Revision is the one served with the scope; it is required to update or
// delete a rule.
type FirewallRuleInput struct {
	Type     string `json:"type"`
	Action   string `json:"action"`
	Enable   bool   `json:"enable"`
	Source   string `json:"source"`
	Dest     string `json:"dest"`
	Proto    string `json:"proto"`
	Sport    string `json:"sport"`
	Dport    string `json:"dport"`
	Macro    string `json:"macro"`
	Iface    string `json:"iface"`
	Log      string `json:"log"`
	Comment  string `json:"comment"`
	ICMPType string `json:"icmp_type"`
	Pos      *int   `json:"pos"`
	MoveTo   *int   `json:"move_to"`
	Revision string `json:"revision"`
}

var (
	fwAddrRe  = regexp.MustCompile(`^[A-Za-z0-9_.:/,+!-]{1,255}$`)
	fwPortRe  = regexp.MustCompile(`^[A-Za-z0-9_:,-]{1,100}$`)
	fwWordRe  = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)
	fwIfaceRe = regexp.MustCompile(`^net\d{1,2}$`)
)

var (
	fwActions  = map[string]bool{"ACCEPT": true, "DROP": true, "REJECT": true}
	fwLogLevel = map[string]bool{"nolog": true, "emerg": true, "alert": true, "crit": true, "err": true, "warning": true, "notice": true, "info": true, "debug": true}
)

// portCovered reports whether a PVE port list ("22", "80,443", "8000:9000")
// includes the numeric port. Service names are not resolved.
func portCovered(list string, port int) bool {
	for _, part := range strings.Split(list, ",") {
		part = strings.TrimSpace(part)
		lo, hi, isRange := strings.Cut(part, ":")
		a, errA := strconv.Atoi(lo)
		if errA != nil {
			continue
		}
		b := a
		if isRange {
			var errB error
			if b, errB = strconv.Atoi(hi); errB != nil {
				continue
			}
		}
		if a <= port && port <= b {
			return true
		}
	}
	return false
}

func anySource(s string) bool { return s == "" || s == "0.0.0.0/0" || s == "::/0" }

// validateFirewallRule checks a rule before it is sent to PVE and refuses the
// shapes that would cut an administrator off the datacenter or a node: an
// inbound DROP/REJECT from anywhere that covers the web interface (8006), SSH
// (22) or everything. The check is a safety net, not a policy engine: PVE
// still applies its own validation.
func validateFirewallRule(kind string, in FirewallRuleInput) (proxmoxclient.FirewallRuleSpec, error) {
	var zero proxmoxclient.FirewallRuleSpec
	if in.Type != "in" && in.Type != "out" {
		return zero, apperr.Validation("type must be in or out")
	}
	if !fwActions[in.Action] {
		return zero, apperr.Validation("action must be ACCEPT, DROP or REJECT")
	}
	for name, v := range map[string]string{"source": in.Source, "dest": in.Dest} {
		if v != "" && !fwAddrRe.MatchString(v) {
			return zero, apperr.Validation(fmt.Sprintf("invalid %s", name))
		}
	}
	for name, v := range map[string]string{"sport": in.Sport, "dport": in.Dport} {
		if v != "" && !fwPortRe.MatchString(v) {
			return zero, apperr.Validation(fmt.Sprintf("invalid %s", name))
		}
	}
	for name, v := range map[string]string{"proto": in.Proto, "macro": in.Macro, "icmp_type": in.ICMPType} {
		if v != "" && !fwWordRe.MatchString(v) {
			return zero, apperr.Validation(fmt.Sprintf("invalid %s", name))
		}
	}
	if in.Iface != "" && !fwIfaceRe.MatchString(in.Iface) {
		return zero, apperr.Validation("iface must look like net0")
	}
	if in.Iface != "" && (kind == string(proxmoxclient.FirewallCluster) || kind == string(proxmoxclient.FirewallNode)) {
		return zero, apperr.Validation("iface only applies to guest rules")
	}
	if in.Log != "" && !fwLogLevel[in.Log] {
		return zero, apperr.Validation("invalid log level")
	}
	if len(in.Comment) > 255 || strings.ContainsAny(in.Comment, "\r\n") {
		return zero, apperr.Validation("comment must be a single line of at most 255 characters")
	}
	if in.Macro != "" && (in.Proto != "" || in.Dport != "" || in.Sport != "") {
		return zero, apperr.Validation("a macro replaces proto and ports; set one or the other")
	}
	if in.Proto != "tcp" && in.Proto != "udp" && (in.Dport != "" || in.Sport != "") {
		return zero, apperr.Validation("ports need proto tcp or udp")
	}

	host := kind == string(proxmoxclient.FirewallCluster) || kind == string(proxmoxclient.FirewallNode)
	if host && in.Enable && in.Type == "in" && in.Action != "ACCEPT" && anySource(in.Source) {
		switch {
		case in.Macro == "" && in.Proto == "" && in.Dport == "":
			return zero, apperr.Validation("this rule would block all inbound traffic, including access to Proxmox")
		case portCovered(in.Dport, 8006) || portCovered(in.Dport, 22):
			return zero, apperr.Validation("this rule would block the Proxmox web interface or SSH from every address; restrict the source")
		case strings.EqualFold(in.Macro, "SSH"):
			return zero, apperr.Validation("this rule would block SSH from every address; restrict the source")
		}
	}
	return proxmoxclient.FirewallRuleSpec{
		Type: in.Type, Action: in.Action, Enable: in.Enable, Source: in.Source, Dest: in.Dest,
		Proto: in.Proto, Sport: in.Sport, Dport: in.Dport, Macro: in.Macro, Iface: in.Iface,
		Log: in.Log, Comment: strings.TrimSpace(in.Comment), ICMPType: in.ICMPType,
	}, nil
}

func parseFirewallScope(kind, ref string) (proxmoxclient.FirewallScope, error) {
	switch proxmoxclient.FirewallScopeKind(kind) {
	case proxmoxclient.FirewallCluster:
		return proxmoxclient.FirewallScope{Kind: proxmoxclient.FirewallCluster}, nil
	case proxmoxclient.FirewallNode:
		return proxmoxclient.FirewallScope{Kind: proxmoxclient.FirewallNode, Node: ref}, nil
	case proxmoxclient.FirewallLXC, proxmoxclient.FirewallQEMU:
		node, id, ok := strings.Cut(ref, "/")
		vmid, err := strconv.Atoi(id)
		if !ok || err != nil || vmid <= 0 {
			return proxmoxclient.FirewallScope{}, apperr.Validation("ref must be node/vmid for a guest scope")
		}
		return proxmoxclient.FirewallScope{Kind: proxmoxclient.FirewallScopeKind(kind), Node: node, VMID: vmid}, nil
	}
	return proxmoxclient.FirewallScope{}, apperr.Validation("kind must be cluster, node, lxc or qemu")
}

// firewallWriteTarget resolves a target to a PVE client. The scope must be one
// the poller already reads successfully, so a write can only reach a known,
// readable part of the firewall.
func (s *Service) firewallWriteTarget(ctx context.Context, t FirewallTarget) (*proxmoxclient.Client, database.ProxmoxConnectionFull, proxmoxclient.FirewallScope, error) {
	var conn database.ProxmoxConnectionFull
	scope, err := parseFirewallScope(t.Kind, t.Ref)
	if err != nil {
		return nil, conn, scope, err
	}
	scopes, _, err := s.loadFirewallScopes(ctx, t.ConnectionID)
	if err != nil {
		return nil, conn, scope, err
	}
	known := false
	for _, sc := range scopes {
		if sc.Kind == t.Kind && sc.Ref == t.Ref && sc.Access == "ok" {
			known = true
		}
	}
	if !known {
		return nil, conn, scope, apperr.NotFound("firewall scope not found or not readable")
	}
	conns, err := s.repo.GetEnabledProxmoxConnections(ctx)
	if err != nil {
		return nil, conn, scope, apperr.Internal(err)
	}
	for _, c := range conns {
		if c.ID == t.ConnectionID {
			conn = c
		}
	}
	if conn.ID == "" || conn.TokenSecret == "" {
		return nil, conn, scope, apperr.BadGateway("connection not found or disabled")
	}
	return proxmoxclient.New(conn.APIURL, conn.TokenID, conn.TokenSecret, conn.InsecureSkipVerify), conn, scope, nil
}

func ruleSummary(t FirewallTarget, pos string, in FirewallRuleInput) string {
	return fmt.Sprintf("connection=%s scope=%s/%s pos=%s type=%s action=%s enable=%t proto=%s source=%s dest=%s dport=%s macro=%s",
		t.ConnectionID, t.Kind, t.Ref, pos, in.Type, in.Action, in.Enable, in.Proto, in.Source, in.Dest, in.Dport, in.Macro)
}

// finishFirewallWrite audits the write and, when it succeeded, re-reads the
// scope so the stored view (and the change history) reflect it at once.
func (s *Service) finishFirewallWrite(ctx context.Context, actor Actor, action, details string, client *proxmoxclient.Client, conn database.ProxmoxConnectionFull, scope proxmoxclient.FirewallScope, err error) error {
	if err != nil {
		out := error(apperr.BadGateway(err.Error()))
		if proxmoxclient.IsPermissionDenied(err) {
			out = apperr.Forbidden("the Proxmox token cannot modify this firewall")
		}
		s.audit(ctx, actor, action, details, out)
		return out
	}
	s.audit(ctx, actor, action, details, nil)
	s.poller.pollFirewallScope(ctx, client, conn, scope)
	return nil
}

// liveRules re-reads a scope from PVE and checks that it still is the
// configuration identified by revision, returning its rules (positions and
// digests included). On a mismatch the stored view is refreshed so that a
// reload shows the current state.
func (s *Service) liveRules(ctx context.Context, client *proxmoxclient.Client, conn database.ProxmoxConnectionFull, scope proxmoxclient.FirewallScope, revision string) ([]proxmoxclient.PVEFirewallRule, error) {
	if revision == "" {
		return nil, apperr.Validation("revision is required")
	}
	snap, err := collectFirewall(client, scope)
	if err != nil {
		return nil, apperr.BadGateway(err.Error())
	}
	if snap.Hash() != revision {
		s.poller.pollFirewallScope(ctx, client, conn, scope)
		return nil, errFirewallChanged
	}
	return snap.Rules, nil
}

// FirewallRuleCreate adds a rule to a scope.
func (s *Service) FirewallRuleCreate(ctx context.Context, t FirewallTarget, in FirewallRuleInput, actor Actor) error {
	spec, err := validateFirewallRule(t.Kind, in)
	if err != nil {
		return err
	}
	client, conn, scope, err := s.firewallWriteTarget(ctx, t)
	if err != nil {
		return err
	}
	// An insertion at a position depends on what is there; an append does not.
	if in.Pos != nil || in.Revision != "" {
		if _, err := s.liveRules(ctx, client, conn, scope, in.Revision); err != nil {
			return err
		}
	}
	pos := -1
	if in.Pos != nil {
		pos = *in.Pos
	}
	werr := client.CreateFirewallRule(scope, spec, pos)
	return s.finishFirewallWrite(ctx, actor, "proxmox_firewall_rule_create", ruleSummary(t, strconv.Itoa(pos), in), client, conn, scope, werr)
}

// FirewallRuleUpdate rewrites the rule at pos, optionally moving it.
func (s *Service) FirewallRuleUpdate(ctx context.Context, t FirewallTarget, pos int, in FirewallRuleInput, actor Actor) error {
	if pos < 0 {
		return apperr.Validation("invalid rule position")
	}
	spec, err := validateFirewallRule(t.Kind, in)
	if err != nil {
		return err
	}
	client, conn, scope, err := s.firewallWriteTarget(ctx, t)
	if err != nil {
		return err
	}
	rules, err := s.liveRules(ctx, client, conn, scope, in.Revision)
	if err != nil {
		return err
	}
	if pos >= len(rules) {
		return apperr.NotFound("no rule at this position")
	}
	moveTo := -1
	if in.MoveTo != nil {
		moveTo = *in.MoveTo
	}
	werr := client.UpdateFirewallRule(scope, pos, spec, moveTo, rules[pos].Digest)
	return s.finishFirewallWrite(ctx, actor, "proxmox_firewall_rule_update", ruleSummary(t, strconv.Itoa(pos), in), client, conn, scope, werr)
}

// FirewallRuleDelete removes the rule at pos.
func (s *Service) FirewallRuleDelete(ctx context.Context, t FirewallTarget, pos int, revision string, actor Actor) error {
	if pos < 0 {
		return apperr.Validation("invalid rule position")
	}
	client, conn, scope, err := s.firewallWriteTarget(ctx, t)
	if err != nil {
		return err
	}
	rules, err := s.liveRules(ctx, client, conn, scope, revision)
	if err != nil {
		return err
	}
	if pos >= len(rules) {
		return apperr.NotFound("no rule at this position")
	}
	werr := client.DeleteFirewallRule(scope, pos, rules[pos].Digest)
	details := fmt.Sprintf("connection=%s scope=%s/%s pos=%d", t.ConnectionID, t.Kind, t.Ref, pos)
	return s.finishFirewallWrite(ctx, actor, "proxmox_firewall_rule_delete", details, client, conn, scope, werr)
}
