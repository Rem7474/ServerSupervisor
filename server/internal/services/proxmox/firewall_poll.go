package proxmox

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/proxmoxclient"
	"github.com/serversupervisor/server/internal/pvefirewall"
)

const (
	// firewallPollInterval is how often the firewall is re-read per
	// connection. Rules change rarely and a full read costs several calls per
	// guest, so it runs on its own cadence rather than every poll cycle.
	firewallPollInterval = 5 * time.Minute
	// firewallStaleAfter drops scopes (deleted guests, removed nodes) that no
	// full read has refreshed for this long.
	firewallStaleAfter = time.Hour
	// firewallChangeRetention bounds the change history.
	firewallChangeRetention = 90 * 24 * time.Hour
)

// firewallReader is the read-only slice of the Proxmox client the firewall
// collection needs.
type firewallReader interface {
	GetFirewallOptions(proxmoxclient.FirewallScope) (*proxmoxclient.PVEFirewallOptions, error)
	GetFirewallRules(proxmoxclient.FirewallScope) ([]proxmoxclient.PVEFirewallRule, error)
	GetFirewallIPSets(proxmoxclient.FirewallScope) ([]proxmoxclient.PVEFirewallIPSet, error)
	GetFirewallAliases(proxmoxclient.FirewallScope) ([]proxmoxclient.PVEFirewallAlias, error)
	GetFirewallGroups() ([]proxmoxclient.PVEFirewallGroup, error)
	GetLXCConfig(node string, vmid int) (map[string]any, error)
	GetVMConfig(node string, vmid int) (map[string]any, error)
}

// fwGuest identifies a guest whose firewall is to be read.
type fwGuest struct {
	node string
	kind proxmoxclient.FirewallScopeKind
	vmid int
}

// scopeRef is the key under which a scope is stored: empty for the datacenter,
// the node name, or "<node>/<vmid>".
func scopeRef(s proxmoxclient.FirewallScope) string {
	switch s.Kind {
	case proxmoxclient.FirewallCluster:
		return ""
	case proxmoxclient.FirewallNode:
		return s.Node
	default:
		return s.Node + "/" + strconv.Itoa(s.VMID)
	}
}

// collectFirewall reads everything one scope holds. IP sets and aliases are
// skipped where PVE has none (node), groups are read once at datacenter level.
func collectFirewall(r firewallReader, scope proxmoxclient.FirewallScope) (pvefirewall.Snapshot, error) {
	var snap pvefirewall.Snapshot
	var err error
	if snap.Options, err = r.GetFirewallOptions(scope); err != nil {
		return snap, fmt.Errorf("options: %w", err)
	}
	if snap.Rules, err = r.GetFirewallRules(scope); err != nil {
		return snap, fmt.Errorf("rules: %w", err)
	}
	if scope.Kind != proxmoxclient.FirewallNode {
		if snap.IPSets, err = r.GetFirewallIPSets(scope); err != nil {
			return snap, fmt.Errorf("ipsets: %w", err)
		}
		if snap.Aliases, err = r.GetFirewallAliases(scope); err != nil {
			return snap, fmt.Errorf("aliases: %w", err)
		}
	}
	if scope.Kind == proxmoxclient.FirewallLXC || scope.Kind == proxmoxclient.FirewallQEMU {
		var cfg map[string]any
		if scope.Kind == proxmoxclient.FirewallLXC {
			cfg, err = r.GetLXCConfig(scope.Node, scope.VMID)
		} else {
			cfg, err = r.GetVMConfig(scope.Node, scope.VMID)
		}
		if err != nil {
			return snap, fmt.Errorf("config: %w", err)
		}
		snap.NICs = nicFirewallFlags(cfg)
	}
	if scope.Kind == proxmoxclient.FirewallCluster {
		if snap.Groups, err = r.GetFirewallGroups(); err != nil {
			return snap, fmt.Errorf("groups: %w", err)
		}
	}
	return snap, nil
}

var nicKeyRe = regexp.MustCompile(`^net\d+$`)

// nicFirewallFlags reads, for each netN line of a guest config, whether the
// device carries firewall=1. A guest firewall only filters such devices.
func nicFirewallFlags(cfg map[string]any) map[string]bool {
	out := map[string]bool{}
	for k, v := range cfg {
		if !nicKeyRe.MatchString(k) {
			continue
		}
		line, _ := v.(string)
		on := false
		for _, part := range strings.Split(line, ",") {
			if strings.TrimSpace(part) == "firewall=1" {
				on = true
			}
		}
		out[k] = on
	}
	return out
}

