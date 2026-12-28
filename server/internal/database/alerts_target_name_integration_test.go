package database_test

import (
	"context"
	"testing"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/testutil"
)

// The names of the targets that are not hosts are read by SQL, from ids held as
// text: a deleted object or a malformed id must give no name, not a cast error.
func TestSearchAlertIncidents_TargetName(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	conn, err := db.CreateProxmoxConnection(ctx, baseConnRequest("lab"))
	must(err)
	must(db.UpsertProxmoxNode(ctx, conn, "pve1", "online", 4, 0.1, 8, 4, 60, "8", "home", "192.0.2.10"))
	must(db.UpsertProxmoxGuest(ctx, conn, "pve1", "vm", 101, "shop", "running", 2, 0.1, 4, 2, 10, 0, 60, ""))
	must(db.UpsertProxmoxStorage(ctx, conn, "pve1", "local", "dir", 100, 50, 50, true, true, false))
	must(db.UpsertProxmoxDisk(ctx, conn, "pve1", "/dev/sda", "disk", "s1", 100, "ssd", "PASSED", 90))
	nodes, err := db.ListProxmoxNodes(ctx)
	must(err)
	guests, err := db.ListProxmoxGuests(ctx, conn, "", "")
	must(err)
	storages, err := db.ListProxmoxStoragesByNode(ctx, conn, "pve1")
	must(err)
	disks, err := db.ListProxmoxDisksByNode(ctx, conn, "pve1")
	must(err)
	upsConn, err := db.CreateUPSConnection(ctx, models.UPSConnectionRequest{Name: "room", Host: "192.0.2.1", Port: 3493, Enabled: true, PollIntervalSec: 10})
	must(err)
	ups, err := db.CreateUPS(ctx, upsConn, "rack", "")
	must(err)

	must(db.RegisterHost(ctx, &models.Host{ID: "web", Name: "web", Hostname: "web", Status: "online"}))
	rule := &models.AlertRule{SourceType: models.AlertSourceAgent, TargetType: models.AlertTargetAll, Metric: "cpu_percent", Operator: ">", Enabled: true}
	must(db.CreateAlertRule(ctx, rule))
	const absent = "00000000-0000-0000-0000-000000000000"
	want := map[string]string{
		"proxmox:node:" + nodes[0].ID:       "pve1",
		"proxmox:guest:" + guests[0].ID:     "shop (101)",
		"proxmox:storage:" + storages[0].ID: "local on pve1",
		"proxmox:disk:" + disks[0].ID:       "/dev/sda on pve1",
		"proxmox:connection:" + conn:        "lab",
		"ups:" + ups:                        "rack",
		"proxmox:guest:" + absent:           "",
		"proxmox:node:not-a-uuid":           "",
		"ups:u1":                            "",
		"web":                               "",
	}
	for target := range want {
		_, err := db.CreateAlertIncident(ctx, rule.ID, target, 1, "crit")
		must(err)
	}

	list, err := db.SearchAlertIncidents(ctx, database.AlertIncidentFilter{Limit: 50})
	must(err)
	got := map[string]string{}
	for _, i := range list {
		got[i.HostID] = i.TargetName
	}
	if len(got) != len(want) {
		t.Fatalf("got %d incidents, want %d: %v", len(got), len(want), got)
	}
	for target, name := range want {
		if got[target] != name {
			t.Errorf("%s: target_name %q, want %q", target, got[target], name)
		}
	}

	limited, err := db.SearchAlertIncidents(ctx, database.AlertIncidentFilter{HostIDs: []string{"web"}, Limit: 50})
	must(err)
	if len(limited) != 1 || limited[0].HostID != "web" {
		t.Errorf("an account limited to web sees: %+v", limited)
	}
}
