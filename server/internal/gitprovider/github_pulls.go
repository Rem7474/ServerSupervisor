package gitprovider

// Reading of pull requests and Dependabot alerts, and the authentication of a
// GitHub App. Credentials only ever go to the API the GitHub value was built
// for: redirects and pagination links to another origin are refused.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	githubAPIURL = "https://api.github.com"
	// maxResponse bounds one answer of the API.
	maxResponse = 32 << 20
	// maxRepoPages and maxPullPages bound a listing: 1,000 repositories and 500
	// open pull requests.
	maxRepoPages = 10
	maxPullPages = 10
	pullPageSize = 50
	maxAlertPage = 10
)

// PullRequestReader reads repositories with one credential.
type PullRequestReader interface {
	// ListRepositories lists what the credential can read, up to 1,000.
	ListRepositories(ctx context.Context) ([]RemoteRepository, error)
	GetRepository(ctx context.Context, owner, name string) (RemoteRepository, error)
	// ListOpenPullRequests lists the open pull requests. complete is false when
	// some are missing from the list.
	ListOpenPullRequests(ctx context.Context, owner, name string) (pulls []PullRequest, complete bool, err error)
	// GetPullRequestState tells whether a pull request is open, closed or merged.
	GetPullRequestState(ctx context.Context, owner, name string, number int) (state string, closedAt *time.Time, err error)
	// FirstCommitMessage returns the message of the first commit.
	FirstCommitMessage(ctx context.Context, owner, name string, number int) (string, error)
	// ListDependencyAlerts lists the open Dependabot alerts. It returns
	// ErrAlertsDisabled when the repository has them off.
	ListDependencyAlerts(ctx context.Context, owner, name string) ([]DependencyAlert, error)
}

// RemoteRepository is a repository as GitHub describes it.
type RemoteRepository struct {
	Owner, Name string
	Private     bool
}

// PullRequest is an open pull request.
type PullRequest struct {
	Number               int
	Title, Body, HTMLURL string
	Author               string
	AuthorIsBot, Draft   bool
	BaseRef, HeadRef     string
	HeadSHA              string
	CIState, Mergeable   string
	CreatedAt, UpdatedAt time.Time
	// CommitMessage is that of the first commit; empty when the listing does not
	// carry it (see FirstCommitMessage).
	CommitMessage string
}

// DependencyAlert is an open Dependabot alert.
type DependencyAlert struct {
	Number                        int
	Ecosystem, Package            string
	ManifestPath, Scope, Severity string
	Identifiers                   []string
	Summary                       string
	VulnerableRange, FixedVersion string
	CreatedAt                     time.Time
}

// ErrAlertsDisabled means the repository does not have Dependabot alerts.
var ErrAlertsDisabled = errors.New("dependabot alerts are disabled")

// RateLimitError means GitHub refuses any request until Reset.
type RateLimitError struct{ Reset time.Time }

func (e *RateLimitError) Error() string {
	return "GitHub rate limit reached until " + e.Reset.UTC().Format(time.RFC3339)
}

// GitHub talks to one GitHub API.
type GitHub struct {
	api  string
	http *http.Client
}

// NewGitHub talks to api.github.com.
func NewGitHub() *GitHub { return NewGitHubAt(githubAPIURL, nil) }

// NewGitHubAt talks to the API at base, for tests.
func NewGitHubAt(base string, transport http.RoundTripper) *GitHub {
	g := &GitHub{api: strings.TrimRight(base, "/")}
	g.http = &http.Client{
		Timeout:   30 * time.Second,
		Transport: transport,
		// A renamed repository redirects within the API.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 || !g.sameOrigin(req.URL) {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
	return g
}

func (g *GitHub) sameOrigin(u *url.URL) bool {
	base, err := url.Parse(g.api)
	return err == nil && u.Scheme == base.Scheme && u.Host == base.Host
}

// do sends one request. auth is the Authorization header, empty for an
// anonymous one. A status other than 2xx is an *APIError or a *RateLimitError;
// message is then GitHub's own.
func (g *GitHub) do(ctx context.Context, method, target, auth string, in, out any) (header http.Header, message string, err error) {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return nil, "", err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, "", err
	}
	if !g.sameOrigin(req.URL) {
		return nil, "", errors.New("refusing to leave the GitHub API")
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "ServerSupervisor/1.0")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := g.http.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	limited := io.LimitReader(resp.Body, maxResponse)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var e struct {
			Message string `json:"message"`
		}
		_ = json.NewDecoder(limited).Decode(&e)
		if reset, ok := rateLimitReset(resp.StatusCode, resp.Header, e.Message); ok {
			return resp.Header, e.Message, &RateLimitError{Reset: reset}
		}
		return resp.Header, e.Message, githubAPIError(resp.StatusCode)
	}
	if out != nil {
		if err := json.NewDecoder(limited).Decode(out); err != nil {
			return nil, "", fmt.Errorf("unreadable GitHub answer: %w", err)
		}
	}
	return resp.Header, "", nil
}

