package oauth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/auth"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/services/authn"
	"github.com/serversupervisor/server/internal/testutil"
)

const (
	claude     = "https://claude.ai/oauth/mcp-oauth-client-metadata"
	claudeCode = "https://claude.ai/oauth/claude-code-client-metadata"
	callback   = "https://claude.ai/api/mcp/auth_callback"
	verifier   = "a-verifier-of-at-least-forty-three-characters-long"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func answer(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
}

type notices struct {
	mu               sync.Mutex
	reused, expiring []string
}

func (n *notices) TokenReused(_ context.Context, user, _ string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.reused = append(n.reused, user)
}
func (n *notices) Expiring(_ context.Context, user, _ string, _ time.Time) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.expiring = append(n.expiring, user)
}

type bench struct {
	t      *testing.T
	db     *database.DB
	svc    *Service
	h      http.Handler
	notes  *notices
	secret string
	offset time.Duration
	// fetched lists the client documents requested.
	fetched []string
}

func newBench(t *testing.T) *bench {
	db, cfg := testutil.NewPostgresDBWithConfig(t)
	cfg.BaseURL = "https://ss.example.org"
	cfg.OAuthTokenKey = strings.Repeat("k", 32)
	cfg.MCPClientIDs = []string{claude, claudeCode}
	b := &bench{t: t, db: db, notes: &notices{}}
	b.svc = NewService(db, cfg, authn.NewService(db, cfg), b.notes)
	b.svc.now = func() time.Time { return time.Now().Add(b.offset) }
	b.svc.clients.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		b.fetched = append(b.fetched, r.URL.String())
		switch r.URL.String() {
		case claude:
			return answer(200, `{"client_id":"`+claude+`","client_name":"Claude","redirect_uris":["`+callback+`"],"grant_types":["authorization_code","refresh_token"],"token_endpoint_auth_method":"none"}`), nil
		case claudeCode:
			return answer(200, `{"client_id":"`+claudeCode+`","client_name":"Claude Code","redirect_uris":["http://localhost/callback","http://127.0.0.1/callback"],"grant_types":["authorization_code","refresh_token"],"token_endpoint_auth_method":"none"}`), nil
		}
		return answer(404, ""), nil
	})
	b.h = b.svc.Handler()

	b.secret = b.account("remy", models.RoleAdmin)
	b.allow("remy", true)
	return b
}

// account creates a user with a TOTP second factor and returns its secret.
func (b *bench) account(name, role string) string {
	b.t.Helper()
	ctx := context.Background()
	if err := b.db.CreateUser(ctx, name, "x", role); err != nil {
		b.t.Fatal(err)
	}
	u, err := b.db.GetUserByUsername(ctx, name)
	if err != nil {
		b.t.Fatal(err)
	}
	secret, _, _, err := auth.GenerateTOTPSecret(name)
	if err != nil {
		b.t.Fatal(err)
	}
	if err := b.db.SetUserTOTPSecret(ctx, u.ID, secret, "[]", true); err != nil {
		b.t.Fatal(err)
	}
	return secret
}

func (b *bench) allow(name string, allowed bool) {
	b.t.Helper()
	u, err := b.db.GetUserByUsername(context.Background(), name)
	if err != nil {
		b.t.Fatal(err)
	}
	if _, _, err := b.db.SetUserMCPAccess(context.Background(), u.ID, allowed); err != nil {
		b.t.Fatal(err)
	}
}

func challenge(v string) string {
	sum := sha256.Sum256([]byte(v))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// params are the parameters of a valid authorization request, changed by pairs;
// an empty value removes the parameter.
func params(pairs ...string) url.Values {
	v := url.Values{
		"response_type": {"code"}, "client_id": {claude}, "redirect_uri": {callback}, "scope": {ScopeInventory},
		"state": {"st&te"}, "resource": {"https://ss.example.org/mcp"},
		"code_challenge": {challenge(verifier)}, "code_challenge_method": {"S256"},
	}
	for i := 0; i < len(pairs); i += 2 {
		if pairs[i+1] == "" {
			v.Del(pairs[i])
		} else {
			v.Set(pairs[i], pairs[i+1])
		}
	}
	return v
}

func (b *bench) authorize(v url.Values) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	b.h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, AuthorizePath+"?"+v.Encode(), nil))
	return w
}