// firewallDue reports whether the connection's firewall is due for a read and,
// if so, stamps the attempt so concurrent or repeated polls do not pile up.
func (s *Poller) firewallDue(connID string, now time.Time) bool {
	s.fwMu.Lock()
	defer s.fwMu.Unlock()
	if s.fwLast == nil {
		s.fwLast = map[string]time.Time{}
	}
	if last, ok := s.fwLast[connID]; ok && now.Sub(last) < firewallPollInterval {
		return false
	}
	s.fwLast[connID] = now
	return true
}

// pollFirewall refreshes the stored firewall snapshots of one connection:
// the datacenter, each online node, and each guest. A scope the token cannot
// read is recorded as 'forbidden' (or 'error') rather than as an empty,
// "disabled" firewall.
func (s *Poller) pollFirewall(ctx context.Context, r firewallReader, conn database.ProxmoxConnectionFull, nodes []string, guests []fwGuest) {
	started := time.Now()
	scopes := []proxmoxclient.FirewallScope{{Kind: proxmoxclient.FirewallCluster}}
	for _, n := range nodes {
		scopes = append(scopes, proxmoxclient.FirewallScope{Kind: proxmoxclient.FirewallNode, Node: n})
	}
	for _, g := range guests {
		scopes = append(scopes, proxmoxclient.FirewallScope{Kind: g.kind, Node: g.node, VMID: g.vmid})
	}
	for _, scope := range scopes {
		if ctx.Err() != nil {
			return
		}
		s.pollFirewallScope(ctx, r, conn, scope)
	}
	if err := s.db.DeleteStalePVEFirewallSnapshots(ctx, conn.ID, started.Add(-firewallStaleAfter)); err != nil {
		slog.ErrorContext(ctx, fmt.Sprintf("proxmox firewall [%s]: drop stale scopes: %v", conn.Name, err))
	}
	if err := s.db.PrunePVEFirewallChanges(ctx, started.Add(-firewallChangeRetention)); err != nil {
		slog.ErrorContext(ctx, fmt.Sprintf("proxmox firewall [%s]: prune history: %v", conn.Name, err))
	}
}

func (s *Poller) pollFirewallScope(ctx context.Context, r firewallReader, conn database.ProxmoxConnectionFull, scope proxmoxclient.FirewallScope) {
	kind, ref := string(scope.Kind), scopeRef(scope)
	snap, err := collectFirewall(r, scope)
	if err != nil {
		status := database.PVEFirewallAccessError
		if proxmoxclient.IsPermissionDenied(err) {
			status = database.PVEFirewallAccessForbidden
		}
		if dbErr := s.db.SetPVEFirewallAccess(ctx, conn.ID, kind, ref, status, err.Error()); dbErr != nil {
			slog.ErrorContext(ctx, fmt.Sprintf("proxmox firewall [%s %s/%s]: record access: %v", conn.Name, kind, ref, dbErr))
		}
		return
	}

	norm := snap.Normalize()
	data, err := json.Marshal(norm)
	if err != nil {
		return
	}
	hash := snap.Hash()
	row := database.PVEFirewallSnapshot{ConnectionID: conn.ID, ScopeKind: kind, ScopeRef: ref, Data: data, Hash: hash}

	var change *database.PVEFirewallChange
	prev, err := s.db.GetPVEFirewallSnapshot(ctx, conn.ID, kind, ref)
	if err != nil {
		slog.ErrorContext(ctx, fmt.Sprintf("proxmox firewall [%s %s/%s]: load previous: %v", conn.Name, kind, ref, err))
		return
	}
	// A first read, or a row that only ever recorded an access failure
	// (empty hash), has nothing to diff against.
	if prev != nil && prev.Hash != "" && prev.Hash != hash {
		var old pvefirewall.Snapshot
		if json.Unmarshal(prev.Data, &old) == nil {
			diff, _ := json.Marshal(pvefirewall.Diff(old, snap))
			change = &database.PVEFirewallChange{
				ConnectionID: conn.ID, ScopeKind: kind, ScopeRef: ref,
				OldHash: prev.Hash, NewHash: hash, Diff: diff,
			}
		}
	}
	if err := s.db.SavePVEFirewallSnapshot(ctx, row, change); err != nil {
		slog.ErrorContext(ctx, fmt.Sprintf("proxmox firewall [%s %s/%s]: save: %v", conn.Name, kind, ref, err))
	}
}
