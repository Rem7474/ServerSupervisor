package handlers_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/serversupervisor/server/internal/handlers"
	netpolicysvc "github.com/serversupervisor/server/internal/services/netpolicy"
	"github.com/serversupervisor/server/internal/testutil"
)

// newNetPolicyRouter mirrors registerNetPolicyRoutes: reads open to any
// authenticated role, writes behind the admin gate.
func newNetPolicyRouter(t *testing.T, role string) *gin.Engine {
	t.Helper()
	db, _ := testutil.NewPostgresDBWithConfig(t)
	svc := netpolicysvc.NewService(db)
	svc.EnableCompliance(db)
	h := handlers.NewNetPolicyHandler(svc)
	r := gin.New()
	r.Use(withRole(role))
	r.GET("/network/policy", h.Overview)
	r.GET("/network/policy/seed", h.SeedProposals)
	r.GET("/network/policy/npm", h.NPMStatus)
	r.GET("/network/policy/compliance", h.Compliance)
	admin := r.Group("")
	admin.Use(withRoleGate("admin"))
	admin.POST("/network/policy/seed/import", h.ImportSeed)
	admin.POST("/network/policy/npm/sync", h.SyncNPM)
	admin.POST("/network/policy/compliance/ack", h.AckFinding)
	admin.DELETE("/network/policy/compliance/ack", h.UnackFinding)
	admin.POST("/network/policy/zones", h.CreateZone)
	admin.PUT("/network/policy/zones/:key", h.UpdateZone)
	admin.DELETE("/network/policy/zones/:key", h.DeleteZone)
	admin.POST("/network/policy/zones/:key/members", h.AddMember)
	admin.DELETE("/network/policy/zones/:key/members/:member_id", h.RemoveMember)
	admin.POST("/network/policy/flows", h.CreateFlow)
	admin.PUT("/network/policy/flows/:id", h.UpdateFlow)
	admin.POST("/network/policy/flows/:id/approve", h.ApproveFlow)
	admin.DELETE("/network/policy/flows/:id", h.DeleteFlow)
	return r
}

func decodeMap(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return m
}