// request runs /oauth/authorize and returns the id given to the consent page.
func (b *bench) request(v url.Values) string {
	b.t.Helper()
	w := b.authorize(v)
	loc, err := url.Parse(w.Header().Get("Location"))
	if err != nil || w.Code != http.StatusFound || loc.Host != "ss.example.org" || loc.Path != ConsentPath {
		b.t.Fatalf("authorize: %d %q %s", w.Code, w.Header().Get("Location"), w.Body)
	}
	return loc.Query().Get("request")
}

func (b *bench) totp() Proof {
	b.t.Helper()
	code, err := totp.GenerateCode(b.secret, time.Now())
	if err != nil {
		b.t.Fatal(err)
	}
	return Proof{Code: code}
}

// code goes through the consent and returns the code sent to the client.
func (b *bench) code(v url.Values) string {
	b.t.Helper()
	to, err := b.svc.Approve(context.Background(), Actor{Username: "remy", IP: "192.0.2.1"}, b.request(v), Scopes(), b.totp())
	if err != nil {
		b.t.Fatalf("approve: %v", err)
	}
	u, err := url.Parse(to)
	if err != nil {
		b.t.Fatal(err)
	}
	q := u.Query()
	if !strings.HasPrefix(to, v.Get("redirect_uri")+"?") || q.Get("state") != "st&te" || q.Get("iss") != "https://ss.example.org" {
		b.t.Fatalf("answer to the client: %s", to)
	}
	return q.Get("code")
}

type tokens struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Type    string `json:"token_type"`
	Scope   string `json:"scope"`
	Expires int    `json:"expires_in"`
	IDToken string `json:"id_token"`
	Error   string `json:"error"`
}

func (b *bench) post(form url.Values) (int, tokens) {
	r := httptest.NewRequest(http.MethodPost, TokenPath, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	b.h.ServeHTTP(w, r)
	var out tokens
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		b.t.Errorf("token answer: %d %q", w.Code, w.Body)
	}
	return w.Code, out
}

func exchange(code string, pairs ...string) url.Values {
	v := url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "client_id": {claude}, "redirect_uri": {callback},
		"code_verifier": {verifier}, "resource": {"https://ss.example.org/mcp"},
	}
	for i := 0; i < len(pairs); i += 2 {
		v.Set(pairs[i], pairs[i+1])
	}
	return v
}

func refresh(token string, pairs ...string) url.Values {
	v := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {token}, "client_id": {claude}}
	for i := 0; i < len(pairs); i += 2 {
		v.Set(pairs[i], pairs[i+1])
	}
	return v
}

func (b *bench) ok(form url.Values) tokens {
	b.t.Helper()
	status, out := b.post(form)
	if status != 200 || out.Access == "" || out.Refresh == "" {
		b.t.Fatalf("token: %d %+v", status, out)
	}
	return out
}

func (b *bench) refused(form url.Values, wantStatus int, want, what string) {
	b.t.Helper()
	if status, out := b.post(form); status != wantStatus || out.Error != want || out.Access != "" {
		b.t.Errorf("%s: %d %+v, want %d %s", what, status, out, wantStatus, want)
	}
}

func (b *bench) opens(token string, want bool, what string) {
	b.t.Helper()
	_, err := b.svc.Authenticate(context.Background(), token, "192.0.2.9")
	if (err == nil) != want {
		b.t.Errorf("%s: err = %v, want open = %t", what, err, want)
	}
}

