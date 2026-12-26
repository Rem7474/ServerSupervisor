package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad_InventoryOnlyNeedsItsOwnToken(t *testing.T) {
	load := func(yaml string) (*Config, error) {
		p := filepath.Join(t.TempDir(), "agent.yaml")
		if err := os.WriteFile(p, []byte(yaml), 0o600); err != nil {
			t.Fatal(err)
		}
		return Load(p)
	}
	if _, err := load("inventory_only: true\napi_key: k\n"); err == nil {
		t.Error("accepted without inventory_token")
	}
	if _, err := load("inventory_token: ssi_x\n"); err == nil {
		t.Error("a regular agent still needs api_key")
	}
	if cfg, err := load("inventory_only: true\ninventory_token: ssi_x\n"); err != nil || cfg.APIKey != "" {
		t.Errorf("%v", err)
	}
	if cfg, err := load("api_key: k\n"); err != nil || !cfg.CollectInventory || cfg.InventoryAppProbes {
		t.Errorf("defaults: %+v %v", cfg, err)
	}
}
