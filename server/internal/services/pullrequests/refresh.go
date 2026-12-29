package pullrequests

// Reading GitHub. A read that fails records why and changes nothing else: in
// particular no pull request is ever closed on an incomplete list.

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/gitprovider"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/safego"
)

const (
	// PollInterval is how often the repositories are read.
	PollInterval = 15 * time.Minute
	// anonymousInterval spares the 60 requests an hour GitHub gives without a token.
	anonymousInterval = time.Hour
	closedRetention   = 90 * 24 * time.Hour
	// maxStateChecks bounds the requests spent in one read on pull requests that
	// left the list; the others wait for the next one.
	maxStateChecks = 50
	maxBody        = 64 << 10
)

var errNotInstalled = errors.New("GitHub App not installed")

// reasonOf says why GitHub could not be read.
func reasonOf(err error) string {
	var limited *gitprovider.RateLimitError
	var api *gitprovider.APIError
	switch {
	case errors.Is(err, errNotInstalled):
		return models.GitReasonUninstalled
	case errors.As(err, &limited):
		return models.GitReasonRateLimited
	case errors.As(err, &api):
		switch api.Status {
		case 401:
			return models.GitReasonUnauthorized
		case 403:
			return models.GitReasonForbidden
		case 404:
			return models.GitReasonNotFound
		}
	}
	return models.GitReasonUnreachable
}

func (s *Service) accountResult(ctx context.Context, id, reason string) {
	if id == "" {
		return
	}
	if err := s.repo.SetGitAccountResult(ctx, id, reason, s.now().UTC()); err != nil {
		slog.ErrorContext(ctx, "pull requests: account result not written", slog.Any("err", err))
	}
}

func (s *Service) block(account string, err error) {
	var limited *gitprovider.RateLimitError
	if errors.As(err, &limited) {
		s.mu.Lock()
		s.blocked[account] = limited.Reset
		s.mu.Unlock()
	}
}

func (s *Service) unblock(account string) {
	s.mu.Lock()
	delete(s.blocked, account)
	s.mu.Unlock()
}

func (s *Service) isBlocked(account string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.now().Before(s.blocked[account])
}

// reader opens GitHub with the credential of an account; nil reads anonymously.
// The token of an App is created here and lives as long as the reader.
func (s *Service) reader(ctx context.Context, a *database.GitAccountFull) (gitprovider.PullRequestReader, error) {
	if a == nil {
		return s.gh.TokenReader(""), nil
	}
	if a.Kind == models.GitAccountToken {
		return s.gh.TokenReader(a.Token), nil
	}
	if a.InstallationID == 0 {
		// Installed without coming back to the page.
		id, err := s.gh.FindInstallation(ctx, a.AppID, a.PrivateKey)
		if err != nil {
			return nil, err
		}
		if id == 0 {
			return nil, errNotInstalled
		}
		if err := s.repo.SetGitInstallation(ctx, a.ID, id); err != nil {
			return nil, err
		}
		a.InstallationID = id
	}
	r, err := s.gh.InstallationReader(ctx, a.AppID, a.PrivateKey, a.InstallationID)
	if reasonOf(err) == models.GitReasonNotFound && err != nil {
		if err := s.repo.SetGitInstallation(ctx, a.ID, 0); err != nil {
			return nil, err
		}
		a.InstallationID = 0
		return nil, errNotInstalled
	}
	return r, err
}

// claim reserves the next pass. While one runs, another is queued after it.
func (s *Service) claim(force bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.refreshing {
		s.again, s.againForce = true, s.againForce || force
		return false
	}
	s.refreshing = true
	return true
}

func (s *Service) run(ctx context.Context, force bool) {
	for {
		func() {
			defer safego.Recover(ctx, "pull-requests")
			s.readAll(ctx, force)
		}()
		s.mu.Lock()
		if !s.again || ctx.Err() != nil {
			s.refreshing, s.again, s.againForce = false, false, false
			s.mu.Unlock()
			return
		}
		force = s.againForce
		s.again, s.againForce = false, false
		s.mu.Unlock()
	}
}

// Poll reads every repository; the poller calls it.
func (s *Service) Poll(ctx context.Context) {
	if s.claim(false) {
		s.run(ctx, false)
	}
}

// TriggerRefresh reads every repository now, in the background: it outlives the
// request that asks for it.
func (s *Service) TriggerRefresh(ctx context.Context) {
	if s.cfg.DemoMode || !s.claim(true) {
		return
	}
	ctx = context.WithoutCancel(ctx)
	safego.Go(ctx, "pull-requests-refresh", func() { s.run(ctx, true) })
}

