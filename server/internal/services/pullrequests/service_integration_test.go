package pullrequests

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/serversupervisor/server/internal/gitprovider"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/testutil"
)

const (
	userToken    = "ghp_user-token"
	appToken     = "ghs_installation-token"
	appID        = 4242
	installation = 77
)

// fakeGitHub answers for one repository, octo/app, and one GitHub App.
type fakeGitHub struct {
	*httptest.Server
	mu  sync.Mutex
	key *rsa.PrivateKey
	pem string

	private bool
	pulls   []map[string]any
	// broken answers every read of the pull requests with this status.
	broken      int
	graphErrors []map[string]any
	prState     map[string]any
	alertStatus int
	alertBody   string
	limited     bool
	requests    []string
}

func newFakeGitHub(t *testing.T) *fakeGitHub {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeGitHub{
		key:         key,
		pem:         string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})),
		alertStatus: http.StatusOK,
		alertBody: `[{"number":3,"created_at":"2026-12-01T00:00:00Z",
			"dependency":{"package":{"ecosystem":"npm","name":"vite"},"manifest_path":"package.json","scope":"development"},
			"security_advisory":{"summary":"Path traversal","identifiers":[{"value":"CVE-2026-1"}]},
			"security_vulnerability":{"severity":"high","vulnerable_version_range":"< 8.4.2","first_patched_version":{"identifier":"8.4.2"}}}]`,
	}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeGitHub) pull(number int, sha string) map[string]any {
	commit := map[string]any{"message": "Bumps x\n\n---\nupdated-dependencies:\n- dependency-name: vite\n  dependency-version: 8.4.2\n  dependency-type: direct:development\n...\n"}
	return map[string]any{
		"number": number, "title": "Bump vite from 8.3.4 to 8.4.2", "body": "Bumps [vite](https://example.com) from 8.3.4 to 8.4.2.",
		"isDraft": false, "mergeable": "MERGEABLE", "createdAt": "2026-12-01T00:00:00Z", "updatedAt": "2026-12-02T00:00:00Z",
		"baseRefName": "main", "headRefName": "dependabot/npm_and_yarn/vite-8.4.2", "headRefOid": sha,
		"author":      map[string]any{"login": "dependabot", "__typename": "Bot"},
		"firstCommit": map[string]any{"nodes": []any{map[string]any{"commit": commit}}},
		"lastCommit": map[string]any{"nodes": []any{map[string]any{"commit": map[string]any{
			"statusCheckRollup": map[string]any{"state": "SUCCESS"}}}}},
	}
}

func (f *fakeGitHub) appJWT(r *http.Request) bool {
	raw := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	token, err := jwt.Parse(raw, func(*jwt.Token) (any, error) { return &f.key.PublicKey, nil }, jwt.WithValidMethods([]string{"RS256"}))
	if err != nil {
		return false
	}
	issuer, _ := token.Claims.GetIssuer()
	return issuer == "4242"
}

