package pullrequests

// Connecting GitHub: the manifest flow of a GitHub App, and a repository added
// by its address. Secrets go from GitHub or the owner to the database, never
// back to the interface nor to a log.

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/gitprovider"
	"github.com/serversupervisor/server/internal/models"
)

const (
	stateTTL = 10 * time.Minute
	// maxStates bounds what repeated clicks can pile up.
	maxStates = 100
	pagePath  = "/settings/github"
)

type pendingState struct {
	user    string
	expires time.Time
}

var (
	codePattern  = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)
	slugPattern  = regexp.MustCompile(`^[A-Za-z0-9-]{1,100}$`)
	ownerPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}$`)
	namePattern  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
)

// publicURL is the configured address of the instance, where GitHub sends the
// browser back; empty when it cannot.
func (s *Service) publicURL() string {
	u, err := url.Parse(strings.TrimSpace(s.cfg.BaseURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" {
		return ""
	}
	return u.Scheme + "://" + u.Host + strings.TrimRight(u.EscapedPath(), "/")
}

// The permissions asked, all read-only.
var appPermissions = map[string]string{
	"metadata": "read", "contents": "read", "pull_requests": "read", "checks": "read", "statuses": "read",
	"vulnerability_alerts": "read",
}

// StartConnection prepares the form that creates a GitHub App: a private one,
// without webhook, reading only.
func (s *Service) StartConnection(_ context.Context, actor Actor) (*models.GitManifestStart, error) {
	base := s.publicURL()
	if base == "" {
		return nil, apperr.Conflict("no public address").I18n(apperr.CodeGitPublicURL, nil)
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	state := base64.RawURLEncoding.EncodeToString(raw)
	manifest, err := json.Marshal(map[string]any{
		// Names are unique on GitHub; the owner may change it there.
		"name":                "ServerSupervisor-" + hex.EncodeToString(raw[:3]),
		"url":                 base,
		"redirect_url":        base + pagePath,
		"setup_url":           base + pagePath,
		"setup_on_update":     true,
		"public":              false,
		"default_permissions": appPermissions,
		"default_events":      []string{},
	})
	if err != nil {
		return nil, err
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, p := range s.states {
		if !now.Before(p.expires) {
			delete(s.states, k)
		}
	}
	if len(s.states) >= maxStates {
		clear(s.states)
	}
	s.states[state] = pendingState{user: actor.Username, expires: now.Add(stateTTL)}
	return &models.GitManifestStart{
		ActionURL: githubWeb + "/settings/apps/new?state=" + state,
		Manifest:  string(manifest),
	}, nil
}

// takeState consumes a state: once, by the account that asked for it, in time.
func (s *Service) takeState(user, state string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.states[state]
	if !ok || p.user != user {
		return false
	}
	delete(s.states, state)
	return s.now().Before(p.expires)
}

// CompleteConnection exchanges the code GitHub sent back for the credentials of
// the new App, and returns where to install it.
func (s *Service) CompleteConnection(ctx context.Context, actor Actor, in models.GitConversionRequest) (*models.GitConversionResult, error) {
	if !s.takeState(actor.Username, in.State) || !codePattern.MatchString(in.Code) {
		return nil, apperr.Validation("expired or unknown state").I18n(apperr.CodeGitStateInvalid, nil)
	}
	if s.cfg.DemoMode {
		return nil, errDemo()
	}
	app, err := s.gh.ConvertManifest(ctx, in.Code)
	if err == nil && !slugPattern.MatchString(app.Slug) {
		err = fmt.Errorf("unexpected GitHub App name")
	}
	if err != nil {
		s.audit(ctx, actor, "git_account_create", "kind=github_app", err)
		return nil, githubError(ctx, err)
	}
	name := app.Owner
	if name == "" {
		name = app.Slug
	}
	account := database.GitAccountFull{
		Name: bounded(name, 120), Kind: models.GitAccountApp, AppID: app.ID, AppSlug: app.Slug, PrivateKey: app.PrivateKey,
	}
	_, err = s.repo.CreateGitAccount(ctx, account)
	s.audit(ctx, actor, "git_account_create", fmt.Sprintf("name=%q kind=github_app app=%q", account.Name, app.Slug), err)
	if err != nil {
		return nil, err
	}
	return &models.GitConversionResult{InstallURL: manageURL(account)}, nil
}

// CompleteInstallation records an installation, once GitHub confirms that it
// belongs to one of the Apps: the number comes from the address of the page.
func (s *Service) CompleteInstallation(ctx context.Context, actor Actor, installationID int64) (*models.GitInstallationResult, error) {
	if s.cfg.DemoMode {
		return nil, errDemo()
	}
	accounts, err := s.repo.ListGitAccounts(ctx)
	if err != nil {
		return nil, err
	}
	var failure error
	for _, a := range accounts {
		if a.Kind != models.GitAccountApp || installationID <= 0 {
			continue
		}
		ok, err := s.gh.CheckInstallation(ctx, a.AppID, a.PrivateKey, installationID)
		if err != nil {
			// An App deleted on GitHub must not hide the others.
			failure = err
			continue
		}
		if !ok {
			continue
		}
		if a.InstallationID != installationID {
			err = s.repo.SetGitInstallation(ctx, a.ID, installationID)
			s.audit(ctx, actor, "git_account_install", fmt.Sprintf("name=%q installation=%d", a.Name, installationID), err)
			if err != nil {
				return nil, err
			}
		}
		s.accountResult(ctx, a.ID, "")
		s.TriggerRefresh(ctx)
		return &models.GitInstallationResult{AccountID: a.ID}, nil
	}
	if failure != nil {
		return nil, githubError(ctx, failure)
	}
	slog.WarnContext(ctx, "pull requests: unknown installation refused", slog.Int64("installation_id", installationID))
	return nil, apperr.Validation("unknown installation").I18n(apperr.CodeGitInstallationUnknown, nil)
}

// parseRepositoryURL reads the address of a GitHub repository.
func parseRepositoryURL(raw string) (owner, name string, ok bool) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
		return "", "", false
	}
	if h := strings.ToLower(u.Host); h != "github.com" && h != "www.github.com" {
		return "", "", false
	}
	owner, name, found := strings.Cut(strings.Trim(u.Path, "/"), "/")
	name = strings.TrimSuffix(name, ".git")
	if !found || !ownerPattern.MatchString(owner) || !namePattern.MatchString(name) || name == "." || name == ".." {
		return "", "", false
	}
	return owner, name, true
}

// login checks a token with GitHub and returns whose it is.
func (s *Service) login(ctx context.Context, token string) (string, error) {
	invalid := apperr.Validation("token refused").I18n(apperr.CodeGitTokenInvalid, nil)
	if token == "" || len(token) > 255 || strings.ContainsFunc(token, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}) {
		return "", invalid
	}
	if s.cfg.DemoMode {
		return "", errDemo()
	}
	login, err := s.gh.Login(ctx, token)
	if err != nil {
		if reason := reasonOf(err); reason == models.GitReasonUnauthorized {
			return "", invalid
		}
		return "", githubError(ctx, err)
	}
	return login, nil
}

// AddRepository tracks a repository by its address.
func (s *Service) AddRepository(ctx context.Context, actor Actor, in models.GitRepositoryAdd) error {
	owner, name, ok := parseRepositoryURL(in.URL)
	if !ok {
		return apperr.Validation("not a GitHub repository address").I18n(apperr.CodeGitURLInvalid, nil)
	}
	token := strings.TrimSpace(in.Token)
	if token != "" && in.AccountID != "" {
		return apperr.Validation("an account or a token, not both").I18n(apperr.CodeGitAccessAmbiguous, nil)
	}
	stored, err := s.storedByName(ctx)
	if err != nil {
		return err
	}
	if _, ok := stored[strings.ToLower(owner+"/"+name)]; ok {
		return apperr.Conflict("already tracked").I18n(apperr.CodeGitRepositoryTracked, nil)
	}
	if s.cfg.DemoMode {
		return errDemo()
	}

	var accountID *string
	var reader gitprovider.PullRequestReader
	login := ""
	switch {
	case in.AccountID != "":
		a, err := s.account(ctx, in.AccountID)
		if err != nil {
			return err
		}
		if reader, err = s.reader(ctx, a); err != nil {
			s.accountResult(ctx, a.ID, reasonOf(err))
			return githubError(ctx, err)
		}
		accountID = &a.ID
	case token != "":
		if login, err = s.login(ctx, token); err != nil {
			return err
		}
		reader = s.gh.TokenReader(token)
	default:
		reader = s.gh.TokenReader("")
	}

	r, err := reader.GetRepository(ctx, owner, name)
	// An anonymous request must never open a private repository.
	if err == nil && r.Private && accountID == nil && token == "" {
		err = &gitprovider.APIError{Status: 404, Provider: "GitHub"}
	}
	if err != nil {
		if reason := reasonOf(err); reason == models.GitReasonNotFound || reason == models.GitReasonForbidden {
			return apperr.Validation("repository not readable").I18n(apperr.CodeGitRepositoryUnreadable, nil)
		}
		return githubError(ctx, err)
	}

	if token != "" {
		id, err := s.repo.CreateGitAccount(ctx, database.GitAccountFull{
			Name: bounded(login, 120), Kind: models.GitAccountToken, Token: token,
		})
		s.audit(ctx, actor, "git_account_create", fmt.Sprintf("name=%q kind=token", login), err)
		if err != nil {
			return err
		}
		s.accountResult(ctx, id, "")
		accountID = &id
	}
	err = s.repo.TrackGitRepository(ctx, accountID, r.Owner, r.Name, r.Private, !r.Private)
	s.audit(ctx, actor, "git_repository_add", fmt.Sprintf("repository=%q", r.Owner+"/"+r.Name), err)
	if err != nil {
		return err
	}
	s.TriggerRefresh(ctx)
	return nil
}