// Refresh is the "refresh now" of the page.
func (s *Service) Refresh(ctx context.Context, actor Actor) error {
	if s.cfg.DemoMode {
		return errDemo()
	}
	s.audit(ctx, actor, "git_refresh", "", nil)
	s.TriggerRefresh(ctx)
	return nil
}

type opened struct {
	reader gitprovider.PullRequestReader
	err    error
}

func (s *Service) readAll(ctx context.Context, force bool) {
	repos, err := s.repo.ListGitRepositories(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "pull requests: repositories not listed", slog.Any("err", err))
		return
	}
	accounts, err := s.repo.ListGitAccounts(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "pull requests: accounts not listed", slog.Any("err", err))
		return
	}
	byID := map[string]*database.GitAccountFull{}
	for i := range accounts {
		byID[accounts[i].ID] = &accounts[i]
	}
	readers := map[string]opened{}
	// The first failure of an account stays shown: a later success does not hide it.
	failed := map[string]string{}
	for _, repo := range repos {
		if ctx.Err() != nil {
			return
		}
		key := ""
		if repo.AccountID != nil {
			key = *repo.AccountID
		} else if !force && recently(s.now(), repo.LastReadAt, repo.LastErrorAt) {
			continue
		}
		if s.isBlocked(key) {
			s.repositoryError(ctx, repo, models.GitReasonRateLimited)
			continue
		}
		o, ok := readers[key]
		if !ok {
			o.reader, o.err = s.reader(ctx, byID[key])
			readers[key] = o
			if o.err != nil {
				s.block(key, o.err)
				failed[key] = reasonOf(o.err)
				s.accountResult(ctx, key, failed[key])
			}
		}
		if o.err != nil {
			s.repositoryError(ctx, repo, reasonOf(o.err))
			continue
		}
		err := s.readRepository(ctx, o.reader, repo)
		if err == nil {
			if failed[key] == "" {
				s.accountResult(ctx, key, "")
			}
			continue
		}
		reason := reasonOf(err)
		slog.WarnContext(ctx, "pull requests: repository not read",
			slog.String("repository", repo.FullName), slog.Any("err", err))
		s.block(key, err)
		s.repositoryError(ctx, repo, reason)
		// Anything else concerns this repository only.
		if reason == models.GitReasonUnauthorized || reason == models.GitReasonRateLimited {
			failed[key] = reason
			s.accountResult(ctx, key, reason)
		}
	}
	if err := s.repo.PurgeGitPulls(ctx, s.now().Add(-closedRetention)); err != nil {
		slog.ErrorContext(ctx, "pull requests: purge failed", slog.Any("err", err))
	}
}

func recently(now time.Time, times ...*time.Time) bool {
	for _, t := range times {
		if t != nil && now.Sub(*t) < anonymousInterval {
			return true
		}
	}
	return false
}

func (s *Service) repositoryError(ctx context.Context, repo models.GitRepository, reason string) {
	if err := s.repo.SetGitRepositoryError(ctx, repo.ID, reason, s.now().UTC()); err != nil {
		slog.ErrorContext(ctx, "pull requests: error not written", slog.Any("err", err))
	}
}

// readRepository reads the pull requests, then the alerts, of one repository.
func (s *Service) readRepository(ctx context.Context, reader gitprovider.PullRequestReader, repo models.GitRepository) error {
	owner, name, _ := strings.Cut(repo.FullName, "/")
	anonymous := repo.AccountID == nil
	private := false
	if !anonymous {
		r, err := reader.GetRepository(ctx, owner, name)
		if err != nil {
			return err
		}
		private = r.Private
	}
	pulls, complete, err := reader.ListOpenPullRequests(ctx, owner, name)
	if err != nil {
		return err
	}
	known, err := s.repo.GitOpenPulls(ctx, repo.ID)
	if err != nil {
		return err
	}

	rows := make([]database.GitPullRow, 0, len(pulls))
	listed := map[int]bool{}
	for _, p := range pulls {
		listed[p.Number] = true
		rows = append(rows, s.row(ctx, reader, owner, name, p, known[p.Number]))
	}

	closed := []database.GitClosedPull{}
	checks := 0
	for number := range known {
		if !complete || listed[number] || checks == maxStateChecks {
			continue
		}
		checks++
		state, at, err := reader.GetPullRequestState(ctx, owner, name, number)
		switch {
		case reasonOf(err) == models.GitReasonNotFound && err != nil:
			state = "closed"
		case err != nil:
			// Stays as it was, until a read that can tell.
			s.block(accountKey(repo), err)
			continue
		}
		if state != "closed" && state != "merged" {
			continue
		}
		when := s.now().UTC()
		if at != nil {
			when = *at
		}
		closed = append(closed, database.GitClosedPull{Number: number, State: state, ClosedAt: when})
	}

	if err := s.repo.SaveGitPulls(ctx, repo.ID, private, rows, closed, s.now().UTC()); err != nil {
		return err
	}
	// GitHub gives no alert without a token.
	if anonymous {
		return nil
	}
	return s.readAlerts(ctx, reader, repo, owner, name)
}

