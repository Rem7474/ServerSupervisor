package alerts_test

import (
	"context"
	"testing"

	"github.com/serversupervisor/server/internal/alerts"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/testutil"
)

func TestGetMetricValue_PVEFirewall(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()
	connID, err := db.CreateProxmoxConnection(ctx, models.ProxmoxConnectionRequest{
		Name: "pve", APIURL: "https://pve.example:8006", TokenID: "u@pve!t", TokenSecret: "s", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	host := models.Host{ID: "proxmox:global", Name: "Cluster Proxmox", Status: "online"}
	count := models.AlertRule{SourceType: models.AlertSourceProxmox, Metric: "pve_firewall_findings_open", Operator: ">", Enabled: true,
		ProxmoxScope: &models.ProxmoxMetricScope{ScopeMode: "global"}}
	sev := count
	sev.Metric = "pve_firewall_max_severity"

	if _, ok := alerts.GetMetricValue(ctx, db, host, count); ok {
		t.Fatal("a cluster whose firewall was never read must be unknown, not clean")
	}

	save := func(kind, ref, data string) {
		t.Helper()
		if err := db.SavePVEFirewallSnapshot(ctx, database.PVEFirewallSnapshot{
			ConnectionID: connID, ScopeKind: kind, ScopeRef: ref, Data: []byte(data), Hash: "h" + kind + ref, AccessStatus: "ok",
		}, nil); err != nil {
			t.Fatal(err)
		}
	}
	save("cluster", "", `{"options":{"enable":0},"rules":[],"ipsets":[],"aliases":[],"groups":[]}`)

	if v, ok := alerts.GetMetricValue(ctx, db, host, count); !ok || v != 1 {
		t.Fatalf("findings = %v ok=%v, want 1 true", v, ok)
	}
	if v, ok := alerts.GetMetricValue(ctx, db, host, sev); !ok || v != 3 {
		t.Fatalf("max severity = %v ok=%v, want 3 (high)", v, ok)
	}

	scoped := count
	scoped.ProxmoxScope = &models.ProxmoxMetricScope{ScopeMode: "connection", ConnectionID: "00000000-0000-0000-0000-000000000000"}
	if _, ok := alerts.GetMetricValue(ctx, db, host, scoped); ok {
		t.Fatal("a connection without snapshots must be unknown")
	}
	scoped.ProxmoxScope.ConnectionID = connID
	if v, ok := alerts.GetMetricValue(ctx, db, host, scoped); !ok || v != 1 {
		t.Fatalf("connection scope = %v ok=%v, want 1 true", v, ok)
	}
}
