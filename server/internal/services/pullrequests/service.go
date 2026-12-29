// Package pullrequests reads the pull requests and Dependabot alerts of the
// GitHub repositories the owner tracks, and keeps the connections that open
// them. Reading only: nothing is ever written to GitHub. Every text read is
// untrusted: it is bounded here and shown as plain text. A failed read keeps
// what was read before.
package pullrequests

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/config"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/gitprovider"
	"github.com/serversupervisor/server/internal/models"
)

const githubWeb = "https://github.com"

// Repository is the data-access port, satisfied by *database.DB.
type Repository interface {
	CreateGitAccount(ctx context.Context, a database.GitAccountFull) (string, error)
	ListGitAccounts(ctx context.Context) ([]database.GitAccountFull, error)
	GetGitAccount(ctx context.Context, id string) (*database.GitAccountFull, error)
	SetGitInstallation(ctx context.Context, id string, installationID int64) error
	SetGitAccountToken(ctx context.Context, id, token string) error
	SetGitAccountResult(ctx context.Context, id, reason string, at time.Time) error
	DeleteGitAccount(ctx context.Context, id string) error
	ListGitRepositories(ctx context.Context) ([]models.GitRepository, error)
	TrackGitRepository(ctx context.Context, accountID *string, owner, name string, private, claudeVisible bool) error
	SetGitRepositoryVisibility(ctx context.Context, id string, visible bool) (bool, error)
	DeleteGitRepository(ctx context.Context, id string) (bool, error)
	SetGitRepositoryError(ctx context.Context, id, reason string, at time.Time) error
	GitOpenPulls(ctx context.Context, repositoryID string) (map[int]database.GitStoredPull, error)
	SaveGitPulls(ctx context.Context, repositoryID string, private bool, open []database.GitPullRow,
		closed []database.GitClosedPull, at time.Time) error
	SaveGitAlerts(ctx context.Context, repositoryID, state string, alerts []models.GitDependencyAlert) error
	ListGitAlerts(ctx context.Context, repositoryID string) ([]models.GitDependencyAlert, error)
	ListGitPulls(ctx context.Context, id int64, claudeOnly bool) ([]database.GitPullRow, error)
	CountGitWaiting(ctx context.Context, before time.Time) (int, error)
	ListGitClaudeAlerts(ctx context.Context) (map[string][]models.GitDependencyAlert, error)
	InGitCheckTx(ctx context.Context, fn func(*database.GitCheckTx) error) error
	PurgeGitPulls(ctx context.Context, before time.Time) error
	CreateAuditLog(ctx context.Context, username, action, hostID, ipAddress, details, status string) (int64, error)
}

// Watch is what the security watch says about pull requests.
type Watch interface {
	// Linked returns, by pull request id, the lines linked to it.
	Linked(ctx context.Context) (map[int64][]models.GitLinkedVulnerability, error)
}

// Actor is who asks for a change, for the audit log. Client and GrantID name
// the MCP application and its authorization; both are empty for the web
// interface.
type Actor struct{ Username, ClientIP, Client, GrantID string }

// Service holds the pull request use-cases and the reading of GitHub.
type Service struct {
	repo  Repository
	watch Watch
	gh    *gitprovider.GitHub
	cfg   *config.Config
	now   func() time.Time

	mu sync.Mutex
	// states are the pending connections of GitHub Apps, by their state.
	states map[string]pendingState
	// blocked holds, per account ("" without one), when GitHub accepts requests
	// again after a rate limit.
	blocked                       map[string]time.Time
	refreshing, again, againForce bool
}

// NewService builds the service; gh is the GitHub API it reads.
func NewService(repo Repository, gh *gitprovider.GitHub, cfg *config.Config) *Service {
	return &Service{
		repo: repo, gh: gh, cfg: cfg, now: time.Now,
		states: map[string]pendingState{}, blocked: map[string]time.Time{},
	}
}

// LinkWatch lets the pull requests show the watch lines linked to them.
func (s *Service) LinkWatch(w Watch) { s.watch = w }

func (s *Service) linked(ctx context.Context) (map[int64][]models.GitLinkedVulnerability, error) {
	if s.watch == nil {
		return nil, nil
	}
	return s.watch.Linked(ctx)
}