func TestOAuth_FullFlowAndRotation(t *testing.T) {
	b := newBench(t)
	first := b.ok(exchange(b.code(params("scope", "openid inventory:read offline_access"))))
	if first.Type != "Bearer" || first.Expires != 900 || first.IDToken != "" || !strings.Contains(first.Scope, ScopeInventory) || strings.Contains(first.Scope, "openid") {
		t.Errorf("token answer: %+v", first)
	}
	p, err := b.svc.Authenticate(context.Background(), first.Access, "192.0.2.9")
	if err != nil || p.Username != "remy" || !p.AllHosts {
		t.Fatalf("principal: %+v, %v", p, err)
	}

	// Nothing usable is stored: neither a secret nor its plain hash.
	var dump string
	if err := b.db.QueryRow(context.Background(), `SELECT (SELECT string_agg(r::text, '') FROM oauth_auth_requests r) ||
		(SELECT string_agg(r::text, '') FROM oauth_refresh_tokens r) || (SELECT string_agg(r::text, '') FROM oauth_access_tokens r) ||
		(SELECT string_agg(r::text, '') FROM audit_logs r)`).Scan(&dump); err != nil {
		t.Fatal(err)
	}
	for _, tok := range []string{first.Access, first.Refresh} {
		sum := sha256.Sum256([]byte(tok))
		if strings.Contains(dump, tok[13:]) || strings.Contains(dump, hex.EncodeToString(sum[:])) {
			t.Error("a token can be read back from the database")
		}
	}

	second := b.ok(refresh(first.Refresh))
	b.opens(first.Access, true, "access token issued before the refresh")
	b.opens(second.Access, true, "new access token")

	// The weekly task: six Mondays, each refreshing once.
	last := second
	for range 6 {
		b.offset += 7 * 24 * time.Hour
		last = b.ok(refresh(last.Refresh))
	}
	b.opens(second.Access, false, "expired access token")
	b.opens(last.Access, true, "access token of the last week")

	// The key is replaced: tokens stay valid while the previous one is accepted.
	b.svc.cfg.OAuthTokenKeyPrevious, b.svc.cfg.OAuthTokenKey = b.svc.cfg.OAuthTokenKey, strings.Repeat("n", 32)
	last = b.ok(refresh(last.Refresh))
	b.svc.cfg.OAuthTokenKeyPrevious = ""
	b.opens(last.Access, true, "token issued with the new key")
	b.opens(second.Access, false, "token issued with the dropped key")

	// Unused for longer than 45 days.
	b.offset += 46 * 24 * time.Hour
	b.refused(refresh(last.Refresh), 400, "invalid_grant", "idle refresh token")
}

