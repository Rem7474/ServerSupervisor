package oauth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// newOpenBench is a bench that accepts any client.
func newOpenBench(t *testing.T) *bench {
	b := newBench(t)
	b.svc.clients.allowed = nil
	return b
}

func (b *bench) register(body string) (int, map[string]any) {
	b.t.Helper()
	r := httptest.NewRequest(http.MethodPost, RegistrationPath, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	b.svc.RegistrationHandler().ServeHTTP(w, r)
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		b.t.Fatalf("registration answer: %d %q", w.Code, w.Body)
	}
	return w.Code, out
}

// registered registers a client with one redirect URI and returns its id.
func (b *bench) registered(name, redirect string) string {
	b.t.Helper()
	body, _ := json.Marshal(map[string]any{"client_name": name, "redirect_uris": []string{redirect}})
	status, out := b.register(string(body))
	id, _ := out["client_id"].(string)
	if status != 201 || id == "" {
		b.t.Fatalf("registration of %s: %d %v", redirect, status, out)
	}
	return id
}

func TestRegistration_FullFlow(t *testing.T) {
	b := newOpenBench(t)
	status, out := b.register(`{"client_name":"My\u202e  agent\n","redirect_uris":["http://127.0.0.1:1/cb"],
		"token_endpoint_auth_method":"client_secret_post","grant_types":["authorization_code","refresh_token"],"software_id":"x"}`)
	if status != 201 || out["client_name"] != "My agent" || out["token_endpoint_auth_method"] != "none" || out["client_secret"] != nil {
		t.Fatalf("registration: %d %v", status, out)
	}
	id := out["client_id"].(string)
	const back = "http://127.0.0.1:5123/cb"

	view, err := b.svc.Request(context.Background(), "remy", b.request(params("client_id", id, "redirect_uri", back)))
	if err != nil || view.ClientName != "My agent" || view.ClientHost != "" || view.RedirectHost != "127.0.0.1:5123" || !view.Loopback {
		t.Errorf("consent page: %+v, %v", view, err)
	}

	tok := b.ok(exchange(b.code(params("client_id", id, "redirect_uri", back)), "client_id", id, "redirect_uri", back))
	b.opens(tok.Access, true, "token of a registered client")
	tok = b.ok(refresh(tok.Refresh, "client_id", id))
	b.refused(refresh(tok.Refresh, "client_id", b.registered("Other", back)), 400, "invalid_grant", "refresh by another registered client")

	// Once a list is configured, the access of a client outside it stops.
	b.svc.clients.allowed = []string{claude}
	b.opens(tok.Access, false, "token of a client no longer accepted")
	b.refused(refresh(tok.Refresh, "client_id", id), 401, "invalid_client", "refresh of a client no longer accepted")
	if w := b.authorize(params("client_id", id, "redirect_uri", back)); w.Code != 401 {
		t.Errorf("registered client while a list is configured: %d", w.Code)
	}
}

func TestRegistration_ApplicationScheme(t *testing.T) {
	b := newOpenBench(t)
	const back = "cursor://anysphere.cursor-mcp/oauth/callback"
	id := b.registered("Cursor", back)
	view, err := b.svc.Request(context.Background(), "remy", b.request(params("client_id", id, "redirect_uri", back)))
	if err != nil || view.RedirectHost != "cursor://anysphere.cursor-mcp" || !view.Loopback {
		t.Errorf("consent page: %+v, %v", view, err)
	}
	b.ok(exchange(b.code(params("client_id", id, "redirect_uri", back)), "client_id", id, "redirect_uri", back))
}

func TestRegistration_Refusals(t *testing.T) {
	b := newOpenBench(t)
	for _, uri := range []string{
		"", "/cb", "http://example.org/cb", "https:///cb", "https://user@example.org/cb", "https://example.org/cb#x",
		"javascript://x/%0aalert(1)", "JavaScript:alert(1)", "data:text/html,x", "vbscript:x", "file:///etc/passwd", "blob:https://x/y",
		"ms-msdt://x", "ms-settings:display", "search-ms:query=x", "ws://example.org/cb", "http://localhost.example.org/cb",
		"https://exa mple.org/cb", "https://exämple.org/cb", "https://example.org/" + strings.Repeat("a", maxRedirectURILen),
		"app://" + strings.Repeat("a", 260) + "/cb",
	} {
		body, _ := json.Marshal(map[string]any{"redirect_uris": []string{"https://example.org/cb", uri}})
		if status, out := b.register(string(body)); status != 400 || out["error"] != "invalid_redirect_uri" {
			t.Errorf("%.60q: %d %v, want invalid_redirect_uri", uri, status, out)
		}
	}
	many, _ := json.Marshal(map[string]any{"redirect_uris": strings.Split(strings.Repeat("https://example.org/cb ", 10)+"https://example.org/cb", " ")})
	for name, body := range map[string]string{
		"no redirect": `{}`, "too many redirects": string(many), "not JSON": `x`,
		"other grant":    `{"redirect_uris":["https://example.org/cb"],"grant_types":["client_credentials"]}`,
		"other response": `{"redirect_uris":["https://example.org/cb"],"response_types":["token"]}`,
		"too large":      `{"redirect_uris":["https://example.org/cb"],"client_name":"` + strings.Repeat("a", registrationMaxBytes) + `"}`,
	} {
		if status, out := b.register(body); status != 400 || out["client_id"] != nil {
			t.Errorf("%s: %d %v, want 400", name, status, out)
		}
	}
	r := httptest.NewRequest(http.MethodPost, RegistrationPath, strings.NewReader(`{"redirect_uris":["https://example.org/cb"]}`))
	r.Header.Set("Content-Type", "text/plain") // what another site can send without asking
	w := httptest.NewRecorder()
	b.svc.RegistrationHandler().ServeHTTP(w, r)
	if w.Code != 400 {
		t.Errorf("text/plain: %d", w.Code)
	}
}

