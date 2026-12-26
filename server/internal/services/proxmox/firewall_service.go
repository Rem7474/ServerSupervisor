package proxmox

import (
	"context"
	"encoding/json"
	"net/netip"
	"strings"
	"time"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/proxmoxclient"
	"github.com/serversupervisor/server/internal/pvefirewall"
)

// FirewallScopeStatus is the state of one stored firewall scope.
type FirewallScopeStatus struct {
	Kind         string    `json:"kind"`
	Ref          string    `json:"ref"`
	AccessStatus string    `json:"access_status"`
	AccessError  string    `json:"access_error,omitempty"`
	Enabled      *bool     `json:"enabled,omitempty"` // nil: not read, so unknown
	FetchedAt    time.Time `json:"fetched_at"`
	ChangedAt    time.Time `json:"changed_at"`
}

// FirewallConnection groups the firewall view of one Proxmox connection.
type FirewallConnection struct {
	ConnectionID string                `json:"connection_id"`
	Name         string                `json:"name"`
	Scopes       []FirewallScopeStatus `json:"scopes"`
	Findings     []pvefirewall.Finding `json:"findings"`
}

// FirewallChange is a recorded change with its decoded diff.
type FirewallChange struct {
	ID        int64                `json:"id"`
	Kind      string               `json:"scope_kind"`
	Ref       string               `json:"scope_ref"`
	Changes   []pvefirewall.Change `json:"changes"`
	ChangedAt time.Time            `json:"changed_at"`
}

// FirewallEvaluation answers "does this source reach this guest port".
type FirewallEvaluation struct {
	Guest   string              `json:"guest"`
	Query   map[string]any      `json:"query"`
	Verdict pvefirewall.Verdict `json:"verdict"`
}

func (s *Service) loadFirewallScopes(ctx context.Context, connID string) ([]pvefirewall.ScopeSnapshot, []database.PVEFirewallSnapshot, error) {
	rows, err := s.repo.ListPVEFirewallSnapshots(ctx, connID)
	if err != nil {
		return nil, nil, apperr.Internal(err)
	}
	out := make([]pvefirewall.ScopeSnapshot, 0, len(rows))
	for _, r := range rows {
		sc := pvefirewall.ScopeSnapshot{Kind: r.ScopeKind, Ref: r.ScopeRef, Access: r.AccessStatus}
		// A scope that only ever failed has no data: it stays unreadable.
		if len(r.Data) > 0 && r.Hash != "" {
			if err := json.Unmarshal(r.Data, &sc.Snap); err != nil {
				return nil, nil, apperr.Internal(err)
			}
		} else if sc.Access == "ok" {
			sc.Access = "error"
		}
		out = append(out, sc)
	}
	return out, rows, nil
}

// FirewallOverview returns the stored scopes and the findings derived from
// them, for one connection or (empty connID) for every connection.
func (s *Service) FirewallOverview(ctx context.Context, connID string) ([]FirewallConnection, error) {
	type ref struct{ id, name string }
	var conns []ref
	if connID != "" {
		c, err := s.repo.GetProxmoxConnectionByID(ctx, connID)
		if err != nil || c == nil {
			return nil, apperr.NotFound("connection not found")
		}
		conns = []ref{{c.ID, c.Name}}
	} else {
		all, err := s.repo.ListProxmoxConnections(ctx)
		if err != nil {
			return nil, apperr.Internal(err)
		}
		for _, c := range all {
			conns = append(conns, ref{c.ID, c.Name})
		}
	}
	out := make([]FirewallConnection, 0, len(conns))
	for _, c := range conns {
		scopes, rows, err := s.loadFirewallScopes(ctx, c.id)
		if err != nil {
			return nil, err
		}
		fc := FirewallConnection{ConnectionID: c.id, Name: c.name, Scopes: []FirewallScopeStatus{}, Findings: pvefirewall.Findings(scopes)}
		if fc.Findings == nil {
			fc.Findings = []pvefirewall.Finding{}
		}
		for i, sc := range scopes {
			st := FirewallScopeStatus{Kind: sc.Kind, Ref: sc.Ref, AccessStatus: sc.Access,
				AccessError: rows[i].AccessError, FetchedAt: rows[i].FetchedAt, ChangedAt: rows[i].ChangedAt}
			if sc.Access == "ok" {
				on := sc.Snap.Options != nil && sc.Snap.Options.Enable != nil && *sc.Snap.Options.Enable == 1
				st.Enabled = &on
			}
			fc.Scopes = append(fc.Scopes, st)
		}
		out = append(out, fc)
	}
	return out, nil
}

// FirewallScopeDetail is one stored scope with its configuration. Snapshot is
// nil when the scope could not be read.
type FirewallScopeDetail struct {
	FirewallScopeStatus
	// Revision identifies the configuration served. A write sends it back so
	// that it is refused when the firewall changed since.
	Revision string                `json:"revision,omitempty"`
	Snapshot *pvefirewall.Snapshot `json:"snapshot,omitempty"`
}