func rateLimitReset(status int, h http.Header, message string) (time.Time, bool) {
	if status != http.StatusForbidden && status != http.StatusTooManyRequests {
		return time.Time{}, false
	}
	if after, err := strconv.Atoi(h.Get("Retry-After")); err == nil {
		return time.Now().Add(time.Duration(after) * time.Second), true
	}
	exhausted := h.Get("X-RateLimit-Remaining") == "0"
	if !exhausted && status != http.StatusTooManyRequests && !strings.Contains(strings.ToLower(message), "rate limit") {
		return time.Time{}, false
	}
	if unix, err := strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64); err == nil && exhausted {
		return time.Unix(unix, 0), true
	}
	return time.Now().Add(time.Minute), true
}

// nextPage returns the rel="next" link of a listing.
func nextPage(h http.Header) string {
	for _, part := range strings.Split(h.Get("Link"), ",") {
		target, rel, ok := strings.Cut(part, ";")
		if ok && strings.Contains(rel, `rel="next"`) {
			return strings.Trim(strings.TrimSpace(target), "<>")
		}
	}
	return ""
}

// ── GitHub App ───────────────────────────────────────────────────────────────

// AppCredentials is what the manifest conversion gives, once.
type AppCredentials struct {
	ID         int64
	Slug       string
	Owner      string
	PrivateKey string
}

// ConvertManifest exchanges the code of the manifest flow.
func (g *GitHub) ConvertManifest(ctx context.Context, code string) (AppCredentials, error) {
	var out struct {
		ID    int64  `json:"id"`
		Slug  string `json:"slug"`
		PEM   string `json:"pem"`
		Owner struct {
			Login string `json:"login"`
		} `json:"owner"`
	}
	_, _, err := g.do(ctx, http.MethodPost, g.api+"/app-manifests/"+url.PathEscape(code)+"/conversions", "", nil, &out)
	if err != nil {
		return AppCredentials{}, err
	}
	if out.ID == 0 || out.Slug == "" || out.PEM == "" {
		return AppCredentials{}, errors.New("incomplete GitHub App answer")
	}
	return AppCredentials{ID: out.ID, Slug: out.Slug, Owner: out.Owner.Login, PrivateKey: out.PEM}, nil
}

// appAuth signs the short-lived token a GitHub App authenticates itself with.
func appAuth(appID int64, privateKey string) (string, error) {
	key, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(privateKey))
	if err != nil {
		return "", errors.New("unreadable GitHub App key")
	}
	now := time.Now()
	signed, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.RegisteredClaims{
		Issuer: strconv.FormatInt(appID, 10),
		// A minute back, for a clock ahead of GitHub's.
		IssuedAt:  jwt.NewNumericDate(now.Add(-time.Minute)),
		ExpiresAt: jwt.NewNumericDate(now.Add(9 * time.Minute)),
	}).SignedString(key)
	if err != nil {
		return "", err
	}
	return "Bearer " + signed, nil
}

type installation struct {
	ID    int64 `json:"id"`
	AppID int64 `json:"app_id"`
}

// CheckInstallation asks GitHub whether id is an installation of this app.
func (g *GitHub) CheckInstallation(ctx context.Context, appID int64, privateKey string, id int64) (bool, error) {
	auth, err := appAuth(appID, privateKey)
	if err != nil {
		return false, err
	}
	var out installation
	_, _, err = g.do(ctx, http.MethodGet, g.api+"/app/installations/"+strconv.FormatInt(id, 10), auth, nil, &out)
	if isNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return out.ID == id && out.AppID == appID, nil
}

// FindInstallation returns the first installation of the app, 0 without one. A
// private app has at most one.
func (g *GitHub) FindInstallation(ctx context.Context, appID int64, privateKey string) (int64, error) {
	auth, err := appAuth(appID, privateKey)
	if err != nil {
		return 0, err
	}
	var out []installation
	if _, _, err := g.do(ctx, http.MethodGet, g.api+"/app/installations?per_page=1", auth, nil, &out); err != nil {
		return 0, err
	}
	if len(out) == 0 {
		return 0, nil
	}
	return out[0].ID, nil
}

