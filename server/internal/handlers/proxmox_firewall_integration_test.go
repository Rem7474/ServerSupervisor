package handlers_test

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/serversupervisor/server/internal/handlers"
	proxmoxsvc "github.com/serversupervisor/server/internal/services/proxmox"
	"github.com/serversupervisor/server/internal/testutil"
)

// The firewall read routes translate service errors through respondError: an
// unknown connection is a 404, an empty fleet an empty overview.
func TestProxmoxFirewallRoutes(t *testing.T) {
	db, cfg := testutil.NewPostgresDBWithConfig(t)
	h := handlers.NewProxmoxHandler(proxmoxsvc.NewService(db, cfg, nil))
	r := gin.New()
	r.GET("/proxmox/firewall", h.GetFirewallOverview)
	r.GET("/proxmox/firewall/scope", h.GetFirewallScope)
	r.GET("/proxmox/firewall/changes", h.ListFirewallChanges)
	r.GET("/proxmox/firewall/evaluate", h.EvaluateFirewall)

	if w := doJSON(t, r, http.MethodGet, "/proxmox/firewall", nil); w.Code != http.StatusOK {
		t.Fatalf("overview status = %d, body = %s", w.Code, w.Body.String())
	}
	for _, path := range []string{
		"/proxmox/firewall/scope?connection_id=00000000-0000-0000-0000-000000000000&kind=cluster&ref=",
		"/proxmox/firewall/evaluate?connection_id=00000000-0000-0000-0000-000000000000&guest=n/1&src=1.2.3.4&proto=tcp&dport=22",
	} {
		if w := doJSON(t, r, http.MethodGet, path, nil); w.Code < 400 {
			t.Errorf("%s: status = %d, want an error for an unknown connection", path, w.Code)
		}
	}
}

// Rule writes validate the body and the target before anything is sent to PVE:
// a malformed body or position is a 400, an unknown scope is refused.
func TestProxmoxFirewallRuleWriteRoutesRejectBadInput(t *testing.T) {
	db, cfg := testutil.NewPostgresDBWithConfig(t)
	h := handlers.NewProxmoxHandler(proxmoxsvc.NewService(db, cfg, nil))
	r := gin.New()
	r.POST("/proxmox/firewall/rules", h.CreateFirewallRule)
	r.PUT("/proxmox/firewall/rules/:pos", h.UpdateFirewallRule)
	r.DELETE("/proxmox/firewall/rules/:pos", h.DeleteFirewallRule)

	body := map[string]any{
		"connection_id": "00000000-0000-0000-0000-000000000000", "kind": "cluster", "ref": "",
		"type": "in", "action": "ACCEPT", "enable": true,
	}
	if w := doJSON(t, r, http.MethodPost, "/proxmox/firewall/rules", "not json"); w.Code != http.StatusBadRequest {
		t.Errorf("malformed body: status = %d, want 400", w.Code)
	}
	if w := doJSON(t, r, http.MethodPut, "/proxmox/firewall/rules/abc", body); w.Code != http.StatusBadRequest {
		t.Errorf("bad position: status = %d, want 400", w.Code)
	}
	if w := doJSON(t, r, http.MethodDelete, "/proxmox/firewall/rules/abc", body); w.Code != http.StatusBadRequest {
		t.Errorf("bad position on delete: status = %d, want 400", w.Code)
	}
	for _, c := range []struct{ method, path string }{
		{http.MethodPost, "/proxmox/firewall/rules"},
		{http.MethodPut, "/proxmox/firewall/rules/0"},
		{http.MethodDelete, "/proxmox/firewall/rules/0"},
	} {
		if w := doJSON(t, r, c.method, c.path, body); w.Code != http.StatusNotFound {
			t.Errorf("%s %s on an unknown scope: status = %d, want 404 (%s)", c.method, c.path, w.Code, w.Body.String())
		}
	}
}