func TestOAuth_GrantEndsAfterAYear(t *testing.T) {
	b := newBench(t)
	tok := b.ok(exchange(b.code(params())))
	for range 11 {
		b.offset += 30 * 24 * time.Hour
		tok = b.ok(refresh(tok.Refresh))
	}
	b.offset += 10 * 24 * time.Hour
	for range 2 { // the second run must not repeat the notice
		if err := b.svc.Maintain(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if len(b.notes.expiring) != 1 || b.notes.expiring[0] != "remy" {
		t.Errorf("notices before the end: %v, want one for remy", b.notes.expiring)
	}
	tok = b.ok(refresh(tok.Refresh))
	b.offset += 30 * 24 * time.Hour
	b.refused(refresh(tok.Refresh), 400, "invalid_grant", "refresh after twelve months")
}

func TestOAuth_AuthorizeRefusals(t *testing.T) {
	b := newBench(t)

	// Shown to the user, never redirected.
	for what, v := range map[string]url.Values{
		"unlisted client":          params("client_id", "https://evil.example/client"),
		"no client":                params("client_id", ""),
		"other redirect":           params("redirect_uri", "https://claude.ai/api/mcp/auth_callback/"),
		"other host":               params("redirect_uri", "https://evil.example/api/mcp/auth_callback"),
		"redirect with a query":    params("redirect_uri", callback+"?x=1"),
		"no redirect":              params("redirect_uri", ""),
		"loopback for claude.ai":   params("redirect_uri", "http://localhost:1234/callback"),
		"code: other path":         params("client_id", claudeCode, "redirect_uri", "http://localhost:1234/other"),
		"code: https":              params("client_id", claudeCode, "redirect_uri", "https://localhost:1234/callback"),
		"code: other loopback":     params("client_id", claudeCode, "redirect_uri", "http://127.0.0.2:1234/callback"),
		"code: user info":          params("client_id", claudeCode, "redirect_uri", "http://localhost:1234@evil.example/callback"),
		"code: hidden user info":   params("client_id", claudeCode, "redirect_uri", "http://x@localhost:1234/callback"),
		"code: fragment":           params("client_id", claudeCode, "redirect_uri", "http://localhost:1234/callback#x"),
		"code: subdomain":          params("client_id", claudeCode, "redirect_uri", "http://localhost.evil.example/callback"),
		"parameter given twice":    {"client_id": {claude, claudeCode}},
		"redirect_uri given twice": {"client_id": {claude}, "redirect_uri": {callback, "https://evil.example"}},
	} {
		w := b.authorize(v)
		if w.Code < 400 || w.Header().Get("Location") != "" {
			t.Errorf("%s: %d, Location %q, want an error page", what, w.Code, w.Header().Get("Location"))
		}
	}

	// Sent back to the client.
	for what, tc := range map[string]struct {
		v    url.Values
		want string
	}{
		"no PKCE":            {params("code_challenge", "", "code_challenge_method", ""), "invalid_request"},
		"plain PKCE":         {params("code_challenge_method", "plain"), "invalid_request"},
		"PKCE, no method":    {params("code_challenge_method", ""), "invalid_request"},
		"malformed PKCE":     {params("code_challenge", "short"), "invalid_request"},
		"other resource":     {params("resource", "https://ss.example.org/api"), "invalid_target"},
		"other scope":        {params("scope", "admin"), "invalid_"},
		"implicit":           {params("response_type", "token"), "un"},
		"silent":             {params("prompt", "none"), "interaction_required"},
		"request object":     {params("request", "eyJ"), "request_not_supported"},
		"fragment for query": {params("response_mode", "fragment"), "invalid_request"},
	} {
		w := b.authorize(tc.v)
		loc, _ := url.Parse(w.Header().Get("Location"))
		got := loc.Query()
		if loc.Fragment != "" {
			got, _ = url.ParseQuery(loc.EscapedFragment())
		}
		if loc.Host != "claude.ai" || !strings.HasPrefix(got.Get("error"), tc.want) || got.Get("code") != "" ||
			got.Get("iss") != "https://ss.example.org" || got.Get("state") != "st&te" {
			t.Errorf("%s: %d %s, want error %s", what, w.Code, w.Header().Get("Location"), tc.want)
		}
	}

	for _, uri := range []string{"http://localhost:54321/callback", "http://127.0.0.1:3118/callback", "http://localhost/callback"} {
		b.request(params("client_id", claudeCode, "redirect_uri", uri))
	}
	b.request(params("scope", ""))
	b.request(params("resource", "")) // the only audience there is
}

func TestOAuth_Consent(t *testing.T) {
	b := newBench(t)
	ctx := context.Background()
	status := func(err error) int { return apperr.From(err).HTTPStatus }
	remy := Actor{Username: "remy", IP: "192.0.2.1"}

	id := b.request(params("client_id", claudeCode, "redirect_uri", "http://localhost:4000/callback"))
	view, err := b.svc.Request(ctx, "remy", id)
	if err != nil || view.ClientName != "Claude Code" || view.RedirectHost != "localhost:4000" || !view.Loopback ||
		view.Scope != ScopeInventory || !view.Allowed || !view.AllHosts || !view.MFA.TOTP {
		t.Errorf("consent page: %+v, %v", view, err)
	}

	if _, err := b.svc.Approve(ctx, remy, id, Scopes(), Proof{Code: "000000"}); status(err) != 400 {
		t.Errorf("wrong code: %v, want 400", err)
	}
	if _, err := b.svc.Approve(ctx, remy, id, Scopes(), Proof{}); status(err) != 400 {
		t.Errorf("no code: %v, want 400", err)
	}

	// An admin without the right, then an account without a second factor.
	b.account("other", models.RoleAdmin)
	if _, err := b.svc.Approve(ctx, Actor{Username: "other"}, id, Scopes(), b.totp()); status(err) != 403 {
		t.Errorf("admin without the right: %v, want 403", err)
	}
	if err := b.db.CreateUser(ctx, "nomfa", "x", models.RoleViewer); err != nil {
		t.Fatal(err)
	}
	b.allow("nomfa", true)
	if _, err := b.svc.Approve(ctx, Actor{Username: "nomfa"}, id, Scopes(), b.totp()); status(err) != 403 {
		t.Errorf("no second factor: %v, want 403", err)
	}

	to, err := b.svc.Deny(ctx, remy, id)
	if u, _ := url.Parse(to); err != nil || u.Query().Get("error") != "access_denied" || u.Query().Get("state") != "st&te" || u.Query().Get("iss") == "" {
		t.Errorf("refusal sent to the client: %q, %v", to, err)
	}
	if _, err := b.svc.Approve(ctx, remy, id, Scopes(), b.totp()); status(err) != 404 {
		t.Errorf("approving a refused request: %v, want 404", err)
	}

	late := b.request(params())
	b.offset = 11 * time.Minute
	if _, err := b.svc.Approve(ctx, remy, late, Scopes(), b.totp()); status(err) != 404 {
		t.Errorf("approving after ten minutes: %v, want 404", err)
	}
}

// The account gives less than what is asked, never more.
func TestOAuth_ConsentGivesPartOfTheRights(t *testing.T) {
	b := newBench(t)
	ctx := context.Background()
	remy := Actor{Username: "remy", IP: "192.0.2.1"}

	// A client that names no scope asks for every one.
	view, err := b.svc.Request(ctx, "remy", b.request(params("scope", "")))
	if err != nil || view.Scope != strings.Join(Scopes(), " ") {
		t.Errorf("no scope named: %+v, %v", view, err)
	}

	v := params("scope", "alerts:read inventory:read offline_access admin")
	id := b.request(v)
	for _, accepted := range [][]string{nil, {}, {ScopeUPS}, {scopeOffline}} {
		if _, err := b.svc.Approve(ctx, remy, id, accepted, b.totp()); apperr.From(err).HTTPStatus != 400 {
			t.Errorf("accepting %v: %v, want 400", accepted, err)
		}
	}
	// ups:read was not asked for: accepting it gives nothing.
	to, err := b.svc.Approve(ctx, remy, id, []string{ScopeAlerts, ScopeUPS}, b.totp())
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(to)
	got := b.ok(exchange(u.Query().Get("code")))
	if got.Scope != "alerts:read offline_access" {
		t.Errorf("scope told to the client: %q", got.Scope)
	}
	p, err := b.svc.Authenticate(ctx, got.Access, "192.0.2.1")
	if err != nil || len(p.Scopes) != 1 || p.Scopes[0] != ScopeAlerts {
		t.Errorf("rights of the token: %+v, %v", p, err)
	}
	// A right not held is left out of the answer; an unknown one is an error.
	b.refused(refresh(got.Refresh, "scope", "admin"), 400, "invalid_scope", "refresh with an unknown scope")
	if next := b.ok(refresh(got.Refresh, "scope", "alerts:read inventory:read offline_access")); next.Scope != "alerts:read offline_access" {
		t.Errorf("refresh asking for a refused right: %q", next.Scope)
	}
}

func TestOAuth_ConsentLimitsAttempts(t *testing.T) {
	b := newBench(t)
	id := b.request(params())
	by := Actor{Username: "remy", IP: "192.0.2.1"}
	for range 5 {
		_, _ = b.svc.Approve(context.Background(), by, id, Scopes(), Proof{Code: "000000"})
	}
	if _, err := b.svc.Approve(context.Background(), by, id, Scopes(), b.totp()); apperr.From(err).HTTPStatus != 429 {
		t.Errorf("right code after five wrong ones: %v, want 429", err)
	}
}

func TestOAuth_CodeRefusals(t *testing.T) {
	b := newBench(t)

	for what, pairs := range map[string][]string{
		"wrong verifier": {"code_verifier", strings.Repeat("x", 50)},
		"no verifier":    {"code_verifier", ""},
		"other redirect": {"redirect_uri", "https://claude.ai/other"},
		"other client":   {"client_id", claudeCode},
	} {
		code := b.code(params())
		b.refused(exchange(code, pairs...), 400, "invalid_grant", what)
		b.refused(exchange(code), 400, "invalid_grant", what+", then the right request")
	}
	b.refused(exchange(b.code(params()), "resource", "https://other.example/mcp"), 400, "invalid_target", "other resource")
	b.refused(exchange(b.code(params()), "client_id", "https://evil.example/c"), 401, "invalid_client", "unlisted client")
	b.refused(exchange(b.code(params()), "client_secret", "x"), 401, "invalid_client", "client with a secret")
	b.refused(exchange("not-a-code"), 400, "invalid_grant", "malformed code")

	late := b.code(params())
	b.offset += 61 * time.Second
	b.refused(exchange(late), 400, "invalid_grant", "code after a minute")
	b.offset = 0

	// A replayed code closes what its first use opened.
	code := b.code(params())
	tok := b.ok(exchange(code))
	b.refused(exchange(code), 400, "invalid_grant", "replayed code")
	b.opens(tok.Access, false, "access token after a replay")
	b.refused(refresh(tok.Refresh), 400, "invalid_grant", "refresh token after a replay")
	if len(b.notes.reused) != 1 {
		t.Errorf("notices after a replay: %v, want one", b.notes.reused)
	}
}

func TestOAuth_SimultaneousExchanges(t *testing.T) {
	b := newBench(t)
	form := exchange(b.code(params()))
	var wg sync.WaitGroup
	statuses := make([]int, 8)
	for i := range statuses {
		wg.Go(func() { statuses[i], _ = b.post(form) })
	}
	wg.Wait()
	issued := 0
	for _, s := range statuses {
		if s == 200 {
			issued++
		}
	}
	if issued != 1 {
		t.Errorf("%d exchanges of the same code succeeded, want 1: %v", issued, statuses)
	}
	if len(b.notes.reused) != 1 {
		t.Errorf("%d notices for one replayed code, want 1", len(b.notes.reused))
	}
}

func TestOAuth_RefreshReuse(t *testing.T) {
	b := newBench(t)

	// The answer was lost: the client asks again within 30 seconds.
	first := b.ok(exchange(b.code(params())))
	lost := b.ok(refresh(first.Refresh))
	b.offset += 20 * time.Second
	retry := b.ok(refresh(first.Refresh))
	next := b.ok(refresh(retry.Refresh))

	// The successor has served: the old token is now a stolen one.
	b.refused(refresh(first.Refresh), 400, "invalid_grant", "reuse after the successor served")
	for what, tok := range map[string]string{"lost": lost.Access, "retry": retry.Access, "next": next.Access} {
		b.opens(tok, false, what+" access token after a reuse")
	}
	b.refused(refresh(next.Refresh), 400, "invalid_grant", "current refresh token after a reuse")
	if len(b.notes.reused) != 1 {
		t.Errorf("notices: %v, want one", b.notes.reused)
	}

	// Same thing past the tolerance, successor unused.
	first = b.ok(exchange(b.code(params())))
	second := b.ok(refresh(first.Refresh))
	b.offset += 31 * time.Second
	b.refused(refresh(first.Refresh), 400, "invalid_grant", "reuse after 30 seconds")
	b.opens(second.Access, false, "access token after a late reuse")

	third := b.ok(exchange(b.code(params())))
	b.refused(refresh(third.Refresh, "client_id", claudeCode), 400, "invalid_grant", "refresh by another client")
	b.refused(refresh(third.Refresh, "resource", "https://other.example"), 400, "invalid_target", "refresh for another resource")
	b.refused(refresh(third.Refresh, "scope", "inventory:write"), 400, "invalid_scope", "refresh with a wider scope")
	b.ok(refresh(third.Refresh))
}

func TestOAuth_TokenEndpointIsStrict(t *testing.T) {
	b := newBench(t)
	form := exchange(b.code(params())).Encode()
	for what, r := range map[string]*http.Request{
		"GET":             httptest.NewRequest(http.MethodGet, TokenPath+"?"+form, nil),
		"query":           httptest.NewRequest(http.MethodPost, TokenPath+"?"+form, nil),
		"JSON":            httptest.NewRequest(http.MethodPost, TokenPath, strings.NewReader(`{}`)),
		"repeated":        httptest.NewRequest(http.MethodPost, TokenPath, strings.NewReader(form+"&code=x")),
		"password grant":  httptest.NewRequest(http.MethodPost, TokenPath, strings.NewReader("grant_type=password&username=remy&password=x")),
		"machine grant":   httptest.NewRequest(http.MethodPost, TokenPath, strings.NewReader("grant_type=client_credentials&client_id="+url.QueryEscape(claude))),
		"assertion grant": httptest.NewRequest(http.MethodPost, TokenPath, strings.NewReader("grant_type=urn:ietf:params:oauth:grant-type:jwt-bearer&assertion=x")),
	} {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if what == "JSON" {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		b.h.ServeHTTP(w, r)
		if w.Code < 400 || w.Code >= 600 || strings.Contains(w.Body.String(), "access_token") || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %s", what, w.Code, w.Body)
		}
	}
	b.ok(exchange(b.code(params())))
}

func TestOAuth_AccessTokenRefusals(t *testing.T) {
	b := newBench(t)
	ctx := context.Background()
	tok := b.ok(exchange(b.code(params())))
	b.opens(tok.Access, true, "valid token")

	b.opens("", false, "no token")
	b.opens(tok.Refresh, false, "refresh token")
	last := "A"
	if strings.HasSuffix(tok.Access, last) {
		last = "B"
	}
	b.opens(tok.Access[:len(tok.Access)-1]+last, false, "altered token")
	b.opens("ssi_"+tok.Access[4:], false, "agent token")
	b.opens("ssk_"+tok.Access[4:], false, "API key")
	b.opens("eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJyZW15In0.x", false, "web session")

	b.svc.cfg.BaseURL = "https://moved.example.org"
	b.opens(tok.Access, false, "token for another audience")
	b.svc.cfg.BaseURL = "https://ss.example.org"

	testutil.MustQuery(t, b.db, `UPDATE oauth_grants SET scope = 'offline_access'`)
	if _, err := b.svc.Authenticate(ctx, tok.Access, ""); err != ErrInsufficientScope {
		t.Errorf("token without the scope: %v, want ErrInsufficientScope", err)
	}
	testutil.MustQuery(t, b.db, `UPDATE oauth_grants SET scope = 'inventory:read'`)

	b.offset = 16 * time.Minute
	b.opens(tok.Access, false, "expired token")
	b.offset = 0

	access, err := b.svc.Access(ctx, "remy", false)
	if err != nil || len(access.Grants) != 1 || access.Grants[0].RedirectHost != "claude.ai" || access.Grants[0].LastUsedIP != "192.0.2.9" {
		t.Fatalf("list of accesses: %+v, %v", access, err)
	}
	b.account("other", models.RoleViewer)
	if a, err := b.svc.Access(ctx, "other", false); err != nil || len(a.Grants) != 0 {
		t.Errorf("another account sees the access: %+v, %v", a, err)
	}
	if err := b.svc.Revoke(ctx, Actor{Username: "other"}, false, access.Grants[0].ID); apperr.From(err).HTTPStatus != 404 {
		t.Errorf("another account revokes the access: %v, want 404", err)
	}
	if err := b.svc.Revoke(ctx, Actor{Username: "remy"}, false, access.Grants[0].ID); err != nil {
		t.Fatal(err)
	}
	b.opens(tok.Access, false, "revoked token")
	b.refused(refresh(tok.Refresh), 400, "invalid_grant", "refresh after a revocation")
}

func TestOAuth_AccessFollowsTheAccount(t *testing.T) {
	b := newBench(t)
	ctx := context.Background()

	// Removing the right also voids a code not exchanged yet.
	tok, code := b.ok(exchange(b.code(params()))), b.code(params())
	b.allow("remy", false)
	b.allow("remy", true)
	b.opens(tok.Access, false, "token after the right was removed and given back")
	b.refused(refresh(tok.Refresh), 400, "invalid_grant", "refresh after the right was removed")
	b.refused(exchange(code), 400, "invalid_grant", "code after the right was removed")

	tok = b.ok(exchange(b.code(params())))
	if n, err := b.db.RevokeOAuthGrantsForUser(ctx, "remy", database.OAuthRevokedPasswordChange); err != nil || n != 1 {
		t.Fatalf("revoked %d, %v; want 1", n, err)
	}
	b.opens(tok.Access, false, "token after a password change")

	tok = b.ok(exchange(b.code(params())))
	u, err := b.db.GetUserByUsername(ctx, "remy")
	if err != nil {
		t.Fatal(err)
	}
	if err := b.db.DeleteUser(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	b.opens(tok.Access, false, "token of a deleted account")
}

func TestOAuth_CleanKeepsWhatIsAlive(t *testing.T) {
	b := newBench(t)
	tok := b.ok(exchange(b.code(params())))
	b.offset = 44 * 24 * time.Hour
	if err := b.svc.Maintain(context.Background()); err != nil {
		t.Fatal(err)
	}
	b.ok(refresh(tok.Refresh))
	var left int
	if err := b.db.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM oauth_auth_requests) + (SELECT count(*) FROM oauth_access_tokens)`).Scan(&left); err != nil || left != 1 {
		t.Errorf("%d rows left, %v; want only the new access token", left, err)
	}
	b.offset += 420 * 24 * time.Hour
	if err := b.svc.Maintain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := b.db.QueryRow(context.Background(), `SELECT count(*) FROM oauth_grants`).Scan(&left); err != nil || left != 0 {
		t.Errorf("%d authorizations left, %v; want 0", left, err)
	}
}
