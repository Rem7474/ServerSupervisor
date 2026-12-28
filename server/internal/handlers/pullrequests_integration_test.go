package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"github.com/serversupervisor/server/internal/api"
	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/config"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/dispatch"
	"github.com/serversupervisor/server/internal/events"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/scheduler"
	"github.com/serversupervisor/server/internal/testutil"
	"github.com/serversupervisor/server/internal/testutil/fakegithub"
	"github.com/serversupervisor/server/internal/ws"
)

// toFake sends what is meant for api.github.com to the fake server, so that the
// real router reads it.
type toFake struct {
	to   *url.URL
	next http.RoundTripper
}

func (f toFake) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "api.github.com" {
		return f.next.RoundTrip(r)
	}
	r = r.Clone(r.Context())
	r.URL.Scheme, r.URL.Host, r.Host = f.to.Scheme, f.to.Host, f.to.Host
	return f.next.RoundTrip(r)
}

type pullsAPI struct {
	t      *testing.T
	router *gin.Engine
	db     *database.DB
	cfg    *config.Config
	github *fakegithub.GitHub
	token  string
	// answers keeps every body sent back.
	answers []string
}

func newPullsAPI(t *testing.T) *pullsAPI {
	t.Helper()
	db, cfg := testutil.NewPostgresDBWithConfig(t)
	cfg.RateLimitRPS, cfg.RateLimitBurst = 1000, 1000
	cfg.BaseURL, cfg.DemoMode = "https://ss.example.com", false
	f := fakegithub.New(t)
	to, err := url.Parse(f.URL)
	if err != nil {
		t.Fatal(err)
	}
	transport := http.DefaultTransport
	http.DefaultTransport = toFake{to: to, next: transport}
	t.Cleanup(func() { http.DefaultTransport = transport })

	disp := dispatch.New(db)
	router, _, _, _, _, _, cleanup := api.SetupRouter(db, cfg, ws.NewNotificationHub(), events.NewBus(), scheduler.New(db, disp), disp)
	t.Cleanup(cleanup)
	if err := db.CreateUser(context.Background(), "alice", "x", models.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": "alice", "role": models.RoleAdmin, "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString([]byte(cfg.JWTSecret))
	if err != nil {
		t.Fatal(err)
	}
	return &pullsAPI{t: t, router: router, db: db, cfg: cfg, github: f, token: token}
}

// call sends a request and checks its status; out, when given, receives the body.
func (p *pullsAPI) call(method, path, body string, want int, out any) string {
	p.t.Helper()
	req := httptest.NewRequest(method, "/api/v1/pull-requests"+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept-Language", "en")
	w := httptest.NewRecorder()
	p.router.ServeHTTP(w, req)
	p.answers = append(p.answers, w.Body.String())
	if w.Code != want {
		p.t.Errorf("%s %s = %d %s, want %d", method, path, w.Code, w.Body, want)
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			p.t.Fatalf("%s %s: %s", method, path, w.Body)
		}
	}
	return w.Body.String()
}

// overview waits for the reads started in the background.
func (p *pullsAPI) overview() models.GitOverview {
	p.t.Helper()
	var o models.GitOverview
	for range 500 {
		o = models.GitOverview{}
		p.call(http.MethodGet, "/overview", "", 200, &o)
		if !o.Refreshing {
			return o
		}
		time.Sleep(10 * time.Millisecond)
	}
	p.t.Fatal("refresh did not end")
	return o
}

func TestPullRequestsAPI(t *testing.T) {
	p := newPullsAPI(t)
	p.github.Pulls = []map[string]any{fakegithub.Pull(7, "aaa")}

	// The connection: manifest, conversion, installation, list, choice.
	var start models.GitManifestStart
	p.call(http.MethodPost, "/github/manifest", "", 200, &start)
	_, state, _ := strings.Cut(start.ActionURL, "state=")
	var converted models.GitConversionResult
	p.call(http.MethodPost, "/github/conversions", `{"code":"good-code","state":"`+state+`"}`, 200, &converted)
	if !strings.HasPrefix(converted.InstallURL, "https://github.com/apps/ss-test/") {
		t.Errorf("install at %q", converted.InstallURL)
	}
	p.call(http.MethodPost, "/github/conversions", `{"code":"good-code","state":"`+state+`"}`, 400, nil)
	p.call(http.MethodPost, "/github/installations", `{"installation_id":99}`, 400, nil)
	var installed models.GitInstallationResult
	p.call(http.MethodPost, "/github/installations", `{"installation_id":77}`, 200, &installed)
	p.overview()
	account := "/accounts/" + installed.AccountID
	var options []models.GitRepositoryOption
	p.call(http.MethodGet, account+"/repositories", "", 200, &options)
	if len(options) != 1 || options[0].Tracked {
		t.Fatalf("options %+v", options)
	}
	p.call(http.MethodPut, account+"/repositories", `{"repositories":[{"full_name":"octo/app","tracked":true}]}`, 204, nil)
	o := p.overview()
	if len(o.Repositories) != 1 {
		t.Fatalf("repositories %+v", o.Repositories)
	}
	repo := "/repositories/" + o.Repositories[0].ID

	var list []models.GitPullRequest
	p.call(http.MethodGet, "/items", "", 200, &list)
	if len(list) != 1 {
		t.Fatalf("pulls %+v", list)
	}
	item := "/items/" + strconv.FormatInt(list[0].ID, 10)
	var detail models.GitPullRequestDetail
	p.call(http.MethodGet, item, "", 200, &detail)
	if detail.Body == "" || len(detail.Alerts) != 1 {
		t.Errorf("detail %+v", detail)
	}

	p.call(http.MethodPatch, repo, `{"claude_visible":false}`, 204, nil)
	if p.overview().Repositories[0].ClaudeVisible {
		t.Error("still visible by Claude")
	}
	p.call(http.MethodPost, "/refresh", "", 204, nil)
	p.overview()

	// An App has no token to replace.
	p.call(http.MethodPut, account+"/token", `{"token":"`+fakegithub.UserToken+`"}`, 404, nil)

	p.call(http.MethodDelete, repo, "", 204, nil)
	p.call(http.MethodGet, item, "", 404, nil)
	p.call(http.MethodPost, "/repositories", `{"url":"https://gitlab.com/o/r"}`, 400, nil)
	p.call(http.MethodPost, "/repositories", `{"url":"https://github.com/octo/app","token":"`+fakegithub.UserToken+`"}`, 204, nil)
	p.call(http.MethodPost, "/repositories", `{"url":"https://github.com/octo/app"}`, 409, nil)

	o = p.overview()
	i := slices.IndexFunc(o.Accounts, func(a models.GitAccount) bool { return a.Kind == models.GitAccountToken })
	if i < 0 {
		t.Fatalf("accounts %+v", o.Accounts)
	}
	token := "/accounts/" + o.Accounts[i].ID
	refused := p.call(http.MethodPut, token+"/token", `{"token":"ghp_refused"}`, 400, nil)
	if !strings.Contains(refused, apperr.GetMessage(apperr.CodeGitTokenInvalid, "en", nil)) {
		t.Errorf("refused token: %s", refused)
	}
	// The old token still reads.
	p.call(http.MethodGet, token+"/repositories", "", 200, nil)
	p.call(http.MethodPut, token+"/token", `{"token":"`+fakegithub.UserToken+`"}`, 204, nil)
	p.overview()
	p.call(http.MethodDelete, token, "", 204, nil)
	if o := p.overview(); len(o.Repositories) != 0 || len(o.Accounts) != 1 {
		t.Errorf("after deletion %+v", o)
	}
	p.call(http.MethodDelete, account, "", 204, nil)

	// What is not there, or not an id, or not a body, is the caller's mistake.
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/items/abc"}, {http.MethodGet, "/items/999"},
		{http.MethodGet, "/accounts/abc/repositories"}, {http.MethodDelete, "/accounts/abc"},
		{http.MethodDelete, "/repositories/abc"}, {http.MethodGet, account + "/repositories"},
	} {
		p.call(tc.method, tc.path, "", 404, nil)
	}
	p.call(http.MethodPut, "/accounts/abc/repositories", `{"repositories":[]}`, 404, nil)
	p.call(http.MethodPatch, "/repositories/abc", `{"claude_visible":true}`, 404, nil)
	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/github/conversions"}, {http.MethodPost, "/github/installations"},
		{http.MethodPut, account + "/repositories"}, {http.MethodPut, account + "/token"},
		{http.MethodPost, "/repositories"}, {http.MethodPatch, repo},
	} {
		p.call(tc.method, tc.path, "{", 400, nil)
	}

	logs, err := p.db.GetAuditLogs(context.Background(), 100, 0, database.AuditLogFilter{})
	if err != nil {
		t.Fatal(err)
	}
	actions := map[string]bool{}
	for _, l := range logs {
		actions[l.Action] = true
		p.answers = append(p.answers, l.Details)
		if l.Username != "alice" || l.Category != "settings" {
			t.Errorf("audit %+v", l)
		}
	}
	for _, want := range []string{
		"git_account_create", "git_account_install", "git_account_token", "git_account_delete",
		"git_repository_select", "git_repository_update", "git_repository_remove", "git_repository_add", "git_refresh",
	} {
		if !actions[want] {
			t.Errorf("not audited: %s", want)
		}
	}
	for _, text := range p.answers {
		for _, secret := range p.github.Secrets() {
			if strings.Contains(text, secret) {
				t.Errorf("secret %q in %s", secret, text)
			}
		}
	}

	// The demonstration never calls GitHub.
	p.cfg.DemoMode = true
	sent := len(p.github.Sent())
	p.call(http.MethodPost, "/refresh", "", 409, nil)
	p.call(http.MethodPost, "/repositories", `{"url":"https://github.com/other/lib"}`, 409, nil)
	p.call(http.MethodPost, "/github/installations", `{"installation_id":77}`, 409, nil)
	if got := p.github.Sent()[sent:]; len(got) != 0 {
		t.Errorf("reached GitHub: %v", got)
	}
}