// priority is the highest one of the lines still open or to check, without the
// accepted risks.
func priority(lines []models.GitLinkedVulnerability) string {
	out := ""
	for _, v := range lines {
		// "P0" sorts before "P1": a smaller value is a higher priority.
		if !v.Accepted && (v.Status == models.VulnOpen || v.Status == models.VulnToCheck) && (out == "" || v.Priority < out) {
			out = v.Priority
		}
	}
	return out
}

func (s *Service) audit(ctx context.Context, actor Actor, action, details string, err error) {
	status := "success"
	if err != nil {
		status = "failed"
	}
	if _, aerr := s.repo.CreateAuditLog(ctx, actor.Username, action, "", actor.ClientIP, details, status); aerr != nil {
		slog.ErrorContext(ctx, "pull requests: audit log not written", slog.String("action", action), slog.Any("err", aerr))
	}
}

func errAccountNotFound() error {
	return apperr.NotFound("GitHub connection not found").I18n(apperr.CodeGitAccountNotFound, nil)
}

func errRepositoryNotFound() error {
	return apperr.NotFound("repository not found").I18n(apperr.CodeGitRepositoryNotFound, nil)
}

// ── Reads ────────────────────────────────────────────────────────────────────

func manageURL(a database.GitAccountFull) string {
	if a.Kind != models.GitAccountApp {
		return ""
	}
	return githubWeb + "/apps/" + a.AppSlug + "/installations/new"
}

func public(a database.GitAccountFull) models.GitAccount {
	return models.GitAccount{
		ID: a.ID, Name: a.Name, Kind: a.Kind, ManageURL: manageURL(a),
		Installed:       a.Kind == models.GitAccountToken || a.InstallationID != 0,
		LastErrorReason: a.LastErrorReason, LastErrorAt: a.LastErrorAt, LastSuccessAt: a.LastSuccessAt,
	}
}

// Overview returns the connections and the tracked repositories.
func (s *Service) Overview(ctx context.Context) (*models.GitOverview, error) {
	accounts, err := s.repo.ListGitAccounts(ctx)
	if err != nil {
		return nil, err
	}
	repos, err := s.repo.ListGitRepositories(ctx)
	if err != nil {
		return nil, err
	}
	for i := range repos {
		repos[i].HTMLURL = githubWeb + "/" + repos[i].FullName
		repos[i].AlertsSettingsURL = repos[i].HTMLURL + "/settings/security_analysis"
	}
	out := &models.GitOverview{Accounts: []models.GitAccount{}, Repositories: repos, PublicURL: s.publicURL()}
	if out.Waiting, err = s.repo.CountGitWaiting(ctx, s.now().Add(-lateExamination)); err != nil {
		return nil, err
	}
	for _, a := range accounts {
		out.Accounts = append(out.Accounts, public(a))
	}
	s.mu.Lock()
	out.Refreshing = s.refreshing
	s.mu.Unlock()
	return out, nil
}

// List returns the open pull requests, newest first.
func (s *Service) List(ctx context.Context) ([]models.GitPullRequest, error) {
	rows, err := s.repo.ListGitPulls(ctx, 0, false)
	if err != nil {
		return nil, err
	}
	linked, err := s.linked(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.GitPullRequest, len(rows))
	for i, row := range rows {
		out[i] = row.GitPullRequest
		out[i].HTMLURL = models.GitPullURL(row.Repository, row.Number)
		out[i].Priority = priority(linked[row.ID])
	}
	return out, nil
}

// Get returns one pull request with its text and the alerts of its repository.
func (s *Service) Get(ctx context.Context, id int64) (*models.GitPullRequestDetail, error) {
	notFound := apperr.NotFound("pull request not found").I18n(apperr.CodeGitPullNotFound, nil)
	if id <= 0 {
		return nil, notFound
	}
	rows, err := s.repo.ListGitPulls(ctx, id, false)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, notFound
	}
	row := rows[0]
	row.HTMLURL = models.GitPullURL(row.Repository, row.Number)
	linked, err := s.linked(ctx)
	if err != nil {
		return nil, err
	}
	row.Priority = priority(linked[row.ID])
	lines := append([]models.GitLinkedVulnerability{}, linked[row.ID]...)
	alerts, err := s.repo.ListGitAlerts(ctx, row.RepositoryID)
	if err != nil {
		return nil, err
	}
	for i := range alerts {
		alerts[i].HTMLURL = alertURL(row.Repository, alerts[i].Number)
	}
	return &models.GitPullRequestDetail{
		PullRequest: row.GitPullRequest, Body: row.Body, BodyTruncated: row.BodyTruncated, Alerts: alerts, Vulnerabilities: lines,
	}, nil
}