// InstallationReader reads with a token of the installation, created for this
// reader and valid one hour.
func (g *GitHub) InstallationReader(ctx context.Context, appID int64, privateKey string, installationID int64) (PullRequestReader, error) {
	auth, err := appAuth(appID, privateKey)
	if err != nil {
		return nil, err
	}
	var out struct {
		Token string `json:"token"`
	}
	target := g.api + "/app/installations/" + strconv.FormatInt(installationID, 10) + "/access_tokens"
	if _, _, err := g.do(ctx, http.MethodPost, target, auth, nil, &out); err != nil {
		return nil, err
	}
	return &githubReader{gh: g, auth: "Bearer " + out.Token, installation: true}, nil
}

// TokenReader reads with a personal token, or anonymously when it is empty.
func (g *GitHub) TokenReader(token string) PullRequestReader {
	r := &githubReader{gh: g}
	if token != "" {
		r.auth = "Bearer " + token
	}
	return r
}

// Login returns the account a personal token belongs to.
func (g *GitHub) Login(ctx context.Context, token string) (string, error) {
	var out struct {
		Login string `json:"login"`
	}
	_, _, err := g.do(ctx, http.MethodGet, g.api+"/user", "Bearer "+token, nil, &out)
	return out.Login, err
}

// ── Reading ──────────────────────────────────────────────────────────────────

type githubReader struct {
	gh           *GitHub
	auth         string
	installation bool
}

func (r *githubReader) get(ctx context.Context, target string, out any) (http.Header, string, error) {
	return r.gh.do(ctx, http.MethodGet, target, r.auth, nil, out)
}

func (r *githubReader) repoURL(owner, name string) string {
	return r.gh.api + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name)
}

type restRepository struct {
	Name    string `json:"name"`
	Private bool   `json:"private"`
	Owner   struct {
		Login string `json:"login"`
	} `json:"owner"`
}

func (r restRepository) remote() RemoteRepository {
	return RemoteRepository{Owner: r.Owner.Login, Name: r.Name, Private: r.Private}
}

func (r *githubReader) ListRepositories(ctx context.Context) ([]RemoteRepository, error) {
	next := r.gh.api + "/user/repos?per_page=100&sort=full_name"
	if r.installation {
		next = r.gh.api + "/installation/repositories?per_page=100"
	}
	out := []RemoteRepository{}
	for page := 0; next != "" && page < maxRepoPages; page++ {
		var list []restRepository
		var target any = &list
		var wrapped struct {
			Repositories []restRepository `json:"repositories"`
		}
		if r.installation {
			target = &wrapped
		}
		header, _, err := r.get(ctx, next, target)
		if err != nil {
			return nil, err
		}
		for _, repo := range append(list, wrapped.Repositories...) {
			out = append(out, repo.remote())
		}
		next = nextPage(header)
	}
	return out, nil
}

func (r *githubReader) GetRepository(ctx context.Context, owner, name string) (RemoteRepository, error) {
	var out restRepository
	if _, _, err := r.get(ctx, r.repoURL(owner, name), &out); err != nil {
		return RemoteRepository{}, err
	}
	return out.remote(), nil
}

const pullsQuery = `query($owner: String!, $name: String!, $after: String) {
  repository(owner: $owner, name: $name) {
    pullRequests(states: OPEN, first: %d, after: $after, orderBy: {field: CREATED_AT, direction: DESC}) {
      pageInfo { hasNextPage endCursor }
      nodes {
        number title body url isDraft mergeable createdAt updatedAt baseRefName headRefName headRefOid
        author { login __typename }
        firstCommit: commits(first: 1) { nodes { commit { message } } }
        lastCommit: commits(last: 1) { nodes { commit { statusCheckRollup { state } } } }
      }
    }
  }
}`