func (f *fakeGitHub) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	reply := func(status int, body any) {
		w.WriteHeader(status)
		if s, ok := body.(string); ok {
			_, _ = w.Write([]byte(s))
			return
		}
		_ = json.NewEncoder(w).Encode(body)
	}
	message := func(status int, m string) { reply(status, map[string]string{"message": m}) }
	auth := r.Header.Get("Authorization")
	repo := map[string]any{"name": "app", "private": f.private, "owner": map[string]any{"login": "octo"}}

	switch r.URL.Path {
	case "/app-manifests/good-code/conversions":
		reply(201, map[string]any{"id": appID, "slug": "ss-test", "pem": f.pem, "webhook_secret": "hook",
			"owner": map[string]any{"login": "octo"}})
		return
	case "/app/installations/77", "/app/installations/77/access_tokens", "/app/installations", "/app/installations/99":
		switch {
		case !f.appJWT(r):
			message(401, "Bad credentials")
		case r.URL.Path == "/app/installations/99":
			message(404, "Not Found")
		case r.URL.Path == "/app/installations/77":
			reply(200, map[string]any{"id": installation, "app_id": appID})
		case r.URL.Path == "/app/installations":
			reply(200, []any{map[string]any{"id": installation, "app_id": appID}})
		default:
			reply(201, map[string]any{"token": appToken})
		}
		return
	}
	if auth != "Bearer "+userToken && auth != "Bearer "+appToken {
		if auth != "" {
			message(401, "Bad credentials")
			return
		}
		if f.private {
			message(404, "Not Found")
			return
		}
	}
	if f.limited {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", "4000000000")
		message(403, "API rate limit exceeded")
		return
	}
	switch r.URL.Path {
	case "/user":
		reply(200, map[string]any{"login": "octocat"})
	case "/user/repos":
		reply(200, []any{repo})
	case "/installation/repositories":
		reply(200, map[string]any{"total_count": 1, "repositories": []any{repo}})
	case "/repos/octo/app":
		reply(200, repo)
	case "/graphql":
		if f.broken != 0 {
			message(f.broken, "boom")
			return
		}
		reply(200, map[string]any{"errors": f.graphErrors, "data": map[string]any{"repository": map[string]any{
			"pullRequests": map[string]any{"pageInfo": map[string]any{"hasNextPage": false}, "nodes": f.pulls}}}})
	case "/repos/octo/app/pulls/7":
		reply(200, f.prState)
	case "/repos/octo/app/dependabot/alerts":
		reply(f.alertStatus, f.alertBody)
	default:
		message(404, "Not Found")
	}
}

func (f *fakeGitHub) set(change func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change()
}

func newService(t *testing.T) (*Service, *fakeGitHub) {
	t.Helper()
	db, cfg := testutil.NewPostgresDBWithConfig(t)
	cfg.BaseURL, cfg.DemoMode = "https://ss.example.com", false
	f := newFakeGitHub(t)
	return NewService(db, gitprovider.NewGitHubAt(f.URL, nil), cfg), f
}