// ── Accounts and repositories ────────────────────────────────────────────────

func (s *Service) account(ctx context.Context, id string) (*database.GitAccountFull, error) {
	if uuid.Validate(id) != nil {
		return nil, errAccountNotFound()
	}
	a, err := s.repo.GetGitAccount(ctx, id)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, errAccountNotFound()
	}
	return a, nil
}

// DeleteAccount removes a connection and the repositories read with it.
func (s *Service) DeleteAccount(ctx context.Context, actor Actor, id string) error {
	a, err := s.account(ctx, id)
	if err != nil {
		return err
	}
	err = s.repo.DeleteGitAccount(ctx, id)
	s.audit(ctx, actor, "git_account_delete", fmt.Sprintf("name=%q kind=%s", a.Name, a.Kind), err)
	return err
}

// SetToken replaces the token of an account, once GitHub accepts it.
func (s *Service) SetToken(ctx context.Context, actor Actor, id, token string) error {
	a, err := s.account(ctx, id)
	if err != nil {
		return err
	}
	if a.Kind != models.GitAccountToken {
		return errAccountNotFound()
	}
	token = strings.TrimSpace(token)
	if _, err := s.login(ctx, token); err != nil {
		return err
	}
	err = s.repo.SetGitAccountToken(ctx, id, token)
	s.audit(ctx, actor, "git_account_token", fmt.Sprintf("name=%q", a.Name), err)
	if err == nil {
		s.unblock(id)
		s.TriggerRefresh(ctx)
	}
	return err
}

func (s *Service) storedByName(ctx context.Context) (map[string]models.GitRepository, error) {
	repos, err := s.repo.ListGitRepositories(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]models.GitRepository, len(repos))
	for _, r := range repos {
		out[strings.ToLower(r.FullName)] = r
	}
	return out, nil
}

func ownedBy(r models.GitRepository, accountID string) bool {
	return r.AccountID != nil && *r.AccountID == accountID
}

// listRemote asks GitHub what an account can read.
func (s *Service) listRemote(ctx context.Context, a *database.GitAccountFull) ([]gitprovider.RemoteRepository, error) {
	if s.cfg.DemoMode {
		return nil, errDemo()
	}
	reader, err := s.reader(ctx, a)
	if err == nil {
		var remote []gitprovider.RemoteRepository
		if remote, err = reader.ListRepositories(ctx); err == nil {
			s.accountResult(ctx, a.ID, "")
			return remote, nil
		}
	}
	s.accountResult(ctx, a.ID, reasonOf(err))
	return nil, githubError(ctx, err)
}

// Repositories lists what an account can read, with what is ticked. Those added
// by address, which the account does not list, come first.
func (s *Service) Repositories(ctx context.Context, accountID string) ([]models.GitRepositoryOption, error) {
	a, err := s.account(ctx, accountID)
	if err != nil {
		return nil, err
	}
	remote, err := s.listRemote(ctx, a)
	if err != nil {
		return nil, err
	}
	stored, err := s.storedByName(ctx)
	if err != nil {
		return nil, err
	}
	listed := map[string]bool{}
	options := []models.GitRepositoryOption{}
	for _, r := range remote {
		full := r.Owner + "/" + r.Name
		key := strings.ToLower(full)
		listed[key] = true
		o := models.GitRepositoryOption{FullName: full, Private: r.Private, ClaudeVisible: !r.Private}
		if st, ok := stored[key]; ok && ownedBy(st, accountID) {
			o.Tracked, o.ClaudeVisible = true, st.ClaudeVisible
		}
		options = append(options, o)
	}
	added := []models.GitRepositoryOption{}
	for key, st := range stored {
		if ownedBy(st, accountID) && !listed[key] {
			added = append(added, models.GitRepositoryOption{
				FullName: st.FullName, Private: st.Private, Tracked: true, ClaudeVisible: st.ClaudeVisible,
			})
		}
	}
	return append(added, options...), nil
}

