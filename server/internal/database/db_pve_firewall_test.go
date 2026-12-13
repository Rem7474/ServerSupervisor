package database_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/testutil"
)

func TestPVEFirewallSnapshotLifecycle(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()
	connID, err := db.CreateProxmoxConnection(ctx, baseConnRequest("fw"))
	if err != nil {
		t.Fatal(err)
	}
	id := connID

	if s, err := db.GetPVEFirewallSnapshot(ctx, id, "cluster", ""); err != nil || s != nil {
		t.Fatalf("unread scope must be (nil,nil), got %v %v", s, err)
	}

	snap := database.PVEFirewallSnapshot{ConnectionID: id, ScopeKind: "cluster", Data: json.RawMessage(`{"a":1}`), Hash: "h1"}
	if err := db.SavePVEFirewallSnapshot(ctx, snap, nil); err != nil {
		t.Fatal(err)
	}
	first, _ := db.GetPVEFirewallSnapshot(ctx, id, "cluster", "")
	if first == nil || first.Hash != "h1" || first.AccessStatus != "ok" {
		t.Fatalf("got %+v", first)
	}

	// Same hash: changed_at must not move, fetched_at must.
	time.Sleep(20 * time.Millisecond)
	if err := db.SavePVEFirewallSnapshot(ctx, snap, nil); err != nil {
		t.Fatal(err)
	}
	same, _ := db.GetPVEFirewallSnapshot(ctx, id, "cluster", "")
	if !same.ChangedAt.Equal(first.ChangedAt) || !same.FetchedAt.After(first.FetchedAt) {
		t.Fatalf("changed_at=%v/%v fetched_at=%v/%v", first.ChangedAt, same.ChangedAt, first.FetchedAt, same.FetchedAt)
	}

	// New hash with a change entry: both land together and changed_at advances.
	time.Sleep(20 * time.Millisecond)
	snap.Hash, snap.Data = "h2", json.RawMessage(`{"a":2}`)
	ch := &database.PVEFirewallChange{ConnectionID: id, ScopeKind: "cluster", OldHash: "h1", NewHash: "h2", Diff: json.RawMessage(`[{"kind":"option_changed","ref":"enable"}]`)}
	if err := db.SavePVEFirewallSnapshot(ctx, snap, ch); err != nil {
		t.Fatal(err)
	}
	moved, _ := db.GetPVEFirewallSnapshot(ctx, id, "cluster", "")
	if moved.Hash != "h2" || !moved.ChangedAt.After(first.ChangedAt) {
		t.Fatalf("got %+v", moved)
	}
	changes, err := db.ListPVEFirewallChanges(ctx, id, 10)
	if err != nil || len(changes) != 1 || changes[0].OldHash != "h1" || changes[0].NewHash != "h2" {
		t.Fatalf("changes %+v err %v", changes, err)
	}

	// An unreadable scope keeps the last good data and hash.
	if err := db.SetPVEFirewallAccess(ctx, id, "cluster", "", "forbidden", "HTTP 403"); err != nil {
		t.Fatal(err)
	}
	denied, _ := db.GetPVEFirewallSnapshot(ctx, id, "cluster", "")
	if denied.AccessStatus != "forbidden" || denied.AccessError != "HTTP 403" || denied.Hash != "h2" || string(denied.Data) != `{"a": 2}` {
		t.Fatalf("got %+v data=%s", denied, denied.Data)
	}
	// Recovery resets the status.
	if err := db.SavePVEFirewallSnapshot(ctx, snap, nil); err != nil {
		t.Fatal(err)
	}
	ok, _ := db.GetPVEFirewallSnapshot(ctx, id, "cluster", "")
	if ok.AccessStatus != "ok" || ok.AccessError != "" {
		t.Fatalf("got %+v", ok)
	}

	// A never-read scope that is forbidden has no data but is still listed.
	if err := db.SetPVEFirewallAccess(ctx, id, "lxc", "pve/101", "error", "boom"); err != nil {
		t.Fatal(err)
	}
	list, _ := db.ListPVEFirewallSnapshots(ctx, id)
	if len(list) != 2 {
		t.Fatalf("want 2 scopes, got %d", len(list))
	}
}

func TestPVEFirewallStaleAndPrune(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()
	connID, _ := db.CreateProxmoxConnection(ctx, baseConnRequest("fw2"))
	id := connID
	snap := database.PVEFirewallSnapshot{ConnectionID: id, ScopeKind: "node", ScopeRef: "pve", Data: json.RawMessage(`{}`), Hash: "x"}
	if err := db.SavePVEFirewallSnapshot(ctx, snap, &database.PVEFirewallChange{ConnectionID: id, ScopeKind: "node", ScopeRef: "pve", OldHash: "w", NewHash: "x", Diff: json.RawMessage(`[]`)}); err != nil {
		t.Fatal(err)
	}

	// Nothing is stale relative to the past.
	_ = db.DeleteStalePVEFirewallSnapshots(ctx, id, time.Now().Add(-time.Hour))
	if s, _ := db.GetPVEFirewallSnapshot(ctx, id, "node", "pve"); s == nil {
		t.Fatal("fresh snapshot deleted")
	}
	_ = db.PrunePVEFirewallChanges(ctx, time.Now().Add(-time.Hour))
	if c, _ := db.ListPVEFirewallChanges(ctx, id, 0); len(c) != 1 {
		t.Fatal("recent change pruned")
	}

	// Everything is older than a future cutoff.
	future := time.Now().Add(time.Hour)
	_ = db.DeleteStalePVEFirewallSnapshots(ctx, id, future)
	if s, _ := db.GetPVEFirewallSnapshot(ctx, id, "node", "pve"); s != nil {
		t.Fatal("stale snapshot kept")
	}
	_ = db.PrunePVEFirewallChanges(ctx, future)
	if c, _ := db.ListPVEFirewallChanges(ctx, id, 0); len(c) != 0 {
		t.Fatal("old change kept")
	}
}

func TestPVEFirewallCascadeOnConnectionDelete(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()
	connID, _ := db.CreateProxmoxConnection(ctx, baseConnRequest("fw3"))
	snap := database.PVEFirewallSnapshot{ConnectionID: connID, ScopeKind: "cluster", Data: json.RawMessage(`{}`), Hash: "x"}
	_ = db.SavePVEFirewallSnapshot(ctx, snap, &database.PVEFirewallChange{ConnectionID: connID, ScopeKind: "cluster", OldHash: "w", NewHash: "x", Diff: json.RawMessage(`[]`)})
	if err := db.DeleteProxmoxConnection(ctx, connID); err != nil {
		t.Fatal(err)
	}
	if l, _ := db.ListPVEFirewallSnapshots(ctx, connID); len(l) != 0 {
		t.Fatal("snapshots survived connection delete")
	}
	if c, _ := db.ListPVEFirewallChanges(ctx, connID, 0); len(c) != 0 {
		t.Fatal("changes survived connection delete")
	}
}