type graphPull struct {
	Number      int       `json:"number"`
	Title       string    `json:"title"`
	Body        string    `json:"body"`
	URL         string    `json:"url"`
	IsDraft     bool      `json:"isDraft"`
	Mergeable   string    `json:"mergeable"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	BaseRefName string    `json:"baseRefName"`
	HeadRefName string    `json:"headRefName"`
	HeadRefOid  string    `json:"headRefOid"`
	// Author is null once the account is deleted.
	Author *struct {
		Login    string `json:"login"`
		Typename string `json:"__typename"`
	} `json:"author"`
	FirstCommit graphCommits `json:"firstCommit"`
	LastCommit  graphCommits `json:"lastCommit"`
}

type graphCommits struct {
	Nodes []struct {
		Commit struct {
			Message           string `json:"message"`
			StatusCheckRollup *struct {
				State string `json:"state"`
			} `json:"statusCheckRollup"`
		} `json:"commit"`
	} `json:"nodes"`
}

type graphError struct {
	Type    string `json:"type"`
	Path    []any  `json:"path"`
	Message string `json:"message"`
}

// graphFailure sorts the errors of an answer. A credential without the right to
// read the checks still gets the rest: ciRefused is then true.
func graphFailure(errs []graphError) (ciRefused bool, err error) {
	for _, e := range errs {
		switch {
		case e.Type == "RATE_LIMITED":
			return false, &RateLimitError{Reset: time.Now().Add(15 * time.Minute)}
		case pathHas(e.Path, "statusCheckRollup"):
			ciRefused = true
		case e.Type == "NOT_FOUND":
			return false, githubAPIError(http.StatusNotFound)
		case e.Type == "FORBIDDEN":
			return false, githubAPIError(http.StatusForbidden)
		default:
			return false, errors.New("GitHub GraphQL error: " + e.Message)
		}
	}
	return ciRefused, nil
}

func pathHas(path []any, name string) bool {
	for _, p := range path {
		if p == name {
			return true
		}
	}
	return false
}

var ciStates = map[string]string{
	"SUCCESS": "success", "FAILURE": "failure", "ERROR": "failure", "PENDING": "pending", "EXPECTED": "pending",
}

func (p graphPull) pull(ciRefused bool) PullRequest {
	out := PullRequest{
		Number: p.Number, Title: p.Title, Body: p.Body, HTMLURL: p.URL, Draft: p.IsDraft,
		BaseRef: p.BaseRefName, HeadRef: p.HeadRefName, HeadSHA: p.HeadRefOid,
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt, CIState: "none", Mergeable: "unknown",
	}
	switch p.Mergeable {
	case "MERGEABLE":
		out.Mergeable = "mergeable"
	case "CONFLICTING":
		out.Mergeable = "conflicting"
	}
	if p.Author != nil {
		out.Author, out.AuthorIsBot = p.Author.Login, p.Author.Typename == "Bot"
	}
	if n := p.FirstCommit.Nodes; len(n) > 0 {
		out.CommitMessage = n[0].Commit.Message
	}
	if n := p.LastCommit.Nodes; len(n) > 0 && n[0].Commit.StatusCheckRollup != nil {
		out.CIState = ciStates[n[0].Commit.StatusCheckRollup.State]
	}
	if out.CIState == "" || out.CIState == "none" && ciRefused {
		out.CIState = "unknown"
	}
	return out
}

func (r *githubReader) ListOpenPullRequests(ctx context.Context, owner, name string) ([]PullRequest, bool, error) {
	// The GraphQL API refuses anonymous requests.
	if r.auth == "" {
		return r.listPullsREST(ctx, owner, name)
	}
	out := []PullRequest{}
	var after *string
	for range maxPullPages {
		var answer struct {
			Data struct {
				Repository *struct {
					PullRequests *struct {
						PageInfo struct {
							HasNextPage bool   `json:"hasNextPage"`
							EndCursor   string `json:"endCursor"`
						} `json:"pageInfo"`
						Nodes []*graphPull `json:"nodes"`
					} `json:"pullRequests"`
				} `json:"repository"`
			} `json:"data"`
			Errors []graphError `json:"errors"`
		}
		query := map[string]any{
			"query":     fmt.Sprintf(pullsQuery, pullPageSize),
			"variables": map[string]any{"owner": owner, "name": name, "after": after},
		}
		if _, _, err := r.gh.do(ctx, http.MethodPost, r.gh.api+"/graphql", r.auth, query, &answer); err != nil {
			return nil, false, err
		}
		ciRefused, err := graphFailure(answer.Errors)
		if err != nil {
			return nil, false, err
		}
		if answer.Data.Repository == nil || answer.Data.Repository.PullRequests == nil {
			return nil, false, errors.New("GitHub GraphQL answer without pull requests")
		}
		list := answer.Data.Repository.PullRequests
		for _, p := range list.Nodes {
			if p == nil {
				return nil, false, errors.New("GitHub GraphQL answer with a missing pull request")
			}
			out = append(out, p.pull(ciRefused))
		}
		if !list.PageInfo.HasNextPage {
			return out, true, nil
		}
		after = &list.PageInfo.EndCursor
	}
	return out, false, nil
}

type restPull struct {
	Number    int        `json:"number"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	HTMLURL   string     `json:"html_url"`
	Draft     bool       `json:"draft"`
	State     string     `json:"state"`
	Merged    bool       `json:"merged"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	ClosedAt  *time.Time `json:"closed_at"`
	User      *struct {
		Login string `json:"login"`
		Type  string `json:"type"`
	} `json:"user"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
	Head struct {
		Ref string `json:"ref"`
		SHA string `json:"sha"`
	} `json:"head"`
}

