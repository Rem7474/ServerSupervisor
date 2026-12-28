package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/serversupervisor/server/internal/config"
	"github.com/serversupervisor/server/internal/cookies"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/opaquetoken"
	oauthsvc "github.com/serversupervisor/server/internal/services/oauth"
)

// accessToken stores an authorization of an account and returns an access token
// of it. Its columns can be overridden to build one that must be refused.
func accessToken(t *testing.T, db *database.DB, cfg *config.Config, user string, over map[string]any) string {
	t.Helper()
	g := map[string]any{
		"scope": strings.Join(oauthsvc.Scopes(), " "), "resource": cfg.BaseURL + "/mcp", "client_id": "https://client.example/mcp",
		"token_expires": time.Now().Add(time.Minute), "revoked_at": nil,
	}
	for k, v := range over {
		g[k] = v
	}
	token, lookup := opaquetoken.Generate(oauthsvc.AccessPrefix)
	mac := hmac.New(sha256.New, []byte(cfg.OAuthTokenKey))
	mac.Write([]byte(token))
	id := uuid.NewString()
	var got string
	err := db.QueryRow(context.Background(), `
		WITH g AS (
			INSERT INTO oauth_grants (id, user_id, client_id, client_name, redirect_host, scope, resource, created_at, expires_at, revoked_at)
			SELECT $1, id, $3, 'Claude', 'claude.ai', $4, $5, NOW(), NOW() + INTERVAL '1 day', $6 FROM users WHERE username = $2
			RETURNING id
		)
		INSERT INTO oauth_access_tokens (grant_id, prefix, token_hash, created_at, expires_at)
		SELECT id, $7, $8, NOW(), $9 FROM g RETURNING prefix`,
		id, user, g["client_id"], g["scope"], g["resource"], g["revoked_at"], lookup, hex.EncodeToString(mac.Sum(nil)), g["token_expires"]).Scan(&got)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

// TestMCP_EndToEnd drives the real router: which tokens open /mcp, what an
// account sees through it, and that its token opens nothing else.
func TestMCP_EndToEnd(t *testing.T) {
	r, db, cfg := oauthRouter(t, true)
	ctx := context.Background()
	admin := map[string]string{"Authorization": "Bearer " + sessionFor(t, db, cfg, "remy", models.RoleAdmin)}
	viewerSession := sessionFor(t, db, cfg, "paul", models.RoleViewer)
	for _, name := range []string{"remy", "paul"} {
		u, err := db.GetUserByUsername(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		if w := sendTo(r, http.MethodPut, fmt.Sprintf("/api/v1/users/%d/mcp-access", u.ID), admin, `{"allowed":true}`); w.Code != 200 {
			t.Fatalf("give the right: %d %s", w.Code, w.Body)
		}
	}

	// Two hosts with a reading; the second one failed to list its packages.
	ids, agentKey, inventoryToken := map[string]string{}, "", ""
	now := time.Now().UTC().Format(time.RFC3339)
	for name, section := range map[string]string{
		"web": `"status":"ok","components":[{"kind":"package","name":"nginx","arch":"amd64","version":"1.24.0"},{"kind":"package","name":"openssl","arch":"amd64","version":"3.0.2"}]`,
		"db":  `"status":"unknown","reason":"timeout"`,
	} {
		var host struct {
			ID     string `json:"id"`
			APIKey string `json:"api_key"`
		}
		w := sendTo(r, http.MethodPost, "/api/v1/hosts", admin, fmt.Sprintf(`{"name":%q,"ip_address":"10.0.0.%d"}`, name, len(ids)+5))
		if err := json.Unmarshal(w.Body.Bytes(), &host); err != nil || host.APIKey == "" {
			t.Fatalf("register host: %d %s", w.Code, w.Body)
		}
		var tok models.InventoryTokenCreated
		w = sendTo(r, http.MethodPost, "/api/agent/inventory/token", map[string]string{cfg.APIKeyHeader: host.APIKey}, "")
		if err := json.Unmarshal(w.Body.Bytes(), &tok); err != nil || tok.Token == "" {
			t.Fatalf("enroll: %d %s", w.Code, w.Body)
		}
		body := fmt.Sprintf(`{"schema":1,"agent_version":"2","sections":[{"name":"packages","source":"dpkg","collected_at":%q,"details":{},%s}]}`, now, section)
		if w := sendTo(r, http.MethodPost, "/api/agent/inventory", map[string]string{"Authorization": "Bearer " + tok.Token}, body); w.Code != 204 {
			t.Fatalf("report: %d %s", w.Code, w.Body)
		}
		ids[name], agentKey, inventoryToken = host.ID, host.APIKey, tok.Token
	}

	call := func(token, tool, args string) (int, string) {
		w := sendTo(r, http.MethodPost, "/mcp", map[string]string{
			"Authorization": "Bearer " + token, "Content-Type": "application/json", "Accept": "application/json, text/event-stream",
		}, fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, tool, args))
		var out struct {
			Result struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"result"`
		}
		if json.Unmarshal(w.Body.Bytes(), &out) != nil || len(out.Result.Content) != 1 {
			return w.Code, w.Body.String()
		}
		return w.Code, out.Result.Content[0].Text
	}

	good := accessToken(t, db, cfg, "remy", nil)
	code, text := call(good, "search_component", `{"name":"nginx","match":"exact"}`)
	if code != 200 || !strings.Contains(text, `"version":"1.24.0"`) || !strings.Contains(text, `"host":"web"`) || !strings.Contains(text, `"source":"dpkg"`) ||
		!strings.Contains(text, `"host":"db","host_id":"`+ids["db"]) {
		t.Fatalf("search: %d %s", code, text)
	}
	if _, text = call(good, "get_host_inventory", `{"host_id":"`+ids["db"]+`"}`); !strings.Contains(text, `"reason":"timeout"`) || !strings.Contains(text, `"components":[]`) {
		t.Errorf("failed reading: %s", text)
	}

	var apiKey struct {
		Secret string `json:"secret"`
	}
	w := sendTo(r, http.MethodPost, "/api/v1/auth/api-keys", admin, `{"name":"k","scope":"read"}`)
	if err := json.Unmarshal(w.Body.Bytes(), &apiKey); err != nil || !strings.HasPrefix(apiKey.Secret, "ssk_") {
		t.Fatalf("personal key: %d %s", w.Code, w.Body)
	}
	for name, tc := range map[string]struct {
		token string
		code  int
	}{
		"web session":     {viewerSession, 401},
		"personal key":    {apiKey.Secret, 401},
		"agent key":       {agentKey, 401},
		"inventory token": {inventoryToken, 401},
		"altered":         {good[:len(good)-2] + "xx", 401},
		"expired":         {accessToken(t, db, cfg, "remy", map[string]any{"token_expires": time.Now().Add(-time.Second)}), 401},
		"revoked":         {accessToken(t, db, cfg, "remy", map[string]any{"revoked_at": time.Now()}), 401},
		"other audience":  {accessToken(t, db, cfg, "remy", map[string]any{"resource": "https://ss.example.org/other"}), 401},
		"other scope":     {accessToken(t, db, cfg, "remy", map[string]any{"scope": "offline_access"}), 403},
	} {
		if code, body := call(tc.token, "list_hosts", `{}`); code != tc.code || strings.Contains(body, "web") {
			t.Errorf("%s: %d %s, want %d", name, code, body, tc.code)
		}
	}
	// A session cookie, sent by a browser on its own, opens nothing either.
	if w := sendTo(r, http.MethodPost, "/mcp", map[string]string{"Cookie": cookies.AccessTokenName + "=" + viewerSession}, "{}"); w.Code != 401 ||
		!strings.Contains(w.Header().Get("WWW-Authenticate"), `resource_metadata="https://ss.example.org/.well-known/oauth-protected-resource/mcp"`) {
		t.Errorf("cookie: %d %q", w.Code, w.Header().Get("WWW-Authenticate"))
	}

	// Claude's token opens /mcp only.
	for _, h := range []map[string]string{{"Authorization": "Bearer " + good}, {cfg.APIKeyHeader: good}, {"Cookie": cookies.AccessTokenName + "=" + good}} {
		for _, path := range []string{"/api/v1/hosts", "/api/v1/inventory/targets", "/api/v1/oauth/grants"} {
			if w := sendTo(r, http.MethodGet, path, h, ""); w.Code != 401 {
				t.Errorf("%s with Claude's token: %d, want 401", path, w.Code)
			}
		}
		for _, path := range []string{"/api/agent/report", "/api/agent/inventory", "/api/agent/inventory/token"} {
			if w := sendTo(r, http.MethodPost, path, h, "{}"); w.Code != 401 {
				t.Errorf("%s with Claude's token: %d, want 401", path, w.Code)
			}
		}
	}

	// The account's hosts, checked again on each call: a restriction applies to
	// a token already issued.
	paul := accessToken(t, db, cfg, "paul", nil)
	if _, text := call(paul, "list_hosts", `{}`); !strings.Contains(text, `"total":2`) {
		t.Errorf("before the restriction: %s", text)
	}
	if err := db.SetHostPermission(ctx, "paul", ids["db"], "viewer"); err != nil {
		t.Fatal(err)
	}
	if _, text := call(paul, "list_hosts", `{}`); !strings.Contains(text, `"total":1`) || strings.Contains(text, ids["web"]) {
		t.Errorf("restricted account: %s", text)
	}
	for tool, args := range map[string]string{"get_host_inventory": `{"host_id":"` + ids["web"] + `"}`, "list_changes": `{"host_id":"` + ids["web"] + `"}`} {
		_, hidden := call(paul, tool, args)
		_, missing := call(paul, tool, `{"host_id":"does-not-exist"}`)
		if hidden != missing || strings.Contains(hidden, "nginx") {
			t.Errorf("%s: a hidden host answers %q, an unknown one %q", tool, hidden, missing)
		}
	}
	if _, text := call(paul, "search_component", `{"name":"nginx"}`); strings.Contains(text, "1.24.0") || strings.Contains(text, ids["web"]) {
		t.Errorf("search shows a hidden host: %s", text)
	}

	// The supervision follows the same limit, on every tool that names a host.
	rule := &models.AlertRule{SourceType: models.AlertSourceAgent, TargetType: models.AlertTargetAll, Metric: "cpu_percent", Operator: ">", Enabled: true}
	if err := db.CreateAlertRule(ctx, rule); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{ids["web"], ids["db"], "docker:container:c-web", "docker:compose:" + ids["web"] + ":shop", "ups:u1"} {
		if _, err := db.CreateAlertIncident(ctx, rule.ID, target, 97, "crit"); err != nil {
			t.Fatal(err)
		}
	}
	for host, id := range ids {
		c := models.DockerContainer{ID: "c-" + host, HostID: id, ContainerID: "c-" + host, Name: "app-" + host, Image: "shop", State: "running",
			EnvVars: map[string]string{"DB_PASSWORD": "hunter2"}, Labels: map[string]string{"token": "hunter2"}}
		if err := db.UpsertDockerContainers(ctx, id, []models.DockerContainer{c}); err != nil {
			t.Fatal(err)
		}
	}
	// A cluster with a guest on each of the two hosts, both backed up.
	conn, err := db.CreateProxmoxConnection(ctx, models.ProxmoxConnectionRequest{Name: "lab", APIURL: "https://pve.example.org:8006", TokenID: "root@pam!t", TokenSecret: "s", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	now2 := time.Now()
	for _, err := range []error{
		db.UpsertProxmoxNode(ctx, conn, "pve-node", "online", 4, 0.1, 8, 4, 60, "8", "home", "192.0.2.10"),
		db.UpsertProxmoxStorage(ctx, conn, "pve-node", "pve-store", "dir", 100, 50, 50, true, true, false),
		db.UpsertProxmoxGuest(ctx, conn, "pve-node", "vm", 101, "guest-web", "running", 2, 0.1, 4, 2, 10, 0, 60, ""),
		db.UpsertProxmoxGuest(ctx, conn, "pve-node", "lxc", 102, "guest-db", "running", 2, 0.1, 4, 2, 10, 5, 60, ""),
		db.UpsertProxmoxBackupRun(ctx, conn, "pve-node", 101, "UPID:web", "OK", &now2, &now2, "OK"),
		db.UpsertProxmoxBackupRun(ctx, conn, "pve-node", 102, "UPID:db", "failed", &now2, &now2, "no space left"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	guests, err := db.ListProxmoxGuests(ctx, conn, "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range guests {
		if _, err := db.UpsertProxmoxGuestLink(ctx, g.ID, ids[strings.TrimPrefix(g.Name, "guest-")], "confirmed", "auto"); err != nil {
			t.Fatal(err)
		}
	}
	for tool, wants := range map[string][]string{
		"list_proxmox_nodes":   {`"name":"pve-node"`, `"name":"pve-store"`},
		"list_proxmox_guests":  {`"name":"guest-web"`, `"name":"guest-db"`, `"host_id":"` + ids["web"]},
		"list_proxmox_backups": {`"guest":"guest-web"`, `"last_backup":"failed"`, `"error":"no space left"`},
	} {
		_, text := call(good, tool, `{}`)
		for _, w := range wants {
			if !strings.Contains(text, w) {
				t.Errorf("%s lacks %s: %s", tool, w, text)
			}
		}
		_, limited := call(paul, tool, `{}`)
		if strings.Contains(limited, "guest-web") || strings.Contains(limited, "pve-store") {
			t.Errorf("%s shows what is hidden: %s", tool, limited)
		}
		if tool != "list_proxmox_nodes" && !strings.Contains(limited, "guest-db") {
			t.Errorf("%s lacks the guest of the account: %s", tool, limited)
		}
	}

	for tool, args := range map[string]string{
		"list_host_states": `{}`, "list_containers": `{}`, "list_alerts": `{}`, "list_ups": `{}`, "list_probes": `{}`, "list_certificates": `{}`,
		"list_proxmox_nodes": `{}`, "list_proxmox_guests": `{}`, "list_proxmox_backups": `{}`,
	} {
		_, all := call(good, tool, args)
		_, limited := call(paul, tool, args)
		for _, text := range []string{all, limited} {
			if !strings.HasPrefix(text, "{") || strings.Contains(text, "hunter2") {
				t.Errorf("%s: %s", tool, text)
			}
		}
		if strings.Contains(limited, ids["web"]) || strings.Contains(limited, "app-web") || strings.Contains(limited, "ups:u1") {
			t.Errorf("%s shows a hidden host: %s", tool, limited)
		}
	}
	if _, text := call(good, "list_alerts", `{}`); strings.Count(text, `"severity"`) != 5 || strings.Count(text, `"host":"web"`) != 3 || !strings.Contains(text, `"container":"app-web"`) {
		t.Errorf("alerts of the fleet: %s", text)
	}
	if _, text := call(paul, "list_alerts", `{}`); strings.Count(text, `"severity"`) != 1 || !strings.Contains(text, `"host":"db"`) {
		t.Errorf("alerts of the restricted account: %s", text)
	}
	for _, tool := range []string{"get_host_state", "list_alerts", "list_containers"} {
		_, hidden := call(paul, tool, `{"host_id":"`+ids["web"]+`"}`)
		if _, missing := call(paul, tool, `{"host_id":"does-not-exist"}`); hidden != missing || hidden != "machine not found" {
			t.Errorf("%s: a hidden host answers %q, an unknown one %q", tool, hidden, missing)
		}
	}

	// An authorization given for the inventory alone opens nothing else.
	inventoryOnly := accessToken(t, db, cfg, "remy", map[string]any{"scope": oauthsvc.ScopeInventory})
	if _, text := call(inventoryOnly, "list_hosts", `{}`); !strings.Contains(text, `"total":2`) {
		t.Errorf("inventory: %s", text)
	}
	if _, text := call(inventoryOnly, "list_alerts", `{}`); !strings.Contains(text, "unknown tool") {
		t.Errorf("alerts without the right: %s", text)
	}
}
