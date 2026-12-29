package database_test

import (
	"context"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/testutil"
)

func TestGitPullRequestStorage(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	connected := func() bool {
		t.Helper()
		has, err := db.HasGitConnections(ctx)
		must(err)
		return has
	}
	repositories := func() []models.GitRepository {
		t.Helper()
		out, err := db.ListGitRepositories(ctx)
		must(err)
		return out
	}
	pulls := func(id int64) []database.GitPullRow {
		t.Helper()
		out, err := db.ListGitPulls(ctx, id, false)
		must(err)
		return out
	}

	if connected() {
		t.Fatal("nothing is registered yet")
	}
	// A public repository needs no account.
	must(db.TrackGitRepository(ctx, nil, "Octo", "App", false, true))
	if !connected() {
		t.Fatal("a repository alone is a connection")
	}
	account, err := db.CreateGitAccount(ctx, database.GitAccountFull{Name: "octo", Kind: models.GitAccountToken, Token: "t"})
	must(err)
	// The same repository written another way moves to the account.
	must(db.TrackGitRepository(ctx, &account, "octo", "app", false, true))
	repos := repositories()
	if len(repos) != 1 || repos[0].AccountID == nil || *repos[0].AccountID != account || repos[0].FullName != "octo/app" {
		t.Fatalf("%+v", repos)
	}
	repo := repos[0].ID

	now := time.Now().UTC().Truncate(time.Second)
	row := func(number int, sha, mergeable string) database.GitPullRow {
		p := database.GitPullRow{Body: "text"}
		p.HeadSHA = sha
		p.Number, p.Title, p.Mergeable, p.UpdatesRead = number, "bump", mergeable, models.GitUpdatesRead
		p.CreatedAt, p.UpdatedAt = now, now
		p.Updates = []models.GitDependencyUpdate{{Package: "vite", Ecosystem: "npm", ToVersion: "2"}}
		return p
	}
	save := func(private bool, open []database.GitPullRow, closed ...database.GitClosedPull) {
		t.Helper()
		must(db.SaveGitPulls(ctx, repo, private, open, closed, now))
	}

	save(false, []database.GitPullRow{row(1, "a", "conflicting"), row(2, "b", "mergeable")})
	// Not computed yet by GitHub: the answer of the same commit stays.
	save(false, []database.GitPullRow{row(1, "a", "unknown"), row(2, "c", "unknown")})
	got := map[int]string{}
	for _, p := range pulls(0) {
		got[p.Number] = p.Mergeable
		if len(p.Updates) != 1 || p.Body != "" {
			t.Errorf("the list carries the updates once and no body: %+v", p)
		}
	}
	if got[1] != "conflicting" || got[2] != "unknown" {
		t.Errorf("conflicts: %v", got)
	}

	// A repository turned private is hidden from Claude until ticked again.
	save(true, nil)
	if r := repositories()[0]; !r.Private || r.ClaudeVisible {
		t.Errorf("%+v", r)
	}

	// A closed pull request leaves the list, then is forgotten with time.
	var first int64
	for _, p := range pulls(0) {
		if p.Number == 1 {
			first = p.ID
		}
	}
	save(true, nil, database.GitClosedPull{Number: 1, State: "merged", ClosedAt: now.Add(-100 * 24 * time.Hour)})
	if len(pulls(0)) != 1 {
		t.Errorf("%+v", pulls(0))
	}
	if p := pulls(first); len(p) != 1 || p[0].State != "merged" || p[0].Body != "text" {
		t.Errorf("still readable by its id: %+v", p)
	}
	must(db.PurgeGitPulls(ctx, now.Add(-90*24*time.Hour)))
	if len(pulls(first)) != 0 || len(pulls(0)) != 1 {
		t.Error("only the old closed one goes")
	}

	alert := func(number int, severity string) models.GitDependencyAlert {
		return models.GitDependencyAlert{Number: number, Package: "p", Severity: severity, Identifiers: []string{}, CreatedAt: now}
	}
	alerts := func() []models.GitDependencyAlert {
		t.Helper()
		out, err := db.ListGitAlerts(ctx, repo)
		must(err)
		return out
	}
	must(db.SaveGitAlerts(ctx, repo, models.GitAlertsActive, []models.GitDependencyAlert{alert(1, "low"), alert(2, "critical")}))
	if a := alerts(); len(a) != 2 || a[0].Severity != "critical" || a[0].Identifiers == nil {
		t.Errorf("worst first: %+v", a)
	}
	// Access refused: what was read before stays.
	must(db.SaveGitAlerts(ctx, repo, models.GitAlertsRefused, nil))
	if len(alerts()) != 2 || repositories()[0].AlertsState != models.GitAlertsRefused {
		t.Errorf("%+v", alerts())
	}
	must(db.SaveGitAlerts(ctx, repo, models.GitAlertsDisabled, nil))
	if len(alerts()) != 0 {
		t.Errorf("%+v", alerts())
	}

	// A failed read is recorded on the account and cleared by a new token.
	must(db.SetGitAccountResult(ctx, account, "", now))
	must(db.SetGitAccountResult(ctx, account, "unauthorized", now.Add(time.Minute)))
	a, err := db.GetGitAccount(ctx, account)
	must(err)
	if a.LastErrorReason != "unauthorized" || a.LastSuccessAt == nil || !a.LastSuccessAt.Equal(now) {
		t.Errorf("the last success stays: %+v", a)
	}
	must(db.SetGitAccountToken(ctx, account, "new"))
	if a, err = db.GetGitAccount(ctx, account); err != nil || a.Token != "new" || a.LastErrorReason != "" || a.LastErrorAt != nil {
		t.Errorf("%+v %v", a, err)
	}

	must(db.DeleteGitAccount(ctx, account))
	if connected() || len(pulls(0)) != 0 {
		t.Error("an account takes its repositories and what was read")
	}
	// A read that ends after the removal writes nothing.
	save(false, []database.GitPullRow{row(3, "d", "mergeable")})
	must(db.SaveGitAlerts(ctx, repo, models.GitAlertsActive, []models.GitDependencyAlert{alert(1, "low")}))
	if len(pulls(0)) != 0 || len(alerts()) != 0 {
		t.Error("written after the removal")
	}
}
