package alerts

import (
	"context"
	"encoding/json"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/pvefirewall"
)

// pveFirewallSeverityRank orders finding severities: 0 none, 1 low, 2 medium, 3 high.
func pveFirewallSeverityRank(sev string) int {
	switch sev {
	case pvefirewall.SeverityHigh:
		return 3
	case pvefirewall.SeverityMedium:
		return 2
	case pvefirewall.SeverityLow:
		return 1
	}
	return 0
}

// resolvePVEFirewallMetric computes pve_firewall_findings_open (number of
// findings) or pve_firewall_max_severity (rank of the worst one) over the
// stored firewall snapshots of one connection or of every connection. It is
// unknown (false) while no snapshot has ever been stored, so a cluster whose
// firewall was never read cannot alert as if it were clean.
func resolvePVEFirewallMetric(ctx context.Context, db *database.DB, rule models.AlertRule) (float64, bool) {
	var connIDs []string
	scope := proxmoxScopeFromRule(rule)
	if scope != nil && scope.ScopeMode == "connection" && scope.ConnectionID != "" {
		connIDs = []string{scope.ConnectionID}
	} else {
		conns, err := db.ListProxmoxConnections(ctx)
		if err != nil {
			return 0, false
		}
		for _, c := range conns {
			connIDs = append(connIDs, c.ID)
		}
	}

	count, maxRank, seen := 0, 0, false
	for _, id := range connIDs {
		rows, err := db.ListPVEFirewallSnapshots(ctx, id)
		if err != nil {
			return 0, false
		}
		if len(rows) == 0 {
			continue
		}
		seen = true
		scopes := make([]pvefirewall.ScopeSnapshot, 0, len(rows))
		for _, r := range rows {
			sc := pvefirewall.ScopeSnapshot{Kind: r.ScopeKind, Ref: r.ScopeRef, Access: r.AccessStatus}
			if len(r.Data) > 0 && r.Hash != "" {
				if err := json.Unmarshal(r.Data, &sc.Snap); err != nil {
					return 0, false
				}
			} else if sc.Access == "ok" {
				sc.Access = "error"
			}
			scopes = append(scopes, sc)
		}
		for _, f := range pvefirewall.Findings(scopes) {
			count++
			if r := pveFirewallSeverityRank(f.Severity); r > maxRank {
				maxRank = r
			}
		}
	}
	if !seen {
		return 0, false
	}
	if rule.Metric == "pve_firewall_max_severity" {
		return float64(maxRank), true
	}
	return float64(count), true
}
