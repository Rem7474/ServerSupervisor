package database_test

import (
	"context"
	"testing"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/testutil"
)

func TestNetworkPolicyDefaultZonesAndRules(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()

	zones, err := db.ListNetworkZones(ctx)
	if err != nil || len(zones) != 6 {
		t.Fatalf("default zones: %d err=%v", len(zones), err)
	}
	if zones[0].Key != "admin" || zones[len(zones)-1].Key != "external" {
		t.Fatalf("zones must be ordered by sort: %+v", zones)
	}
	apps, _ := db.GetNetworkZoneByKey(ctx, "apps")
	if apps == nil || !apps.NPMAllowed {
		t.Fatalf("apps must allow NPM flows by default: %+v", apps)
	}
	if z, _ := db.GetNetworkZoneByKey(ctx, "nope"); z != nil {
		t.Fatal("unknown zone must be (nil, nil)")
	}

	// Members: adding the same one twice yields the same id.
	m1, err := db.AddNetworkZoneMember(ctx, apps.ID, "ip", "192.168.1.5")
	if err != nil {
		t.Fatal(err)
	}
	m2, _ := db.AddNetworkZoneMember(ctx, apps.ID, "ip", "192.168.1.5")
	if m1 != m2 {
		t.Fatalf("member duplicated: %s %s", m1, m2)
	}
	zones, _ = db.ListNetworkZones(ctx)
	for _, z := range zones {
		if z.Key == "apps" && len(z.Members) != 1 {
			t.Fatalf("members: %+v", z.Members)
		}
	}
	if _, err := db.AddNetworkZoneMember(ctx, apps.ID, "bogus", "x"); err == nil {
		t.Fatal("kind check constraint not enforced")
	}

	// A flow needs a reason, enforced by the schema as well as the service.
	bad := database.NetworkFlowRule{SrcKind: "zone", SrcRef: "dmz", DstKind: "zone", DstRef: "apps", Proto: "tcp", Ports: "80", Reason: "  ", Enabled: true, Status: "active", Origin: "manual"}
	if _, err := db.CreateNetworkFlowRule(ctx, bad); err == nil {
		t.Fatal("empty reason accepted by the schema")
	}
	good := bad
	good.Reason = "reverse proxy"
	id, err := db.CreateNetworkFlowRule(ctx, good)
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := db.CountFlowRulesForZoneKey(ctx, "dmz"); n != 1 {
		t.Fatalf("count dmz = %d", n)
	}
	got, _ := db.GetNetworkFlowRule(ctx, id)
	got.Ports, got.Enabled = "8080", false
	if ok, err := db.UpdateNetworkFlowRule(ctx, *got); err != nil || !ok {
		t.Fatalf("update: %v %v", ok, err)
	}
	after, _ := db.GetNetworkFlowRule(ctx, id)
	if after.Ports != "8080" || after.Enabled || !after.UpdatedAt.After(after.CreatedAt) {
		t.Fatalf("after=%+v", after)
	}
	flows, _ := db.ListNetworkFlowRules(ctx)
	if len(flows) != 1 {
		t.Fatalf("flows=%d", len(flows))
	}

	// Deleting a zone cascades its members.
	if ok, err := db.DeleteNetworkZone(ctx, apps.ID); err != nil || !ok {
		t.Fatalf("delete zone: %v %v", ok, err)
	}
	if ok, _ := db.DeleteNetworkFlowRule(ctx, id); !ok {
		t.Fatal("delete flow")
	}
	if ok, _ := db.DeleteNetworkFlowRule(ctx, id); ok {
		t.Fatal("second delete must report not found")
	}
}

func TestNetworkPolicyAcks(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()

	a := database.NetworkPolicyAck{Code: "host_without_zone", Subject: "h1", Reason: "invité", AckedBy: "admin"}
	if err := db.SetNetworkPolicyAck(ctx, a); err != nil {
		t.Fatal(err)
	}
	// A second ack on the same finding replaces the first.
	a.Reason, a.AckedBy = "toléré", "bob"
	if err := db.SetNetworkPolicyAck(ctx, a); err != nil {
		t.Fatal(err)
	}
	acks, err := db.ListNetworkPolicyAcks(ctx)
	if err != nil || len(acks) != 1 || acks[0].Reason != "toléré" || acks[0].AckedBy != "bob" {
		t.Fatalf("acks = %+v err=%v", acks, err)
	}
	// The reason is enforced by the schema, not only by the service.
	if err := db.SetNetworkPolicyAck(ctx, database.NetworkPolicyAck{Code: "c", Subject: "s", Reason: "  ", AckedBy: "x"}); err == nil {
		t.Fatal("blank reason must be refused")
	}
	if ok, err := db.DeleteNetworkPolicyAck(ctx, "host_without_zone", "h1"); err != nil || !ok {
		t.Fatalf("delete = %v %v", ok, err)
	}
	if ok, _ := db.DeleteNetworkPolicyAck(ctx, "host_without_zone", "h1"); ok {
		t.Fatal("second delete must report nothing removed")
	}
}
