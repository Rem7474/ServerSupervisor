package hostscope

import (
	"context"
	"errors"
	"testing"

	"github.com/serversupervisor/server/internal/models"
)

type entries struct {
	perms []models.HostPermission
	err   error
}

func (e entries) ListUserHostPermissions(context.Context, string) ([]models.HostPermission, error) {
	return e.perms, e.err
}

func TestResolve(t *testing.T) {
	ctx := context.Background()
	limited := entries{perms: []models.HostPermission{{HostID: "a", Level: "viewer"}}}

	if s, err := Resolve(ctx, limited, models.RoleAdmin, "u"); err != nil || s.Limited() {
		t.Errorf("an administrator is never limited: %+v, %v", s, err)
	}
	if s, err := Resolve(ctx, entries{}, models.RoleViewer, "u"); err != nil || !s.Allows("b") {
		t.Errorf("no entry means no limit: %+v, %v", s, err)
	}
	s, err := Resolve(ctx, limited, models.RoleOperator, "u")
	if err != nil || !s.Allows("a") || s.Allows("b") || s.Allows("") || !s.AllowsOptional("") {
		t.Errorf("limited scope: %+v, %v", s, err)
	}
	// Entries that cannot be read must not open every host.
	s, err = Resolve(ctx, entries{err: errors.New("down")}, models.RoleOperator, "u")
	if err == nil || s.Allows("a") || s.IDs() == nil {
		t.Errorf("a failed read opens hosts: %+v, %v", s, err)
	}
}

func TestTopologyConfigDropsWhatItCannotRead(t *testing.T) {
	cfg := &models.NetworkTopologyConfig{HostOverrides: "{broken b", ManualServices: `["b", {"hostId": "a"}]`, NodePositions: "b"}
	got := Of("a").TopologyConfig(cfg)
	if got.HostOverrides != "[]" || got.ManualServices != `[{"hostId":"a"}]` || got.NodePositions != "{}" {
		t.Errorf("got %+v", got)
	}
	if cfg.NodePositions != "b" {
		t.Error("the shared config was changed")
	}
}

// An entry the account may see can sit behind a proxy that runs on a machine it may not.
func TestIPInventoryNamesTheProxyOnlyToWhoMaySeeIt(t *testing.T) {
	entry := models.NetworkNPMEntry{MatchedType: "host", MatchedID: "a", ProxyType: "host", ProxyID: "b"}
	inv := &models.NetworkIPInventory{NPMHosts: []models.NetworkNPMEntry{entry}}
	if got := Of("a").IPInventory(inv).NPMHosts[0]; got.ProxyID != "" || got.ProxyType != "" {
		t.Errorf("hidden proxy named: %+v", got)
	}
	if got := Of("a", "b").IPInventory(inv).NPMHosts[0]; got.ProxyID != "b" {
		t.Errorf("visible proxy dropped: %+v", got)
	}
	if inv.NPMHosts[0].ProxyID != "b" {
		t.Error("the shared inventory was changed")
	}
}
