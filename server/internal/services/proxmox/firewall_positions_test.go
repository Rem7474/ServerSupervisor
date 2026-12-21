package proxmox

import (
	"context"
	"testing"

	"github.com/serversupervisor/server/internal/proxmoxclient"
	"github.com/serversupervisor/server/internal/pvefirewall"
)

// PVE addresses a rule by its index in the list. The stored snapshot drops
// positions, so the served detail has to restore them: without this every rule
// reads as position 0 and an edit or a delete hits the first one.
func TestFirewallScopeNumbersRulesByPosition(t *testing.T) {
	rules := []proxmoxclient.PVEFirewallRule{
		{Pos: 0, Type: "in", Action: "ACCEPT", Enable: 1, Dport: "22"},
		{Pos: 1, Type: "in", Action: "ACCEPT", Enable: 1, Dport: "443"},
		{Pos: 2, Type: "in", Action: "DROP", Enable: 1},
	}
	cluster := pvefirewall.Snapshot{Options: fwOn(), Rules: rules,
		Groups: []proxmoxclient.PVEFirewallGroup{{Group: "web", Rules: rules}}}
	row := snapRow("cluster", "", cluster)
	svc, _ := fwSvc(row)

	d, err := svc.FirewallScope(context.Background(), "c1", "cluster", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, list := range [][]proxmoxclient.PVEFirewallRule{d.Snapshot.Rules, d.Snapshot.Groups[0].Rules} {
		for i, r := range list {
			if int(r.Pos) != i {
				t.Fatalf("rule %d served with pos %d", i, r.Pos)
			}
		}
	}
	if d.Revision != row.Hash {
		t.Fatalf("revision = %q, want the stored hash", d.Revision)
	}
}
