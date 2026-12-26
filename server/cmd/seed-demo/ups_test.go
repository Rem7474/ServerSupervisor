package main

import (
	"context"
	"testing"

	"github.com/serversupervisor/server/internal/hostscope"
	"github.com/serversupervisor/server/internal/services/ups"
	"github.com/serversupervisor/server/internal/testutil"
)

// Seeding twice must not duplicate the UPS, and each one must show the state it
// was written for.
func TestSeedUPS(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()
	if err := seedHosts(ctx, db); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := seedUPS(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	list, err := ups.NewService(db, nil).List(ctx, hostscope.All())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, u := range list {
		got[u.Name] = u.State
	}
	if len(list) != 3 || got["baie"] != "online" || got["bureau"] != "on_battery" || got["box"] != "online" {
		t.Errorf("got %v", got)
	}
}
