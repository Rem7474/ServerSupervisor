package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/serversupervisor/server/internal/dispatch"
	"github.com/serversupervisor/server/internal/events"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/scheduler"
	"github.com/serversupervisor/server/internal/testutil"
	"github.com/serversupervisor/server/internal/ws"
)

// TestInventory_EndToEnd drives the real router: enrolment, reports, refusals,
// reads limited by host permissions, revocation.
func TestInventory_EndToEnd(t *testing.T) {
	db, cfg := testutil.NewPostgresDBWithConfig(t)
	cfg.RateLimitRPS, cfg.RateLimitBurst, cfg.AgentRateLimitRPS, cfg.AgentRateLimitBurst = 1000, 1000, 1000, 1000
	disp := dispatch.New(db)
	r, _, _, _, _, _, cleanup := SetupRouter(db, cfg, ws.NewNotificationHub(), events.NewBus(), scheduler.New(db, disp), disp)
	t.Cleanup(cleanup)
	ctx := context.Background()

	do := func(method, path, auth, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if strings.HasPrefix(auth, "Bearer ") {
			req.Header.Set("Authorization", auth)
		} else {
			req.Header.Set(cfg.APIKeyHeader, auth)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	want := func(w *httptest.ResponseRecorder, code int, what string) {
		t.Helper()
		if w.Code != code {
			t.Fatalf("%s: %d, want %d: %s", what, w.Code, code, w.Body.String())
		}
	}
	decode := func(w *httptest.ResponseRecorder, v any) {
		t.Helper()
		want(w, http.StatusOK, "read")
		if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
			t.Fatal(err)
		}
	}
	session := func(username, role string) string {
		if err := db.CreateUser(ctx, username, "x", role); err != nil {
			t.Fatal(err)
		}
		tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"sub": username, "role": role, "exp": time.Now().Add(time.Hour).Unix(),
		}).SignedString([]byte(cfg.JWTSecret))
		if err != nil {
			t.Fatal(err)
		}
		return "Bearer " + tok
	}
	admin, viewer := session("invadmin", models.RoleAdmin), session("invviewer", models.RoleViewer)

	keys := map[string]string{}
	for _, name := range []string{"web", "db"} {
		w := do(http.MethodPost, "/api/v1/hosts", admin, fmt.Sprintf(`{"name":%q,"ip_address":"10.0.0.%d"}`, name, len(keys)+5))
		var created struct {
			ID     string `json:"id"`
			APIKey string `json:"api_key"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || created.APIKey == "" {
			t.Fatalf("register host: %d %s", w.Code, w.Body.String())
		}
		keys[name], keys[name+"-id"] = created.APIKey, created.ID
	}
	enroll := func(name string) string {
		w := do(http.MethodPost, "/api/agent/inventory/token", keys[name], "")
		want(w, http.StatusCreated, "enroll")
		var tok models.InventoryTokenCreated
		if err := json.Unmarshal(w.Body.Bytes(), &tok); err != nil {
			t.Fatal(err)
		}
		if tok.TargetID != keys[name+"-id"] || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("enroll: %+v", tok)
		}
		return "Bearer " + tok.Token
	}
	report := func(at time.Time, status, components string) string {
		return fmt.Sprintf(`{"schema":1,"agent_version":"2.0.0","sections":[{"name":"packages","status":%q,"source":"dpkg","collected_at":%q,"details":{},"components":[%s]}]}`,
			status, at.UTC().Format(time.RFC3339Nano), components)
	}
	comp := func(name, version string) string {
		return fmt.Sprintf(`{"kind":"package","name":%q,"arch":"amd64","version":%q}`, name, version)
	}
	const push = "/api/agent/inventory"
	start := time.Now().Add(-time.Hour)

	// Only an inventory token opens the route, and it opens nothing else.
	web := enroll("web")
	want(do(http.MethodPost, push, keys["web"], report(start, "ok", "")), http.StatusUnauthorized, "agent key")
	want(do(http.MethodPost, push, admin, report(start, "ok", "")), http.StatusUnauthorized, "session")
	want(do(http.MethodPost, push, web+"x", report(start, "ok", "")), http.StatusUnauthorized, "altered token")
	want(do(http.MethodGet, "/api/v1/inventory/targets", web, ""), http.StatusUnauthorized, "inventory token on the API")
	want(do(http.MethodPost, "/api/agent/report", web, "{}"), http.StatusUnauthorized, "inventory token on /report")
	want(do(http.MethodPost, "/api/agent/report", strings.TrimPrefix(web, "Bearer "), "{}"), http.StatusUnauthorized, "inventory token as agent key")

	// Oversized and malformed bodies are refused and store nothing.
	want(do(http.MethodPost, push, web, `{"schema":1,"agent_version":"`+strings.Repeat("a", 3<<20)+`"}`), http.StatusRequestEntityTooLarge, "too large")
	want(do(http.MethodPost, push, web, `{"schema":1,"host_id":"other"}`), http.StatusBadRequest, "unknown field")
	want(do(http.MethodPost, push, web, report(start, "ok", comp("a", "1"))+"{}"), http.StatusBadRequest, "trailing data")

	want(do(http.MethodPost, push, web, report(start, "ok", comp("nginx", "1.24")+","+comp("openssl", "3.0"))), http.StatusNoContent, "report")
	want(do(http.MethodPost, push, web, "{}"), http.StatusBadRequest, "empty report")
	want(do(http.MethodPost, push, web, "{}"), http.StatusBadRequest, "last of the burst")
	want(do(http.MethodPost, push, web, "{}"), http.StatusTooManyRequests, "rate limit")

	// The limit is per target: another host still reports.
	db2 := enroll("db")
	want(do(http.MethodPost, push, db2, report(start, "ok", comp("nginx", "1.24")+","+comp("nginx-common", "1.24"))), http.StatusNoContent, "db report")
	want(do(http.MethodPost, push, db2, report(start.Add(time.Minute), "ok", comp("nginx", "1.26"))), http.StatusNoContent, "db second report")
	want(do(http.MethodPost, push, db2, report(start, "ok", comp("nginx", "0.1"))), http.StatusNoContent, "late report")

	var changes models.InventoryChangePage
	decode(do(http.MethodGet, "/api/v1/inventory/changes", viewer, ""), &changes)
	if len(changes.Items) != 2 || changes.Items[0].Change != "removed" || changes.Items[1].Change != "updated" ||
		*changes.Items[1].OldVersion != "1.24" || *changes.Items[1].NewVersion != "1.26" {
		t.Fatalf("changes: %+v", changes.Items)
	}

	// A failed reading: the version is unknown, the old one is dated.
	want(do(http.MethodPost, push, db2, `{"schema":1,"agent_version":"2","sections":[{"name":"packages","status":"unknown","reason":"timeout","source":"dpkg","collected_at":"`+
		time.Now().UTC().Format(time.RFC3339)+`","details":{}}]}`), http.StatusNoContent, "failed reading")
	var page models.InventoryPage
	decode(do(http.MethodGet, "/api/v1/inventory/targets/"+keys["db-id"]+"/components", viewer, ""), &page)
	if len(page.Items) != 1 || page.Items[0].Version != nil || page.Items[0].UnknownReason != "timeout" ||
		*page.Items[0].LastKnownVersion != "1.26" || page.Items[0].LastKnownAt.Sub(start.Add(time.Minute)).Abs() > time.Second {
		t.Fatalf("components: %+v", page.Items)
	}

	// Search pages through both hosts and names those it cannot vouch for.
	var found []string
	cursor := ""
	for range 3 {
		var res models.InventorySearchResult
		decode(do(http.MethodGet, "/api/v1/inventory/search?name=NGINX&match=exact&limit=1&cursor="+cursor, viewer, ""), &res)
		for _, i := range res.Items {
			found = append(found, i.TargetName)
		}
		if len(res.Uncovered) != 2 {
			t.Fatalf("uncovered: %+v", res.Uncovered)
		}
		if cursor = res.NextCursor; cursor == "" {
			break
		}
	}
	if len(found) != 2 || found[0] == found[1] {
		t.Fatalf("search found %v", found)
	}
	want(do(http.MethodGet, "/api/v1/inventory/search?name=nginx&cursor=%21", viewer, ""), http.StatusBadRequest, "bad cursor")

	// A standalone machine; then the viewer is limited to one host.
	w := do(http.MethodPost, "/api/v1/inventory/agents", admin, `{"name":"pbs"}`)
	want(w, http.StatusCreated, "standalone")
	var pbs models.InventoryTokenCreated
	_ = json.Unmarshal(w.Body.Bytes(), &pbs)
	want(do(http.MethodPost, "/api/v1/inventory/agents", viewer, `{"name":"x"}`), http.StatusForbidden, "viewer creates an agent")
	want(do(http.MethodGet, "/api/v1/inventory/agents", viewer, ""), http.StatusForbidden, "viewer lists agents")
	var listed []models.InventoryAgent
	decode(do(http.MethodGet, "/api/v1/inventory/agents", admin, ""), &listed)
	if len(listed) != 3 || listed[0].Name != "db" || listed[1].Name != "pbs" || listed[2].Name != "web" {
		t.Fatalf("agents: %+v", listed)
	}
	var targets []models.InventoryTarget
	decode(do(http.MethodGet, "/api/v1/inventory/targets", viewer, ""), &targets)
	if len(targets) != 3 {
		t.Fatalf("unrestricted viewer sees %d targets", len(targets))
	}
	if err := db.SetHostPermission(ctx, "invviewer", keys["web-id"], "viewer"); err != nil {
		t.Fatal(err)
	}
	decode(do(http.MethodGet, "/api/v1/inventory/targets", viewer, ""), &targets)
	if len(targets) != 1 || targets[0].Name != "web" {
		t.Fatalf("restricted viewer sees %+v", targets)
	}
	for _, id := range []string{keys["db-id"], pbs.TargetID} {
		want(do(http.MethodGet, "/api/v1/inventory/targets/"+id+"/components", viewer, ""), http.StatusNotFound, "hidden target")
	}
	decode(do(http.MethodGet, "/api/v1/inventory/changes", viewer, ""), &changes)
	if len(changes.Items) != 0 {
		t.Fatalf("restricted viewer sees changes of a hidden host: %+v", changes.Items)
	}

	// Revocation holds until an administrator lifts it.
	agents := "/api/v1/inventory/agents/"
	want(do(http.MethodDelete, agents+keys["db-id"]+"/token", admin, ""), http.StatusNoContent, "revoke")
	want(do(http.MethodPost, push, db2, report(time.Now(), "ok", "")), http.StatusUnauthorized, "revoked token")
	want(do(http.MethodPost, "/api/agent/inventory/token", keys["db"], ""), http.StatusForbidden, "enrol after revocation")
	want(do(http.MethodPost, agents+keys["db-id"]+"/token", admin, ""), http.StatusCreated, "renew")
	enroll("db")

	want(do(http.MethodDelete, agents+keys["db-id"], admin, ""), http.StatusNotFound, "deleting a host through the inventory")
	want(do(http.MethodDelete, agents+pbs.TargetID, admin, ""), http.StatusNoContent, "delete standalone")
}