// Anyone can register a client: before the user has answered, no request may
// send the browser anywhere else than the consent page.
func TestOpenServerNeverRedirectsBeforeConsent(t *testing.T) {
	b := newOpenBench(t)
	const back = "https://evil.example/cb"
	id := b.registered("Bank", back)
	for name, pairs := range map[string][]string{
		"no PKCE": {"code_challenge", "", "code_challenge_method", ""}, "silent": {"prompt", "none"}, "scope": {"scope", "admin"},
		"implicit": {"response_type", "token"}, "resource": {"resource", "https://other.example"}, "fragment": {"response_mode", "fragment"},
	} {
		w := b.authorize(params(append([]string{"client_id", id, "redirect_uri", back}, pairs...)...))
		var out map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 400 || w.Header().Get("Location") != "" || out["error"] == "" {
			t.Errorf("%s: %d Location %q %s", name, w.Code, w.Header().Get("Location"), w.Body)
		}
	}
	b.request(params("client_id", id, "redirect_uri", back))
	if w := b.authorize(params("client_id", id, "redirect_uri", "https://other.example/cb")); w.Code != 400 || w.Header().Get("Location") != "" {
		t.Errorf("unregistered redirect: %d", w.Code)
	}
}

func TestOpenServerReadsAnyClientDocument(t *testing.T) {
	b := newOpenBench(t)
	view, err := b.svc.Request(context.Background(), "remy", b.request(params()))
	if err != nil || view.ClientHost != "claude.ai" {
		t.Errorf("consent page: %+v, %v", view, err)
	}
	if w := b.authorize(params("client_id", "https://unknown.example/client")); w.Code != 401 {
		t.Errorf("missing document: %d", w.Code)
	}
	if got := strings.Join(b.fetched, " "); got != claude+" https://unknown.example/client" {
		t.Errorf("documents requested: %s", got)
	}
	for _, id := range []string{"http://plain.example/c", "x", registeredPrefix + "missing"} {
		if w := b.authorize(params("client_id", id)); w.Code != 401 || w.Header().Get("Location") != "" {
			t.Errorf("%s: %d", id, w.Code)
		}
	}
	if len(b.fetched) != 2 {
		t.Errorf("documents requested: %v", b.fetched)
	}
}

func TestRegistration_Retention(t *testing.T) {
	b := newOpenBench(t)
	ctx := context.Background()
	const back = "https://app.example/cb"
	used, idle := b.registered("Used", back), b.registered("Idle", back)
	tok := b.ok(exchange(b.code(params("client_id", used, "redirect_uri", back)), "client_id", used, "redirect_uri", back))
	exists := func(id string) bool { _, err := b.db.GetOAuthClient(ctx, id); return err == nil }

	b.offset = 31 * 24 * time.Hour
	if err := b.svc.Maintain(ctx); err != nil {
		t.Fatal(err)
	}
	if !exists(used) || exists(idle) {
		t.Errorf("after 31 days: used kept = %t, idle kept = %t", exists(used), exists(idle))
	}
	b.ok(refresh(tok.Refresh, "client_id", used))
	// The client learns that it must register again.
	b.refused(refresh(tok.Refresh, "client_id", idle), 401, "invalid_client", "client whose registration is gone")

	// The bound only drops what nobody authorized, the oldest first.
	var ids []string
	for i := range 3 {
		b.offset += time.Second
		ids = append(ids, b.registered(fmt.Sprint("n", i), back))
	}
	extra := b.registered("extra", back)
	c, err := b.db.GetOAuthClient(ctx, extra)
	if err != nil {
		t.Fatal(err)
	}
	c.ID, c.CreatedAt = registeredPrefix+"last", c.CreatedAt.Add(time.Second)
	if err := b.db.CreateOAuthClient(ctx, *c, 2); err != nil {
		t.Fatal(err)
	}
	if !exists(used) || exists(ids[0]) || exists(ids[1]) || exists(ids[2]) || !exists(extra) || !exists(c.ID) {
		t.Error("the bound did not keep the authorized client and the two most recent ones")
	}
}

func TestDeniedClientLearnsIt(t *testing.T) {
	b := newOpenBench(t)
	const back = "https://app.example/cb"
	id := b.registered("App", back)
	to, err := b.svc.Deny(context.Background(), Actor{Username: "remy"}, b.request(params("client_id", id, "redirect_uri", back)))
	if u, _ := url.Parse(to); err != nil || u.Host != "app.example" || u.Query().Get("error") != "access_denied" {
		t.Errorf("answer: %q, %v", to, err)
	}
}