// listPullsREST leaves the CI and the conflicts unknown: they would cost two
// requests per pull request, out of the 60 an hour of an anonymous reader.
func (r *githubReader) listPullsREST(ctx context.Context, owner, name string) ([]PullRequest, bool, error) {
	next := r.repoURL(owner, name) + "/pulls?state=open&per_page=100"
	out := []PullRequest{}
	for page := 0; next != ""; page++ {
		if page == maxPullPages/2 {
			return out, false, nil
		}
		var list []restPull
		header, _, err := r.get(ctx, next, &list)
		if err != nil {
			return nil, false, err
		}
		for _, p := range list {
			pull := PullRequest{
				Number: p.Number, Title: p.Title, Body: p.Body, HTMLURL: p.HTMLURL, Draft: p.Draft,
				BaseRef: p.Base.Ref, HeadRef: p.Head.Ref, HeadSHA: p.Head.SHA,
				CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt, CIState: "unknown", Mergeable: "unknown",
			}
			if p.User != nil {
				pull.Author, pull.AuthorIsBot = p.User.Login, p.User.Type == "Bot"
			}
			out = append(out, pull)
		}
		next = nextPage(header)
	}
	return out, true, nil
}

func (r *githubReader) GetPullRequestState(ctx context.Context, owner, name string, number int) (string, *time.Time, error) {
	var p restPull
	if _, _, err := r.get(ctx, r.repoURL(owner, name)+"/pulls/"+strconv.Itoa(number), &p); err != nil {
		return "", nil, err
	}
	if p.Merged {
		return "merged", p.ClosedAt, nil
	}
	return p.State, p.ClosedAt, nil
}

func (r *githubReader) FirstCommitMessage(ctx context.Context, owner, name string, number int) (string, error) {
	var list []struct {
		Commit struct {
			Message string `json:"message"`
		} `json:"commit"`
	}
	target := r.repoURL(owner, name) + "/pulls/" + strconv.Itoa(number) + "/commits?per_page=1"
	if _, _, err := r.get(ctx, target, &list); err != nil || len(list) == 0 {
		return "", err
	}
	return list[0].Commit.Message, nil
}

func (r *githubReader) ListDependencyAlerts(ctx context.Context, owner, name string) ([]DependencyAlert, error) {
	next := r.repoURL(owner, name) + "/dependabot/alerts?state=open&per_page=100"
	out := []DependencyAlert{}
	for page := 0; next != "" && page < maxAlertPage; page++ {
		var list []struct {
			Number     int       `json:"number"`
			CreatedAt  time.Time `json:"created_at"`
			Dependency struct {
				Package struct {
					Ecosystem string `json:"ecosystem"`
					Name      string `json:"name"`
				} `json:"package"`
				ManifestPath string `json:"manifest_path"`
				Scope        string `json:"scope"`
			} `json:"dependency"`
			Advisory struct {
				Summary     string `json:"summary"`
				Identifiers []struct {
					Value string `json:"value"`
				} `json:"identifiers"`
			} `json:"security_advisory"`
			Vulnerability struct {
				Severity string `json:"severity"`
				Range    string `json:"vulnerable_version_range"`
				Patched  *struct {
					Identifier string `json:"identifier"`
				} `json:"first_patched_version"`
			} `json:"security_vulnerability"`
		}
		header, message, err := r.get(ctx, next, &list)
		if err != nil {
			m := strings.ToLower(message)
			if strings.Contains(m, "alerts are disabled") || strings.Contains(m, "not available for archived") {
				return nil, ErrAlertsDisabled
			}
			return nil, err
		}
		for _, a := range list {
			alert := DependencyAlert{
				Number: a.Number, CreatedAt: a.CreatedAt, Summary: a.Advisory.Summary,
				Ecosystem: a.Dependency.Package.Ecosystem, Package: a.Dependency.Package.Name,
				ManifestPath: a.Dependency.ManifestPath, Scope: a.Dependency.Scope,
				Severity: a.Vulnerability.Severity, VulnerableRange: a.Vulnerability.Range, Identifiers: []string{},
			}
			if a.Vulnerability.Patched != nil {
				alert.FixedVersion = a.Vulnerability.Patched.Identifier
			}
			for _, id := range a.Advisory.Identifiers {
				alert.Identifiers = append(alert.Identifiers, id.Value)
			}
			out = append(out, alert)
		}
		next = nextPage(header)
	}
	return out, nil
}
