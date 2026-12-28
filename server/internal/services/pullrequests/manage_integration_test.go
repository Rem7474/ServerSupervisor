package pullrequests

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/testutil/fakegithub"
)

// code is the error a person is shown.
func code(err error) string {
	var e *apperr.Error
	if errors.As(err, &e) {
		return e.I18nKey
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

// connectApp goes through the whole connection of a GitHub App and returns the
// account.
func connectApp(t *testing.T, s *Service) string {
	t.Helper()
	state := startState(t, s, admin)
	if _, err := s.CompleteConnection(ctx, admin, models.GitConversionRequest{Code: "good-code", State: state}); err != nil {
		t.Fatal(err)
	}
	out, err := s.CompleteInstallation(ctx, admin, fakegithub.Installation)
	if err != nil {
		t.Fatal(err)
	}
	idle(t, s)
	return out.AccountID
}

func choose(t *testing.T, s *Service, account string, choices ...models.GitRepositoryChoice) {
	t.Helper()
	if err := s.Select(ctx, admin, account, models.GitRepositorySelection{Repositories: choices}); err != nil {
		t.Fatal(err)
	}
	idle(t, s)
}

func TestSelectVisibilityAndRemoval(t *testing.T) {
	s, f := newService(t)
	f.Private = true
	f.Pulls = []map[string]any{fakegithub.Pull(7, "aaa")}
	account := connectApp(t, s)
	yes, no := true, false

	// A private repository starts hidden from Claude; an unreadable one is refused.
	choose(t, s, account, models.GitRepositoryChoice{FullName: "octo/app", Tracked: true})
	repo := overview(t, s).Repositories[0]
	if repo.ClaudeVisible || len(pulls(t, s)) != 1 {
		t.Fatalf("tracked %+v", repo)
	}
	err := s.Select(ctx, admin, account, models.GitRepositorySelection{Repositories: []models.GitRepositoryChoice{
		{FullName: "octo/unknown", Tracked: true},
	}})
	if code(err) != apperr.CodeGitRepositoryUnreadable {
		t.Errorf("unreadable repository: %v", err)
	}

	// Ticking it again without a choice keeps what was chosen.
	choose(t, s, account, models.GitRepositoryChoice{FullName: "OCTO/APP", Tracked: true, ClaudeVisible: &yes})
	choose(t, s, account, models.GitRepositoryChoice{FullName: "octo/app", Tracked: true})
	if !overview(t, s).Repositories[0].ClaudeVisible {
		t.Error("choice lost")
	}
	if err := s.SetVisibility(ctx, admin, repo.ID, no); err != nil {
		t.Fatal(err)
	}
	if overview(t, s).Repositories[0].ClaudeVisible {
		t.Error("still visible")
	}

	// One added by address is listed although the account does not list it, and
	// can be changed like the others.
	if err := s.AddRepository(ctx, admin, models.GitRepositoryAdd{URL: "github.com/other/lib", AccountID: account}); err != nil {
		t.Fatal(err)
	}
	idle(t, s)
	options, err := s.Repositories(ctx, account)
	if err != nil || len(options) != 2 || options[0].FullName != "other/lib" || !options[0].Tracked || options[1].ClaudeVisible {
		t.Fatalf("options %+v %v", options, err)
	}
	choose(t, s, account, models.GitRepositoryChoice{FullName: "other/lib", Tracked: true, ClaudeVisible: &no})

	// Unticking forgets what was read; a repository of no such account is left.
	id := pulls(t, s)[0].ID
	choose(t, s, account, models.GitRepositoryChoice{FullName: "octo/app"}, models.GitRepositoryChoice{FullName: "other/lib"},
		models.GitRepositoryChoice{FullName: "octo/never"})
	if len(overview(t, s).Repositories) != 0 || len(pulls(t, s)) != 0 {
		t.Fatalf("still there: %+v", overview(t, s).Repositories)
	}
	if _, err := s.Get(ctx, id); code(err) != apperr.CodeGitPullNotFound {
		t.Errorf("pull request kept: %v", err)
	}

	for name, err := range map[string]error{
		"remove":        s.Remove(ctx, admin, repo.ID),
		"remove bad id": s.Remove(ctx, admin, "x"),
		"visibility":    s.SetVisibility(ctx, admin, repo.ID, true),
		"visibility id": s.SetVisibility(ctx, admin, "x", true),
	} {
		if code(err) != apperr.CodeGitRepositoryNotFound {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAccountsAndAccessErrors(t *testing.T) {
	s, f := newService(t)
	f.Pulls = []map[string]any{fakegithub.Pull(7, "aaa")}
	repo := trackWithToken(t, s)
	account := *repo.AccountID
	add := func(in models.GitRepositoryAdd) string { return code(s.AddRepository(ctx, admin, in)) }

	for _, tc := range []struct {
		name, want string
		in         models.GitRepositoryAdd
	}{
		{"twice", apperr.CodeGitRepositoryTracked, models.GitRepositoryAdd{URL: "https://github.com/Octo/App"}},
		{"two credentials", apperr.CodeGitAccessAmbiguous, models.GitRepositoryAdd{URL: "https://github.com/other/lib", AccountID: account, Token: "x"}},
		{"refused token", apperr.CodeGitTokenInvalid, models.GitRepositoryAdd{URL: "https://github.com/other/lib", Token: "ghp_wrong"}},
		{"token with a space", apperr.CodeGitTokenInvalid, models.GitRepositoryAdd{URL: "https://github.com/other/lib", Token: "a b"}},
		{"no such account", apperr.CodeGitAccountNotFound, models.GitRepositoryAdd{URL: "https://github.com/other/lib", AccountID: "x"}},
		{"unreadable", apperr.CodeGitRepositoryUnreadable, models.GitRepositoryAdd{URL: "https://github.com/octo/nothing", AccountID: account}},
	} {
		if got := add(tc.in); got != tc.want {
			t.Errorf("%s: %q", tc.name, got)
		}
	}
	if o := overview(t, s); len(o.Accounts) != 1 || len(o.Repositories) != 1 {
		t.Fatalf("a refusal left something: %+v", o)
	}
	for _, id := range []string{"x", "00000000-0000-0000-0000-000000000000"} {
		if _, err := s.Repositories(ctx, id); code(err) != apperr.CodeGitAccountNotFound {
			t.Errorf("list of %s: %v", id, err)
		}
	}

	// Why GitHub did not answer is told apart, and recorded on the account.
	for _, tc := range []struct {
		want, reason string
		change       func()
	}{
		{apperr.CodeGitRateLimited, models.GitReasonRateLimited, func() { f.Limited = true }},
		{apperr.CodeGitUnreachable, models.GitReasonUnreachable, func() { f.Limited = false; f.Close() }},
	} {
		f.Set(tc.change)
		if _, err := s.Repositories(ctx, account); code(err) != tc.want {
			t.Errorf("want %s: %v", tc.want, err)
		}
		if got := overview(t, s).Accounts[0].LastErrorReason; got != tc.reason {
			t.Errorf("reason %q, want %q", got, tc.reason)
		}
	}

	// Deleting the account removes its repositories and what was read.
	if err := s.DeleteAccount(ctx, admin, account); err != nil {
		t.Fatal(err)
	}
	if o := overview(t, s); len(o.Accounts) != 0 || len(o.Repositories) != 0 || len(pulls(t, s)) != 0 {
		t.Fatalf("left after deletion: %+v", o)
	}
	if err := s.DeleteAccount(ctx, admin, account); code(err) != apperr.CodeGitAccountNotFound {
		t.Errorf("deleted twice: %v", err)
	}
}

func TestDemoModeNeverReachesGitHub(t *testing.T) {
	s, f := newService(t)
	trackWithToken(t, s)
	account := overview(t, s).Accounts[0].ID
	state := startState(t, s, admin)
	sent := len(f.Sent())
	s.cfg.DemoMode = true

	_, conversion := s.CompleteConnection(ctx, admin, models.GitConversionRequest{Code: "good-code", State: state})
	_, install := s.CompleteInstallation(ctx, admin, fakegithub.Installation)
	_, list := s.Repositories(ctx, account)
	for name, err := range map[string]error{
		"conversion":   conversion,
		"installation": install,
		"list":         list,
		"token":        s.SetToken(ctx, admin, account, fakegithub.UserToken),
		"add":          s.AddRepository(ctx, admin, models.GitRepositoryAdd{URL: "https://github.com/other/lib"}),
		"refresh":      s.Refresh(ctx, admin),
	} {
		if code(err) != apperr.CodeGitDemo {
			t.Errorf("%s: %v", name, err)
		}
	}
	s.TriggerRefresh(ctx)
	idle(t, s)
	if got := f.Sent()[sent:]; len(got) != 0 {
		t.Errorf("reached GitHub: %v", got)
	}
}

func TestNoPublicAddress(t *testing.T) {
	s, _ := newService(t)
	for _, base := range []string{"", "ftp://x", "https://user@ss.example.com", "https://ss.example.com?x=1"} {
		s.cfg.BaseURL = base
		if _, err := s.StartConnection(ctx, admin); code(err) != apperr.CodeGitPublicURL || overview(t, s).PublicURL != "" {
			t.Errorf("%q: %v", base, err)
		}
	}
}

func TestRateLimitEndsAndClosedPullRequests(t *testing.T) {
	s, f := newService(t)
	f.Pulls = []map[string]any{fakegithub.Pull(7, "aaa")}
	trackWithToken(t, s)
	id := pulls(t, s)[0].ID

	reset := time.Now().Add(time.Hour)
	f.Set(func() { f.Limited, f.LimitReset = true, reset.Unix() })
	s.Poll(ctx)
	f.Set(func() { f.Limited = false })
	sent := len(f.Sent())
	s.Poll(ctx)
	if len(f.Sent()) != sent {
		t.Fatal("asked before the quota is back")
	}
	if got := overview(t, s).Repositories[0].LastErrorReason; got != models.GitReasonRateLimited {
		t.Errorf("reason %q", got)
	}
	s.now = func() time.Time { return reset.Add(time.Minute) }
	s.Poll(ctx)
	if o := overview(t, s); o.Repositories[0].LastErrorReason != "" || o.Accounts[0].LastErrorReason != "" {
		t.Fatalf("did not resume: %+v", o)
	}

	// Closed without being merged; a state GitHub cannot give leaves it open.
	f.Set(func() { f.Pulls, f.PRState = []map[string]any{}, map[string]any{"state": "open"} })
	s.Poll(ctx)
	if len(pulls(t, s)) != 1 {
		t.Fatal("closed although GitHub says open")
	}
	f.Set(func() {
		f.PRState = map[string]any{"state": "closed", "merged": false, "closed_at": reset.UTC().Format(time.RFC3339)}
	})
	s.Poll(ctx)
	detail, err := s.Get(ctx, id)
	if err != nil || detail.PullRequest.State != "closed" || len(pulls(t, s)) != 0 {
		t.Fatalf("closed %+v %v", detail, err)
	}
}

func TestUninstalledApp(t *testing.T) {
	s, f := newService(t)
	account := connectApp(t, s)
	choose(t, s, account, models.GitRepositoryChoice{FullName: "octo/app", Tracked: true})

	f.Set(func() { f.Uninstalled = true })
	s.Poll(ctx)
	o := overview(t, s)
	if o.Accounts[0].Installed || o.Accounts[0].LastErrorReason != models.GitReasonUninstalled ||
		o.Repositories[0].LastErrorReason != models.GitReasonUninstalled {
		t.Fatalf("uninstalled %+v", o)
	}
	if _, err := s.Repositories(ctx, account); code(err) != apperr.CodeGitNotInstalled {
		t.Errorf("list: %v", err)
	}

	// Installed again on GitHub without coming back to the page: found.
	f.Set(func() { f.Uninstalled = false })
	s.Poll(ctx)
	if o := overview(t, s); !o.Accounts[0].Installed || o.Accounts[0].LastErrorReason != "" {
		t.Fatalf("installed again %+v", o.Accounts[0])
	}
}

func TestFailedAlertsReadKeepsTheAlerts(t *testing.T) {
	s, f := newService(t)
	f.Pulls = []map[string]any{fakegithub.Pull(7, "aaa")}
	trackWithToken(t, s)

	f.Set(func() { f.AlertStatus, f.AlertBody = http.StatusBadGateway, `{"message":"boom"}` })
	s.Poll(ctx)
	repo := overview(t, s).Repositories[0]
	detail, err := s.Get(ctx, pulls(t, s)[0].ID)
	if err != nil || len(detail.Alerts) != 1 || repo.AlertsState != models.GitAlertsActive ||
		repo.LastErrorReason != models.GitReasonUnreachable {
		t.Fatalf("alerts %+v, repository %+v, %v", detail.Alerts, repo, err)
	}
}

// Without a token the commit of a Dependabot pull request is one more request:
// only a new commit costs it, and the scope it gave is kept.
func TestAnonymousReadAsksForACommitOnce(t *testing.T) {
	s, f := newService(t)
	f.RESTPulls = []map[string]any{fakegithub.RESTPull(7, "aaa")}
	if err := s.AddRepository(ctx, admin, models.GitRepositoryAdd{URL: "https://github.com/octo/app"}); err != nil {
		t.Fatal(err)
	}
	idle(t, s)
	commits := func() int {
		return len(slices.DeleteFunc(f.Sent(), func(r string) bool { return !strings.HasSuffix(r, "/commits") }))
	}
	check := func(want int) {
		t.Helper()
		list := pulls(t, s)
		if len(list) != 1 || list[0].Author != "dependabot" || len(list[0].Updates) != 1 || list[0].Updates[0].Scope != "development" {
			t.Fatalf("pulls %+v", list)
		}
		if got := commits(); got != want {
			t.Errorf("%s commit requests, want %d", strconv.Itoa(got), want)
		}
	}
	check(1)

	// The poller reads an anonymous repository at most hourly.
	sent := len(f.Sent())
	s.Poll(ctx)
	if len(f.Sent()) != sent {
		t.Errorf("read again within the hour: %v", f.Sent()[sent:])
	}
	s.now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	s.Poll(ctx)
	check(1)
	f.Set(func() { f.RESTPulls = []map[string]any{fakegithub.RESTPull(7, "bbb")} })
	if err := s.Refresh(ctx, admin); err != nil {
		t.Fatal(err)
	}
	idle(t, s)
	check(2)
}
