package database_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"

	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/testutil"
)

// Two people open the map, the first saves: the second must not undo it.
func TestSaveNetworkTopologyConfigDetectsAConcurrentChange(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()
	config := func(label string) *models.NetworkTopologyConfig {
		return &models.NetworkTopologyConfig{RootLabel: label, ServiceMap: "{}", HostOverrides: "[]", ManualServices: "[]"}
	}

	if err := db.SaveNetworkTopologyConfig(ctx, config("first")); err != nil {
		t.Fatalf("first save: %v", err)
	}
	// The browser sends back the date it was given, as text.
	read := func() (cfg models.NetworkTopologyConfig) {
		stored, err := db.GetNetworkTopologyConfig(ctx)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(stored)
		if err := json.Unmarshal(raw, &cfg); err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	alice, bob := read(), read()

	alice.RootLabel, alice.ProxyPublic = "alice", true
	if err := db.SaveNetworkTopologyConfig(ctx, &alice); err != nil {
		t.Fatalf("alice: %v", err)
	}
	bob.RootLabel = "bob"
	if err := db.SaveNetworkTopologyConfig(ctx, &bob); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("bob saved over alice: %v", err)
	}
	if got := read(); got.RootLabel != "alice" || !got.ProxyPublic {
		t.Fatalf("stored label = %q, public = %v", got.RootLabel, got.ProxyPublic)
	}
	// The date returned by a save is good for the next one.
	alice.RootLabel = "alice again"
	if err := db.SaveNetworkTopologyConfig(ctx, &alice); err != nil {
		t.Fatalf("second save in a row: %v", err)
	}
}