// FirewallScope returns the stored configuration (options, rules, IP sets,
// aliases, groups, NICs) of one scope of a connection.
func (s *Service) FirewallScope(ctx context.Context, connID, kind, ref string) (*FirewallScopeDetail, error) {
	if c, err := s.repo.GetProxmoxConnectionByID(ctx, connID); err != nil || c == nil {
		return nil, apperr.NotFound("connection not found")
	}
	scopes, rows, err := s.loadFirewallScopes(ctx, connID)
	if err != nil {
		return nil, err
	}
	for i, sc := range scopes {
		if sc.Kind != kind || sc.Ref != ref {
			continue
		}
		d := &FirewallScopeDetail{FirewallScopeStatus: FirewallScopeStatus{Kind: sc.Kind, Ref: sc.Ref, AccessStatus: sc.Access,
			AccessError: rows[i].AccessError, FetchedAt: rows[i].FetchedAt, ChangedAt: rows[i].ChangedAt}}
		if sc.Access == "ok" {
			on := sc.Snap.Options != nil && sc.Snap.Options.Enable != nil && *sc.Snap.Options.Enable == 1
			d.Enabled = &on
			snap := sc.Snap
			numberRules(snap.Rules)
			for _, g := range snap.Groups {
				numberRules(g.Rules)
			}
			d.Snapshot = &snap
			d.Revision = rows[i].Hash
		}
		return d, nil
	}
	return nil, apperr.NotFound("firewall scope not found")
}

// numberRules restores the positions that the stored form leaves at zero: the
// list is in evaluation order and PVE addresses a rule by its index in it.
func numberRules(rules []proxmoxclient.PVEFirewallRule) {
	for i := range rules {
		rules[i].Pos = proxmoxclient.FlexInt(i)
	}
}

// FirewallChanges returns the recent change history of a connection.
func (s *Service) FirewallChanges(ctx context.Context, connID string, limit int) ([]FirewallChange, error) {
	if c, err := s.repo.GetProxmoxConnectionByID(ctx, connID); err != nil || c == nil {
		return nil, apperr.NotFound("connection not found")
	}
	rows, err := s.repo.ListPVEFirewallChanges(ctx, connID, limit)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	out := make([]FirewallChange, 0, len(rows))
	for _, r := range rows {
		fc := FirewallChange{ID: r.ID, Kind: r.ScopeKind, Ref: r.ScopeRef, ChangedAt: r.ChangedAt, Changes: []pvefirewall.Change{}}
		_ = json.Unmarshal(r.Diff, &fc.Changes) // a malformed diff shows as empty rather than failing the list
		out = append(out, fc)
	}
	return out, nil
}

// evaluationQuery validates a connection to test.
func evaluationQuery(src, proto string, port int) (pvefirewall.Query, error) {
	var q pvefirewall.Query
	addr, err := netip.ParseAddr(src)
	if err != nil {
		return q, apperr.Validation("src must be an IP address")
	}
	proto = strings.ToLower(proto)
	switch proto {
	case "tcp", "udp":
		if port < 1 || port > 65535 {
			return q, apperr.Validation("dport must be between 1 and 65535")
		}
	case "icmp":
		port = 0
	default:
		return q, apperr.Validation("proto must be tcp, udp or icmp")
	}
	return pvefirewall.Query{Src: addr, Proto: proto, DPort: port}, nil
}

// evaluationScopes are the two configurations a verdict needs; ok is false when
// one of them is not readable.
type evaluationScopes struct {
	cluster, guest pvefirewall.Snapshot
	ok             bool
}

func (s *Service) evaluationInputs(ctx context.Context, connID, guest, src, proto string, port int) (pvefirewall.Query, evaluationScopes, error) {
	var out evaluationScopes
	q, err := evaluationQuery(src, proto, port)
	if err != nil {
		return q, out, err
	}
	if c, err := s.repo.GetProxmoxConnectionByID(ctx, connID); err != nil || c == nil {
		return q, out, apperr.NotFound("connection not found")
	}
	scopes, _, err := s.loadFirewallScopes(ctx, connID)
	if err != nil {
		return q, out, err
	}
	var cluster, target *pvefirewall.ScopeSnapshot
	for i := range scopes {
		switch {
		case scopes[i].Kind == "cluster":
			cluster = &scopes[i]
		case isGuestKind(scopes[i].Kind) && scopes[i].Ref == guest:
			target = &scopes[i]
		}
	}
	if target == nil {
		return q, out, apperr.NotFound("guest firewall not found")
	}
	// Without a readable datacenter or guest snapshot no verdict is honest.
	if cluster != nil && cluster.Access == "ok" && target.Access == "ok" {
		out = evaluationScopes{cluster: cluster.Snap, guest: target.Snap, ok: true}
	}
	return q, out, nil
}

// FirewallEvaluate evaluates inbound reachability of a guest ("node/vmid")
// from a source address, using the stored snapshots.
func (s *Service) FirewallEvaluate(ctx context.Context, connID, guest, src, proto string, port int) (*FirewallEvaluation, error) {
	q, scopes, err := s.evaluationInputs(ctx, connID, guest, src, proto, port)
	if err != nil {
		return nil, err
	}
	ev := &FirewallEvaluation{Guest: guest, Query: map[string]any{"src": q.Src.String(), "proto": q.Proto, "dport": q.DPort}}
	if !scopes.ok {
		ev.Verdict = pvefirewall.Verdict{Result: pvefirewall.ResultUnknown, Reason: "firewall configuration not readable"}
		return ev, nil
	}
	ev.Verdict = pvefirewall.Evaluate(scopes.guest, scopes.cluster, q)
	return ev, nil
}

func isGuestKind(k string) bool { return k == "lxc" || k == "qemu" }