// Select applies what the owner ticked for the repositories of an account.
func (s *Service) Select(ctx context.Context, actor Actor, accountID string, in models.GitRepositorySelection) error {
	a, err := s.account(ctx, accountID)
	if err != nil {
		return err
	}
	remote, err := s.listRemote(ctx, a)
	if err != nil {
		return err
	}
	stored, err := s.storedByName(ctx)
	if err != nil {
		return err
	}
	readable := make(map[string]gitprovider.RemoteRepository, len(remote))
	for _, r := range remote {
		readable[strings.ToLower(r.Owner+"/"+r.Name)] = r
	}

	var tracked, removed []string
	for _, c := range in.Repositories {
		key := strings.ToLower(c.FullName)
		st, isStored := stored[key]
		mine := isStored && ownedBy(st, accountID)
		if !c.Tracked {
			if mine {
				if _, err := s.repo.DeleteGitRepository(ctx, st.ID); err != nil {
					return err
				}
				removed = append(removed, st.FullName)
			}
			continue
		}
		r, ok := readable[key]
		if !ok {
			// Added by address: not listed, already checked when added.
			if !mine {
				return apperr.Validation("repository not readable by this account").I18n(apperr.CodeGitRepositoryUnreadable, nil)
			}
			owner, name, _ := strings.Cut(st.FullName, "/")
			r = gitprovider.RemoteRepository{Owner: owner, Name: name, Private: st.Private}
		}
		visible := !r.Private
		switch {
		case c.ClaudeVisible != nil:
			visible = *c.ClaudeVisible
		case isStored:
			visible = st.ClaudeVisible
		}
		if mine && st.ClaudeVisible == visible {
			continue
		}
		if err := s.repo.TrackGitRepository(ctx, &a.ID, r.Owner, r.Name, r.Private, visible); err != nil {
			return err
		}
		tracked = append(tracked, fmt.Sprintf("%s/%s(claude=%t)", r.Owner, r.Name, visible))
	}
	if len(tracked) == 0 && len(removed) == 0 {
		return nil
	}
	s.audit(ctx, actor, "git_repository_select", bounded(fmt.Sprintf("account=%q tracked=%q removed=%q",
		a.Name, strings.Join(tracked, " "), strings.Join(removed, " ")), 2000), nil)
	if len(tracked) > 0 {
		s.TriggerRefresh(ctx)
	}
	return nil
}

// SetVisibility changes whether a repository is visible by Claude.
func (s *Service) SetVisibility(ctx context.Context, actor Actor, id string, visible bool) error {
	if uuid.Validate(id) != nil {
		return errRepositoryNotFound()
	}
	found, err := s.repo.SetGitRepositoryVisibility(ctx, id, visible)
	if err != nil {
		return err
	}
	if !found {
		return errRepositoryNotFound()
	}
	s.audit(ctx, actor, "git_repository_update", fmt.Sprintf("id=%s claude=%t", id, visible), nil)
	return nil
}

// Remove stops tracking a repository.
func (s *Service) Remove(ctx context.Context, actor Actor, id string) error {
	if uuid.Validate(id) != nil {
		return errRepositoryNotFound()
	}
	repos, err := s.repo.ListGitRepositories(ctx)
	if err != nil {
		return err
	}
	for _, r := range repos {
		if r.ID != id {
			continue
		}
		_, err := s.repo.DeleteGitRepository(ctx, id)
		s.audit(ctx, actor, "git_repository_remove", fmt.Sprintf("repository=%q", r.FullName), err)
		return err
	}
	return errRepositoryNotFound()
}

func errDemo() error {
	return apperr.Conflict("not available in demo mode").I18n(apperr.CodeGitDemo, nil)
}

// githubError is what an action shows when GitHub could not do it. The cause
// holds no credential and only goes to the server log.
func githubError(ctx context.Context, err error) error {
	var known *apperr.Error
	if errors.As(err, &known) {
		return known
	}
	slog.WarnContext(ctx, "pull requests: GitHub request failed", slog.Any("err", err))
	switch reasonOf(err) {
	case models.GitReasonUninstalled:
		return apperr.Conflict("installation not finished").I18n(apperr.CodeGitNotInstalled, nil)
	case models.GitReasonRateLimited:
		return apperr.TooManyRequests("GitHub rate limit reached").I18n(apperr.CodeGitRateLimited, nil)
	case models.GitReasonUnauthorized, models.GitReasonForbidden, models.GitReasonNotFound:
		return apperr.Validation("GitHub refused the access").I18n(apperr.CodeGitRefused, nil)
	}
	return apperr.BadGateway("GitHub did not answer").I18n(apperr.CodeGitUnreachable, nil)
}

// bounded cuts s to max bytes on a character boundary, without the bytes a
// database refuses.
func bounded(s string, max int) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\x00", "")
	if len(s) <= max {
		return s
	}
	return strings.ToValidUTF8(s[:max], "")
}
