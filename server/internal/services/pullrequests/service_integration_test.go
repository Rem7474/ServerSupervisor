package pullrequests

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/gitprovider"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/testutil"
	"github.com/serversupervisor/server/internal/testutil/fakegithub"
)

func newService(t *testing.T) (*Service, *fakegithub.GitHub) {
	t.Helper()
	db, cfg := testutil.NewPostgresDBWithConfig(t)
	cfg.BaseURL, cfg.DemoMode = "https://ss.example.com", false
	f := fakegithub.New(t)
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

func noSecret(t *testing.T, f *fakegithub.GitHub, values ...any) {
	t.Helper()
	for _, v := range values {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range f.Secrets() {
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
	if m.Public || m.Hook != nil || m.RedirectURL != "https://ss.example.com/settings/github" {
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
	if len(f.Requests) != 0 {
		t.Errorf("a refused state reached GitHub: %v", f.Requests)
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
	if _, err := s.CompleteInstallation(ctx, admin, fakegithub.Installation); err != nil {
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
	if err := s.AddRepository(ctx, admin, models.GitRepositoryAdd{URL: "https://github.com/octo/app", Token: fakegithub.UserToken}); err != nil {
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
	f.Private = true
	f.Pulls = []map[string]any{fakegithub.Pull(7, "aaa")}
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
		"server error": func() { f.Broken = 500 },
		"partial data": func() {
			f.Broken, f.Pulls = 0, []map[string]any{}
			f.GraphErrors = []map[string]any{{"message": "timeout", "path": []any{"repository", "pullRequests"}}}
		},
	} {
		f.Set(breakIt)
		s.Poll(ctx)
		if got := pulls(t, s); len(got) != 1 {
			t.Fatalf("%s: pulls %+v", name, got)
		}
		if got := overview(t, s).Repositories[0].LastErrorReason; got != models.GitReasonUnreachable {
			t.Errorf("%s: reason %q", name, got)
		}
	}

	// A refused alert list keeps the alerts read before.
	f.Set(func() {
		f.Broken, f.GraphErrors, f.Pulls = 0, nil, []map[string]any{fakegithub.Pull(7, "aaa")}
		f.AlertStatus, f.AlertBody = 403, `{"message":"Resource not accessible by personal access token"}`
	})
	s.Poll(ctx)
	detail, err = s.Get(ctx, list[0].ID)
	if err != nil || len(detail.Alerts) != 1 || overview(t, s).Repositories[0].AlertsState != models.GitAlertsRefused {
		t.Fatalf("refused alerts %+v %v", detail, err)
	}
	f.Set(func() { f.AlertBody = `{"message":"Dependabot alerts are disabled for this repository."}` })
	s.Poll(ctx)
	detail, err = s.Get(ctx, list[0].ID)
	if err != nil || len(detail.Alerts) != 0 || overview(t, s).Repositories[0].AlertsState != models.GitAlertsDisabled {
		t.Fatalf("disabled alerts %+v %v", detail, err)
	}

	// Gone from a complete list: merged, according to GitHub.
	f.Set(func() {
		f.Pulls = []map[string]any{}
		f.PRState = map[string]any{"state": "closed", "merged": true, "closed_at": "2026-12-20T00:00:00Z"}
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
	f.Pulls = []map[string]any{fakegithub.Pull(7, "aaa")}
	trackWithToken(t, s)

	f.Set(func() { f.Limited = true })
	s.Poll(ctx)
	sent := len(f.Requests)
	s.Poll(ctx)
	if len(f.Requests) != sent {
		t.Errorf("asked GitHub again during the rate limit: %v", f.Requests[sent:])
	}
	o := overview(t, s)
	if o.Accounts[0].LastErrorReason != models.GitReasonRateLimited || len(pulls(t, s)) != 1 {
		t.Fatalf("rate limit: %+v", o.Accounts[0])
	}

	// A replaced token clears the error and the wait.
	f.Set(func() { f.Limited = false })
	if s.SetToken(ctx, admin, o.Accounts[0].ID, "ghp_wrong") == nil {
		t.Error("refused token saved")
	}
	if err := s.SetToken(ctx, admin, o.Accounts[0].ID, fakegithub.UserToken); err != nil {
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
	if len(f.Requests) != 0 {
		t.Errorf("refused addresses reached GitHub: %v", f.Requests)
	}
	f.Private = true
	if add("https://github.com/octo/app") == nil {
		t.Error("private repository added without a credential")
	}
	f.Set(func() { f.Private = false })
	if err := add("https://github.com/octo/app.git"); err != nil {
		t.Fatal(err)
	}
	idle(t, s)
	repo := overview(t, s).Repositories[0]
	if repo.AccountID != nil || !repo.ClaudeVisible || repo.AlertsState != models.GitAlertsUnknown {
		t.Errorf("repository %+v", repo)
	}
}