func accountKey(repo models.GitRepository) string {
	if repo.AccountID == nil {
		return ""
	}
	return *repo.AccountID
}

func (s *Service) readAlerts(ctx context.Context, reader gitprovider.PullRequestReader, repo models.GitRepository, owner, name string) error {
	alerts, err := reader.ListDependencyAlerts(ctx, owner, name)
	state := models.GitAlertsActive
	switch {
	case errors.Is(err, gitprovider.ErrAlertsDisabled):
		state = models.GitAlertsDisabled
	case err != nil && reasonOf(err) == models.GitReasonForbidden:
		state = models.GitAlertsRefused
	case err != nil:
		return err
	}
	out := make([]models.GitDependencyAlert, len(alerts))
	for i, a := range alerts {
		out[i] = models.GitDependencyAlert{
			Number: a.Number, Ecosystem: bounded(a.Ecosystem, 32), Package: bounded(a.Package, maxPackage),
			ManifestPath: bounded(a.ManifestPath, 500), Scope: bounded(a.Scope, 16), Severity: bounded(a.Severity, 16),
			Identifiers: a.Identifiers, Summary: bounded(a.Summary, 1000), VulnerableRange: bounded(a.VulnerableRange, 255),
			FixedVersion: bounded(a.FixedVersion, maxVersion), CreatedAt: a.CreatedAt,
		}
	}
	return s.repo.SaveGitAlerts(ctx, repo.ID, state, out)
}

// row prepares one open pull request to be stored.
func (s *Service) row(ctx context.Context, reader gitprovider.PullRequestReader, owner, name string,
	p gitprovider.PullRequest, known database.GitStoredPull) database.GitPullRow {
	row := database.GitPullRow{
		GitPullRequest: models.GitPullRequest{
			Number: p.Number, Title: bounded(p.Title, 1000), Bot: p.AuthorIsBot,
			// REST writes "dependabot[bot]", GraphQL "dependabot".
			Author: bounded(strings.TrimSuffix(p.Author, "[bot]"), 100),
			Draft:  p.Draft, CIState: p.CIState, Mergeable: p.Mergeable, BaseRef: bounded(p.BaseRef, 255),
			HeadRef: bounded(p.HeadRef, 255), CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
			UpdatesRead: models.GitUpdatesNotApplicable,
			HeadSHA:     bounded(p.HeadSHA, 64),
		},
		Body: bounded(p.Body, maxBody),
	}
	row.BodyTruncated = len(p.Body) > maxBody
	if !IsDependabot(p.Author, p.AuthorIsBot) {
		return row
	}

	commit := p.CommitMessage
	// The REST listing has no commit: one request, only for a new commit.
	sameCommit := known.HeadSHA == p.HeadSHA && len(known.Updates) > 0
	if commit == "" && !sameCommit {
		message, err := reader.FirstCommitMessage(ctx, owner, name, p.Number)
		if err != nil {
			slog.DebugContext(ctx, "pull requests: commit not read", slog.Any("err", err))
		}
		commit = message
	}
	// The whole text is read, before it is cut to be stored.
	updates, complete := ParseUpdates(p.HeadRef, p.Title, p.Body, commit)
	row.UpdatesRead = models.GitUpdatesRead
	if !complete {
		row.UpdatesRead = models.GitUpdatesNotRead
	}
	for _, u := range updates {
		scope := u.Scope
		if commit == "" && sameCommit {
			for _, k := range known.Updates {
				if k.Package == u.Package {
					scope = k.Scope
				}
			}
		}
		row.Updates = append(row.Updates, models.GitDependencyUpdate{
			Ecosystem: u.Ecosystem, Package: bounded(u.Package, maxPackage), FromVersion: bounded(u.From, maxVersion),
			ToVersion: bounded(u.To, maxVersion), Scope: scope,
		})
	}
	return row
}