// idle waits for the reads started in the background.
func idle(t *testing.T, s *Service) {
	t.Helper()
	for range 500 {
		s.mu.Lock()
		busy := s.refreshing
		s.mu.Unlock()
		if !busy {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("refresh did not end")
}

var (
	admin = Actor{Username: "alice"}
	ctx   = context.Background()
)

func overview(t *testing.T, s *Service) *models.GitOverview {
	t.Helper()
	o, err := s.Overview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func noSecret(t *testing.T, f *fakeGitHub, values ...any) {
	t.Helper()
	for _, v := range values {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{userToken, appToken, "PRIVATE KEY", f.pem[40:80], "hook"} {
			if strings.Contains(string(raw), secret) {
				t.Errorf("secret %q in %s", secret, raw)
			}
		}
	}
}

func startState(t *testing.T, s *Service, actor Actor) string {
	t.Helper()
	start, err := s.StartConnection(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(start.ActionURL)
	if err != nil || u.Host != "github.com" || u.Path != "/settings/apps/new" {
		t.Fatalf("action %q", start.ActionURL)
	}
	var m struct {
		Public      bool              `json:"public"`
		RedirectURL string            `json:"redirect_url"`
		Permissions map[string]string `json:"default_permissions"`
		Hook        any               `json:"hook_attributes"`
	}
	if err := json.Unmarshal([]byte(start.Manifest), &m); err != nil {
		t.Fatal(err)
	}
	if m.Public || m.Hook != nil || m.RedirectURL != "https://ss.example.com/pull-requests" {
		t.Errorf("manifest %s", start.Manifest)
	}
	for name, level := range m.Permissions {
		if level != "read" {
			t.Errorf("permission %s=%s", name, level)
		}
	}
	return u.Query().Get("state")
}

func TestManifestState(t *testing.T) {
	s, f := newService(t)
	convert := func(actor Actor, state string) error {
		_, err := s.CompleteConnection(ctx, actor, models.GitConversionRequest{Code: "good-code", State: state})
		return err
	}
	bob := Actor{Username: "bob"}

	state := startState(t, s, admin)
	if convert(bob, state) == nil {
		t.Error("another account used the state")
	}
	if convert(admin, "unknown") == nil {
		t.Error("unknown state accepted")
	}
	s.now = func() time.Time { return time.Now().Add(stateTTL + time.Second) }
	if convert(admin, state) == nil {
		t.Error("expired state accepted")
	}
	s.now = time.Now
	if len(f.requests) != 0 {
		t.Errorf("a refused state reached GitHub: %v", f.requests)
	}

	state = startState(t, s, admin)
	if err := convert(admin, state); err != nil {
		t.Fatal(err)
	}
	if convert(admin, state) == nil {
		t.Error("state used twice")
	}
	o := overview(t, s)
	if len(o.Accounts) != 1 || o.Accounts[0].Installed {
		t.Fatalf("accounts %+v", o.Accounts)
	}
	noSecret(t, f, o)

	// The installation number comes from the address: GitHub has the last word.
	if _, err := s.CompleteInstallation(ctx, admin, 99); err == nil {
		t.Error("forged installation accepted")
	}
	if overview(t, s).Accounts[0].Installed {
		t.Error("forged installation recorded")
	}
	if _, err := s.CompleteInstallation(ctx, admin, installation); err != nil {
		t.Fatal(err)
	}
	account := overview(t, s).Accounts[0]
	if !account.Installed {
		t.Fatal("not installed")
	}
	options, err := s.Repositories(ctx, account.ID)
	if err != nil || len(options) != 1 || options[0].Tracked || !options[0].ClaudeVisible {
		t.Fatalf("options %+v %v", options, err)
	}
	noSecret(t, f, options)
}

// trackWithToken tracks octo/app with a new token and returns the repository.
func trackWithToken(t *testing.T, s *Service) models.GitRepository {
	t.Helper()
	if err := s.AddRepository(ctx, admin, models.GitRepositoryAdd{URL: "https://github.com/octo/app", Token: userToken}); err != nil {
		t.Fatal(err)
	}
	idle(t, s)
	return overview(t, s).Repositories[0]
}

func pulls(t *testing.T, s *Service) []models.GitPullRequest {
	t.Helper()
	out, err := s.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestReadKeepsWhatItKnowsWhenGitHubFails(t *testing.T) {
	s, f := newService(t)
	f.private = true
	f.pulls = []map[string]any{f.pull(7, "aaa")}
	repo := trackWithToken(t, s)

	if repo.ClaudeVisible || !repo.Private || repo.AlertsState != models.GitAlertsActive || repo.LastErrorReason != "" {
		t.Fatalf("repository %+v", repo)
	}
	list := pulls(t, s)
	if len(list) != 1 || list[0].CIState != "success" || list[0].HTMLURL != "https://github.com/octo/app/pull/7" ||
		len(list[0].Updates) != 1 || list[0].Updates[0].Scope != "development" || list[0].UpdatesRead != models.GitUpdatesRead {
		t.Fatalf("pulls %+v", list)
	}
	detail, err := s.Get(ctx, list[0].ID)
	if err != nil || len(detail.Alerts) != 1 || detail.Alerts[0].FixedVersion != "8.4.2" || detail.Body == "" {
		t.Fatalf("detail %+v %v", detail, err)
	}
	noSecret(t, f, overview(t, s), list, detail)

	// Neither a failure nor a partial answer closes a pull request.
	for name, breakIt := range map[string]func(){
		"server error": func() { f.broken = 500 },
		"partial data": func() {
			f.broken, f.pulls = 0, []map[string]any{}
			f.graphErrors = []map[string]any{{"message": "timeout", "path": []any{"repository", "pullRequests"}}}
		},
	} {
		f.set(breakIt)
		s.Poll(ctx)
		if got := pulls(t, s); len(got) != 1 {
			t.Fatalf("%s: pulls %+v", name, got)
		}
		if got := overview(t, s).Repositories[0].LastErrorReason; got != models.GitReasonUnreachable {
			t.Errorf("%s: reason %q", name, got)
		}
	}

	// A refused alert list keeps the alerts read before.
	f.set(func() {
		f.graphErrors, f.pulls = nil, []map[string]any{f.pull(7, "aaa")}
		f.alertStatus, f.alertBody = 403, `{"message":"Resource not accessible by personal access token"}`
	})
	s.Poll(ctx)
	detail, err = s.Get(ctx, list[0].ID)
	if err != nil || len(detail.Alerts) != 1 || overview(t, s).Repositories[0].AlertsState != models.GitAlertsRefused {
		t.Fatalf("refused alerts %+v %v", detail, err)
	}
	f.set(func() { f.alertBody = `{"message":"Dependabot alerts are disabled for this repository."}` })
	s.Poll(ctx)
	detail, err = s.Get(ctx, list[0].ID)
	if err != nil || len(detail.Alerts) != 0 || overview(t, s).Repositories[0].AlertsState != models.GitAlertsDisabled {
		t.Fatalf("disabled alerts %+v %v", detail, err)
	}

	// Gone from a complete list: merged, according to GitHub.
	f.set(func() {
		f.pulls = []map[string]any{}
		f.prState = map[string]any{"state": "closed", "merged": true, "closed_at": "2026-12-20T00:00:00Z"}
	})
	s.Poll(ctx)
	if got := pulls(t, s); len(got) != 0 {
		t.Fatalf("still listed: %+v", got)
	}
	// Closed more than 90 days before "now", it is forgotten.
	s.now = func() time.Time { return time.Date(2027, 6, 1, 0, 0, 0, 0, time.UTC) }
	s.Poll(ctx)
	if _, err := s.Get(ctx, list[0].ID); err == nil {
		t.Error("not purged")
	}
}

func TestReadStopsOnBadTokenAndRateLimit(t *testing.T) {
	s, f := newService(t)
	f.pulls = []map[string]any{f.pull(7, "aaa")}
	trackWithToken(t, s)

	f.set(func() { f.limited = true })
	s.Poll(ctx)
	sent := len(f.requests)
	s.Poll(ctx)
	if len(f.requests) != sent {
		t.Errorf("asked GitHub again during the rate limit: %v", f.requests[sent:])
	}
	o := overview(t, s)
	if o.Accounts[0].LastErrorReason != models.GitReasonRateLimited || len(pulls(t, s)) != 1 {
		t.Fatalf("rate limit: %+v", o.Accounts[0])
	}

	// A replaced token clears the error and the wait.
	f.set(func() { f.limited = false })
	if s.SetToken(ctx, admin, o.Accounts[0].ID, "ghp_wrong") == nil {
		t.Error("refused token saved")
	}
	if err := s.SetToken(ctx, admin, o.Accounts[0].ID, userToken); err != nil {
		t.Fatal(err)
	}
	idle(t, s)
	if got := overview(t, s).Accounts[0].LastErrorReason; got != "" {
		t.Errorf("reason %q", got)
	}
}

func TestAddressAndAnonymousAccess(t *testing.T) {
	s, f := newService(t)
	add := func(address string) error {
		return s.AddRepository(ctx, admin, models.GitRepositoryAdd{URL: address})
	}
	for _, address := range []string{
		"https://gitlab.com/octo/app", "https://github.com.example.com/octo/app", "https://user:pw@github.com/octo/app",
		"https://github.com/octo", "https://github.com/octo/app/pull/1", "https://github.com/octo/..",
	} {
		if add(address) == nil {
			t.Errorf("%s accepted", address)
		}
	}
	if len(f.requests) != 0 {
		t.Errorf("refused addresses reached GitHub: %v", f.requests)
	}
	f.private = true
	if add("https://github.com/octo/app") == nil {
		t.Error("private repository added without a credential")
	}
	f.set(func() { f.private = false })
	if err := add("https://github.com/octo/app.git"); err != nil {
		t.Fatal(err)
	}
	idle(t, s)
	repo := overview(t, s).Repositories[0]
	if repo.AccountID != nil || !repo.ClaudeVisible || repo.AlertsState != models.GitAlertsUnknown {
		t.Errorf("repository %+v", repo)
	}
}
