package proxmox

import (
	"context"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/proxmoxclient"
	"github.com/serversupervisor/server/internal/pvefirewall"
)

// FirewallPreviewInput is a rule being edited and the connection to test it
// with. EditPos names the rule it replaces; nil means a new rule, placed at
// Rule.Pos or at the end.
type FirewallPreviewInput struct {
	Rule    FirewallRuleInput `json:"rule"`
	EditPos *int              `json:"edit_pos"`
	Guest   string            `json:"guest"`
	Src     string            `json:"src"`
	Proto   string            `json:"proto"`
	DPort   int               `json:"dport"`
}

// FirewallPreviewResult is the verdict for the same connection before and after
// the change.
type FirewallPreviewResult struct {
	Before pvefirewall.Verdict `json:"before"`
	After  pvefirewall.Verdict `json:"after"`
}

func previewRule(spec proxmoxclient.FirewallRuleSpec) proxmoxclient.PVEFirewallRule {
	r := proxmoxclient.PVEFirewallRule{
		Type: spec.Type, Action: spec.Action, Source: spec.Source, Dest: spec.Dest, Proto: spec.Proto,
		Sport: spec.Sport, Dport: spec.Dport, Macro: spec.Macro, Iface: spec.Iface, Comment: spec.Comment,
	}
	if spec.Enable {
		r.Enable = 1
	}
	return r
}

// withRule returns a copy of rules with rule replacing the one at editPos, or
// inserted at insertAt (nil appends).
func withRule(rules []proxmoxclient.PVEFirewallRule, rule proxmoxclient.PVEFirewallRule, editPos, insertAt *int) ([]proxmoxclient.PVEFirewallRule, error) {
	out := append([]proxmoxclient.PVEFirewallRule{}, rules...)
	if editPos != nil {
		if *editPos < 0 || *editPos >= len(out) {
			return nil, apperr.NotFound("no rule at this position")
		}
		out[*editPos] = rule
		return out, nil
	}
	at := len(out)
	if insertAt != nil && *insertAt >= 0 && *insertAt < at {
		at = *insertAt
	}
	return append(out[:at], append([]proxmoxclient.PVEFirewallRule{rule}, out[at:]...)...), nil
}

// FirewallPreview evaluates a connection to a guest with and without a rule
// change, from the stored snapshots. Nothing is written. The change applies to
// the guest's own rules or to a security group it may include: datacenter and
// node rules do not filter traffic to a guest.
func (s *Service) FirewallPreview(ctx context.Context, t FirewallTarget, in FirewallPreviewInput) (*FirewallPreviewResult, error) {
	if t.Group == "" && !isGuestScope(t.Kind) {
		return nil, apperr.Validation("only guest and security group rules change what reaches a guest")
	}
	guest := in.Guest
	if isGuestScope(t.Kind) {
		guest = t.Ref
	}
	kind := t.Kind
	if t.Group != "" {
		kind = "group"
	}
	spec, err := validateFirewallRule(kind, in.Rule)
	if err != nil {
		return nil, err
	}
	// The same checks and verdict as the Evaluate tab, for the current state.
	before, err := s.FirewallEvaluate(ctx, t.ConnectionID, guest, in.Src, in.Proto, in.DPort)
	if err != nil {
		return nil, err
	}
	out := &FirewallPreviewResult{Before: before.Verdict, After: before.Verdict}
	query, readable, err := s.evaluationInputs(ctx, t.ConnectionID, guest, in.Src, in.Proto, in.DPort)
	if err != nil || !readable.ok {
		return out, err
	}
	cluster, target := readable.cluster, readable.guest
	rule := previewRule(spec)
	if t.Group == "" {
		if target.Rules, err = withRule(target.Rules, rule, in.EditPos, in.Rule.Pos); err != nil {
			return nil, err
		}
	} else {
		groups := append([]proxmoxclient.PVEFirewallGroup{}, cluster.Groups...)
		found := false
		for i := range groups {
			if groups[i].Group != t.Group {
				continue
			}
			found = true
			if groups[i].Rules, err = withRule(groups[i].Rules, rule, in.EditPos, in.Rule.Pos); err != nil {
				return nil, err
			}
		}
		if !found {
			return nil, apperr.NotFound("security group not found")
		}
		cluster.Groups = groups
	}
	out.After = pvefirewall.Evaluate(target, cluster, query)
	return out, nil
}
