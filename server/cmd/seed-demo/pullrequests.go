package main

import (
	"context"
	"fmt"
	"time"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
)

// seedPullRequests empties the followed repositories and writes made-up ones.
// The credentials are placeholders: demo mode never calls GitHub.
func seedPullRequests(ctx context.Context, db *database.DB) error {
	for _, q := range []string{`DELETE FROM git_repositories`, `DELETE FROM git_accounts`} {
		if _, err := db.Exec(ctx, q); err != nil {
			return err
		}
	}

	app, err := db.CreateGitAccount(ctx, database.GitAccountFull{
		Name: "lumen-labs", Kind: models.GitAccountApp, AppID: 100001, AppSlug: "serversupervisor-demo",
		PrivateKey: "demo-key",
	})
	if err != nil {
		return err
	}
	if err := db.SetGitInstallation(ctx, app, 200001); err != nil {
		return err
	}
	if err := db.SetGitAccountResult(ctx, app, "", anchor.Add(-4*time.Minute)); err != nil {
		return err
	}
	expired, err := db.CreateGitAccount(ctx, database.GitAccountFull{
		Name: "atelier-nord", Kind: models.GitAccountToken, Token: "demo-token",
	})
	if err != nil {
		return err
	}
	if err := db.SetGitAccountResult(ctx, expired, "", anchor.Add(-6*24*time.Hour)); err != nil {
		return err
	}
	if err := db.SetGitAccountResult(ctx, expired, models.GitReasonUnauthorized, anchor.Add(-4*time.Minute)); err != nil {
		return err
	}

	update := func(eco, pkg, from, to, scope string) models.GitDependencyUpdate {
		return models.GitDependencyUpdate{Ecosystem: eco, Package: pkg, FromVersion: from, ToVersion: to, Scope: scope}
	}
	pull := func(number int, age time.Duration, title, head, ci, mergeable, body string, updates ...models.GitDependencyUpdate) database.GitPullRow {
		read := models.GitUpdatesRead
		if len(updates) == 0 {
			read = models.GitUpdatesNotApplicable
		}
		return database.GitPullRow{
			HeadSHA: fmt.Sprintf("%040d", number), Body: body,
			GitPullRequest: models.GitPullRequest{
				Number: number, Title: title, Author: "dependabot[bot]", Bot: true, BaseRef: "main", HeadRef: head,
				CIState: ci, Mergeable: mergeable, State: "open", CreatedAt: anchor.Add(-age),
				UpdatedAt: anchor.Add(-age / 2), UpdatesRead: read, Updates: updates,
			},
		}
	}
	by := func(p database.GitPullRow, author string) database.GitPullRow {
		p.Author, p.Bot = author, false
		return p
	}
	day := 24 * time.Hour

	grouped := pull(58, 2*day, "Bump the minor-and-patch group with 3 updates",
		"dependabot/npm_and_yarn/minor-and-patch-5d1c", "success", "mergeable",
		"Bumps the minor-and-patch group with 3 updates: axios, vite and lodash.\n\nUpdates `axios` from 1.7.2 to 1.8.4\n\nUpdates `vite` from 5.3.1 to 5.4.19\n\nUpdates `lodash` from 4.17.20 to 4.17.21\n",
		update("npm", "axios", "1.7.2", "1.8.4", "production"),
		update("npm", "vite", "5.3.1", "5.4.19", "development"),
		update("npm", "lodash", "4.17.20", "4.17.21", "production"))
	single := pull(57, 3*day, "Bump golang.org/x/net from 0.33.0 to 0.38.0",
		"dependabot/go_modules/golang.org/x/net-0.38.0", "success", "mergeable",
		"Bumps [golang.org/x/net](https://github.com/golang/net) from 0.33.0 to 0.38.0.\n\nDependabot will resolve any conflicts with this PR as long as you don't alter it yourself.",
		update("go", "golang.org/x/net", "0.33.0", "0.38.0", "indirect"))
	feature := by(pull(56, 6*time.Hour, "Add a CSV export to the monthly report", "feat/report-export",
		"pending", "unknown", "Adds a download button on the monthly report.\n\n- one file per month\n- amounts keep their currency\n"), "camille-martin")
	draft := by(pull(54, 9*day, "Rework the sign-in screen", "feat/sign-in", "failure", "conflicting",
		"Work in progress."), "alex-durand")
	draft.Draft = true
	unreadable := pull(31, 12*day, "Bump the docker group across 1 directory with 4 updates",
		"dependabot/docker/docker-a81f", "none", "mergeable", "Bumps the docker group with 4 updates.")
	unreadable.UpdatesRead, unreadable.BodyTruncated = models.GitUpdatesNotRead, true
	actions := pull(12, 4*day, "Bump actions/checkout from 4 to 5", "dependabot/github_actions/actions/checkout-5",
		"success", "mergeable", "Bumps [actions/checkout](https://github.com/actions/checkout) from 4 to 5.",
		update("github-actions", "actions/checkout", "4", "5", "unknown"))
	stale := pull(7, 21*day, "Bump django from 5.0.6 to 5.0.14", "dependabot/pip/django-5.0.14",
		"failure", "conflicting", "Bumps [django](https://github.com/django/django) from 5.0.6 to 5.0.14.",
		update("pip", "django", "5.0.6", "5.0.14", "production"))

	alert := func(number int, eco, pkg, severity, scope, id, summary, below, fixed string) models.GitDependencyAlert {
		return models.GitDependencyAlert{
			Number: number, Ecosystem: eco, Package: pkg, ManifestPath: "package-lock.json", Scope: scope,
			Severity: severity, Identifiers: []string{id}, Summary: summary, VulnerableRange: below,
			FixedVersion: fixed, CreatedAt: anchor.Add(-3 * day),
		}
	}

	repos := []struct {
		account         string
		owner, name     string
		private, claude bool
		pulls           []database.GitPullRow
		alerts          string
		open            []models.GitDependencyAlert
		readAgo         time.Duration
		failure         string
	}{
		{account: app, owner: "lumen-labs", name: "dashboard", private: true, claude: true,
			pulls: []database.GitPullRow{grouped, feature, draft}, alerts: models.GitAlertsActive, readAgo: 4 * time.Minute,
			open: []models.GitDependencyAlert{
				alert(9, "npm", "axios", "high", "runtime", "CVE-2026-90001", "Requests can be redirected to another host", "< 1.8.2", "1.8.2"),
				alert(8, "npm", "vite", "medium", "development", "CVE-2026-90002", "The development server serves files outside the project", "< 5.4.15", "5.4.15"),
				alert(5, "npm", "semver", "low", "runtime", "CVE-2026-90003", "Slow parsing of crafted version ranges", "< 7.5.2", ""),
			}},
		{account: app, owner: "lumen-labs", name: "billing-api", private: true,
			pulls: []database.GitPullRow{single, unreadable}, alerts: models.GitAlertsDisabled, readAgo: 4 * time.Minute},
		{owner: "lumen-labs", name: "website", claude: true,
			pulls: []database.GitPullRow{actions}, alerts: models.GitAlertsUnknown, readAgo: 38 * time.Minute},
		{account: expired, owner: "atelier-nord", name: "booking", private: true,
			pulls: []database.GitPullRow{stale}, alerts: models.GitAlertsRefused, readAgo: 6 * day,
			failure: models.GitReasonUnauthorized},
	}
	for _, r := range repos {
		var account *string
		if r.account != "" {
			account = &r.account
		}
		if err := db.TrackGitRepository(ctx, account, r.owner, r.name, r.private, r.claude); err != nil {
			return err
		}
	}
	tracked, err := db.ListGitRepositories(ctx)
	if err != nil {
		return err
	}
	ids := map[string]string{}
	for _, r := range tracked {
		ids[r.FullName] = r.ID
	}
	for _, r := range repos {
		id := ids[r.owner+"/"+r.name]
		if err := db.SaveGitPulls(ctx, id, r.private, r.pulls, nil, anchor.Add(-r.readAgo)); err != nil {
			return err
		}
		if err := db.SaveGitAlerts(ctx, id, r.alerts, r.open); err != nil {
			return err
		}
		if r.failure != "" {
			if err := db.SetGitRepositoryError(ctx, id, r.failure, anchor.Add(-4*time.Minute)); err != nil {
				return err
			}
		}
	}
	return nil
}
