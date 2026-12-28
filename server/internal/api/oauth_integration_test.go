package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"github.com/serversupervisor/server/internal/config"
	"github.com/serversupervisor/server/internal/cookies"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/dispatch"
	"github.com/serversupervisor/server/internal/events"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/scheduler"
	"github.com/serversupervisor/server/internal/testutil"
	"github.com/serversupervisor/server/internal/ws"
)

func oauthRouter(t *testing.T, enabled bool) (*gin.Engine, *database.DB, *config.Config) {
	db, cfg := testutil.NewPostgresDBWithConfig(t)
	cfg.RateLimitRPS, cfg.RateLimitBurst, cfg.AgentRateLimitRPS, cfg.AgentRateLimitBurst = 1000, 1000, 1000, 1000
	cfg.BaseURL = "https://ss.example.org"
	cfg.MCPEnabled, cfg.OAuthTokenKey = enabled, strings.Repeat("k", 32)
	disp := dispatch.New(db)
	r, _, _, _, _, _, cleanup := SetupRouter(db, cfg, ws.NewNotificationHub(), events.NewBus(), scheduler.New(db, disp), disp)
	t.Cleanup(cleanup)
	return r, db, cfg
}

func sessionFor(t *testing.T, db *database.DB, cfg *config.Config, name, role string) string {
	t.Helper()
	if err := db.CreateUser(context.Background(), name, "x", role); err != nil {
		t.Fatal(err)
	}
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": name, "role": role, "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString([]byte(cfg.JWTSecret))
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func sendTo(r http.Handler, method, path string, headers map[string]string, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestOAuthMetadata(t *testing.T) {
	r, _, _ := oauthRouter(t, true)
	get := func(path string) map[string]any {
		w := sendTo(r, http.MethodGet, path, nil, "")
		var out map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &out); w.Code != 200 || err != nil {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
		return out
	}
	for _, path := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp"} {
		m := get(path)
		if m["resource"] != "https://ss.example.org/mcp" || m["authorization_servers"].([]any)[0] != "https://ss.example.org" {
			t.Errorf("%s: %v", path, m)
		}
	}
	m := get("/.well-known/oauth-authorization-server")
	first := func(k string) any { return m[k].([]any)[0] }
	if m["issuer"] != "https://ss.example.org" || m["authorization_endpoint"] != "https://ss.example.org/oauth/authorize" ||
		m["token_endpoint"] != "https://ss.example.org/oauth/token" || m["client_id_metadata_document_supported"] != true ||
		m["authorization_response_iss_parameter_supported"] != true || first("token_endpoint_auth_methods_supported") != "none" ||
		first("code_challenge_methods_supported") != "S256" || m["registration_endpoint"] != "https://ss.example.org/oauth/register" {
		t.Errorf("authorization server: %v", m)
	}
	// A client probing for something else must not receive the web page.
	for _, path := range []string{"/.well-known/openid-configuration", "/.well-known/oauth-authorization-server/mcp"} {
		if w := sendTo(r, http.MethodGet, path, nil, ""); w.Code != 404 {
			t.Errorf("%s: %d, want 404", path, w.Code)
		}
	}
}

func TestOAuthDisabledByDefault(t *testing.T) {
	r, db, cfg := oauthRouter(t, false)
	for _, path := range []string{"/oauth/authorize", "/oauth/token", "/oauth/register", "/mcp", "/.well-known/oauth-protected-resource", "/.well-known/oauth-authorization-server"} {
		if w := sendTo(r, http.MethodGet, path, nil, ""); w.Code != 404 {
			t.Errorf("%s: %d, want 404", path, w.Code)
		}
	}
	tok := sessionFor(t, db, cfg, "remy", models.RoleAdmin)
	w := sendTo(r, http.MethodGet, "/api/v1/oauth/grants", map[string]string{"Authorization": "Bearer " + tok}, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"enabled":false`) {
		t.Errorf("accesses page: %d %s", w.Code, w.Body)
	}
}

func TestOAuthConsentNeedsTheSession(t *testing.T) {
	r, db, cfg := oauthRouter(t, true)
	tok := sessionFor(t, db, cfg, "remy", models.RoleViewer)
	const approve = "/api/v1/oauth/requests/x/approve"

	if w := sendTo(r, http.MethodPost, approve, nil, `{}`); w.Code != 401 {
		t.Errorf("signed out: %d, want 401", w.Code)
	}
	cookie := map[string]string{"Cookie": cookies.AccessTokenName + "=" + tok}
	if w := sendTo(r, http.MethodPost, approve, cookie, `{}`); w.Code != 403 {
		t.Errorf("cookie without the CSRF header: %d, want 403", w.Code)
	}
	if w := sendTo(r, http.MethodPost, approve, map[string]string{"Authorization": "Bearer " + tok}, `{"code":"1"}`); w.Code != 404 {
		t.Errorf("unknown request: %d %s, want 404", w.Code, w.Body)
	}
	// Only an admin gives the right.
	body := `{"allowed":true}`
	if w := sendTo(r, http.MethodPut, "/api/v1/users/1/mcp-access", map[string]string{"Authorization": "Bearer " + tok}, body); w.Code != 403 {
		t.Errorf("right given by a viewer: %d, want 403", w.Code)
	}
}

func TestOAuthEndpointsAreRateLimited(t *testing.T) {
	r, _, _ := oauthRouter(t, true)
	last := 0
	for range 40 {
		last = sendTo(r, http.MethodPost, "/oauth/token", map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, "grant_type=x").Code
	}
	if last != http.StatusTooManyRequests {
		t.Errorf("40th request in a row: %d, want 429", last)
	}
}

func TestOAuthRegistration(t *testing.T) {
	r, db, cfg := oauthRouter(t, true)
	post := func(h http.Handler) *httptest.ResponseRecorder {
		return sendTo(h, http.MethodPost, "/oauth/register", map[string]string{"Content-Type": "application/json"}, `{"redirect_uris":["https://app.example/cb"]}`)
	}
	if w := post(r); w.Code != 201 || !strings.Contains(w.Body.String(), `"client_id":"ssc_`) {
		t.Fatalf("registration: %d %s", w.Code, w.Body)
	}
	last := 0
	for range 20 {
		last = post(r).Code
	}
	if last != http.StatusTooManyRequests {
		t.Errorf("20 registrations in a row: %d, want 429", last)
	}

	// With a list of accepted clients, registration does not exist.
	cfg.MCPClientIDs = []string{"https://app.example/client"}
	disp := dispatch.New(db)
	closed, _, _, _, _, _, cleanup := SetupRouter(db, cfg, ws.NewNotificationHub(), events.NewBus(), scheduler.New(db, disp), disp)
	t.Cleanup(cleanup)
	if w := post(closed); w.Code != 404 {
		t.Errorf("registration with a list: %d, want 404", w.Code)
	}
	if w := sendTo(closed, http.MethodGet, "/.well-known/oauth-authorization-server", nil, ""); strings.Contains(w.Body.String(), "registration_endpoint") {
		t.Errorf("metadata with a list: %s", w.Body)
	}
}