func TestNetPolicyLifecycle(t *testing.T) {
	r := newNetPolicyRouter(t, "admin")
	expect := func(method, path string, body any, want int) []byte {
		t.Helper()
		w := doJSON(t, r, method, path, body)
		if w.Code != want {
			t.Fatalf("%s %s = %d, want %d, body = %s", method, path, w.Code, want, w.Body.String())
		}
		return w.Body.Bytes()
	}

	// Zone: create, reject duplicate and bad body, update, then delete.
	zone := map[string]any{"key": "lab", "label": "Lab", "color": "#112233"}
	expect(http.MethodPost, "/network/policy/zones", zone, http.StatusCreated)
	expect(http.MethodPost, "/network/policy/zones", zone, http.StatusConflict)
	expect(http.MethodPost, "/network/policy/zones", "not-an-object", http.StatusBadRequest)
	zone["label"] = "Lab 2"
	updated := decodeMap(t, expect(http.MethodPut, "/network/policy/zones/lab", zone, http.StatusOK))
	if updated["label"] != "Lab 2" {
		t.Fatalf("zone label = %v", updated["label"])
	}
	expect(http.MethodPut, "/network/policy/zones/nope", zone, http.StatusNotFound)

	// Member: add, then remove.
	member := decodeMap(t, expect(http.MethodPost, "/network/policy/zones/lab/members",
		map[string]any{"kind": "ip", "ref": "10.9.0.5"}, http.StatusCreated))
	expect(http.MethodPost, "/network/policy/zones/lab/members", map[string]any{"kind": "ip", "ref": "bad"}, http.StatusBadRequest)
	expect(http.MethodDelete, "/network/policy/zones/lab/members/"+member["id"].(string), nil, http.StatusNoContent)

	// Flow: manual origin accepted, npm origin refused by hand.
	flow := map[string]any{"src_kind": "zone", "src_ref": "apps", "dst_kind": "zone", "dst_ref": "lab",
		"proto": "tcp", "ports": "8080", "reason": "api"}
	created := decodeMap(t, expect(http.MethodPost, "/network/policy/flows", flow, http.StatusCreated))
	id := created["id"].(string)
	forged := map[string]any{"src_kind": "zone", "src_ref": "apps", "dst_kind": "zone", "dst_ref": "lab",
		"proto": "tcp", "ports": "9090", "reason": "x", "origin": "npm"}
	expect(http.MethodPost, "/network/policy/flows", forged, http.StatusBadRequest)
	flow["ports"] = "8081"
	expect(http.MethodPut, "/network/policy/flows/"+id, flow, http.StatusOK)
	expect(http.MethodPost, "/network/policy/flows/"+id+"/approve", nil, http.StatusConflict) // already active
	expect(http.MethodPost, "/network/policy/flows/00000000-0000-0000-0000-000000000000/approve", nil, http.StatusNotFound)

	overview := decodeMap(t, expect(http.MethodGet, "/network/policy", nil, http.StatusOK))
	if flows, _ := overview["flows"].([]any); len(flows) != 1 {
		t.Fatalf("flows = %v", overview["flows"])
	}
	expect(http.MethodDelete, "/network/policy/flows/"+id, nil, http.StatusNoContent)
	expect(http.MethodDelete, "/network/policy/zones/lab", nil, http.StatusNoContent)
	expect(http.MethodDelete, "/network/policy/zones/lab", nil, http.StatusNotFound)

	// Seed proposals are listed, and importing needs at least one key.
	var seeds []map[string]any
	if err := json.Unmarshal(expect(http.MethodGet, "/network/policy/seed", nil, http.StatusOK), &seeds); err != nil || len(seeds) == 0 {
		t.Fatalf("seeds = %v, err = %v", seeds, err)
	}
	expect(http.MethodPost, "/network/policy/seed/import", map[string]any{"keys": []string{}}, http.StatusBadRequest)
	expect(http.MethodPost, "/network/policy/seed/import", map[string]any{"keys": []string{seeds[0]["key"].(string)}}, http.StatusCreated)

	// NPM: no sync yet; a sync without an NPM source is a no-op, not a crash.
	if st := decodeMap(t, expect(http.MethodGet, "/network/policy/npm", nil, http.StatusOK)); st["last_sync"] != nil {
		t.Fatalf("last_sync = %v", st["last_sync"])
	}
	w := doJSON(t, r, http.MethodPost, "/network/policy/npm/sync", nil)
	if w.Code >= http.StatusInternalServerError {
		t.Fatalf("sync status = %d, body = %s", w.Code, w.Body.String())
	}
}

func TestNetPolicyWritesAreAdminOnly(t *testing.T) {
	r := newNetPolicyRouter(t, "viewer")
	if w := doJSON(t, r, http.MethodGet, "/network/policy", nil); w.Code != http.StatusOK {
		t.Fatalf("viewer read = %d", w.Code)
	}
	w := doJSON(t, r, http.MethodPost, "/network/policy/zones", map[string]any{"key": "x", "label": "X"})
	if w.Code != http.StatusForbidden {
		t.Fatalf("viewer write = %d", w.Code)
	}
}

func TestNetPolicyComplianceAck(t *testing.T) {
	r := newNetPolicyRouter(t, "admin")
	do := func(method, path string, body any, want int) []byte {
		t.Helper()
		w := doJSON(t, r, method, path, body)
		if w.Code != want {
			t.Fatalf("%s %s = %d, want %d, body = %s", method, path, w.Code, want, w.Body.String())
		}
		return w.Body.Bytes()
	}
	// No zone has a member yet: nothing to compare against.
	rep := decodeMap(t, do(http.MethodGet, "/network/policy/compliance", nil, http.StatusOK))
	if rep["configured"] != false || rep["open"] != float64(0) {
		t.Fatalf("report = %v", rep)
	}
	ack := map[string]any{"code": "host_without_zone", "subject": "h1", "reason": "invité"}
	do(http.MethodPost, "/network/policy/compliance/ack", map[string]any{"code": "host_without_zone", "subject": "h1"}, http.StatusBadRequest)
	do(http.MethodPost, "/network/policy/compliance/ack", "not-an-object", http.StatusBadRequest)
	do(http.MethodPost, "/network/policy/compliance/ack", ack, http.StatusNoContent)
	do(http.MethodDelete, "/network/policy/compliance/ack?code=host_without_zone&subject=h1", nil, http.StatusNoContent)
	do(http.MethodDelete, "/network/policy/compliance/ack?code=host_without_zone&subject=h1", nil, http.StatusNotFound)
}
