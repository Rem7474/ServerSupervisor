package models

import (
	"strconv"
	"time"
)

// ========== Pull requests ==========

// Kinds of a GitHub connection.
const (
	GitAccountApp   = "github_app"
	GitAccountToken = "token"
)

// Why GitHub could not be read, for an account or a repository.
const (
	GitReasonUnauthorized = "unauthorized"
	GitReasonForbidden    = "forbidden"
	GitReasonNotFound     = "not_found"
	GitReasonRateLimited  = "rate_limited"
	GitReasonUninstalled  = "uninstalled"
	GitReasonUnreachable  = "unreachable"
)

// State of the Dependabot alerts of a repository.
const (
	GitAlertsActive   = "active"
	GitAlertsDisabled = "disabled"
	GitAlertsRefused  = "refused"
	GitAlertsUnknown  = "unknown"
)

// How much of a dependency update could be read from its pull request.
const (
	GitUpdatesNotApplicable = "not_applicable"
	GitUpdatesRead          = "read"
	GitUpdatesNotRead       = "not_read"
)

// GitAccount is a connection to GitHub. Its credentials are never sent back.
type GitAccount struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
	// Installed is false while a GitHub App awaits its installation.
	Installed bool `json:"installed"`
	// ManageURL is where its repositories are chosen on GitHub; empty for a token.
	ManageURL       string     `json:"manage_url"`
	LastErrorReason string     `json:"last_error_reason"`
	LastErrorAt     *time.Time `json:"last_error_at"`
	LastSuccessAt   *time.Time `json:"last_success_at"`
}

// GitRepository is a tracked repository.
type GitRepository struct {
	ID string `json:"id"`
	// AccountID is null for a public repository read without a token.
	AccountID     *string `json:"account_id"`
	FullName      string  `json:"full_name"`
	Private       bool    `json:"private"`
	ClaudeVisible bool    `json:"claude_visible"`
	HTMLURL       string  `json:"html_url"`
	AlertsState   string  `json:"alerts_state"`
	// AlertsSettingsURL is where the alerts are turned on, on GitHub.
	AlertsSettingsURL string     `json:"alerts_settings_url"`
	LastReadAt        *time.Time `json:"last_read_at"`
	LastErrorReason   string     `json:"last_error_reason"`
	LastErrorAt       *time.Time `json:"last_error_at"`
}

// GitDependencyUpdate is one package a pull request moves. An empty version is
// unknown.
type GitDependencyUpdate struct {
	Ecosystem   string `json:"ecosystem"`
	Package     string `json:"package"`
	FromVersion string `json:"from_version"`
	ToVersion   string `json:"to_version"`
	// Scope is production, development, indirect or unknown.
	Scope string `json:"scope"`
}

// GitPullRequest is a pull request of a tracked repository. Its texts are
// untrusted and shown as plain text.
type GitPullRequest struct {
	ID           int64  `json:"id"`
	RepositoryID string `json:"repository_id"`
	Repository   string `json:"repository"`
	Number       int    `json:"number"`
	Title        string `json:"title"`
	Author       string `json:"author"`
	Bot          bool   `json:"bot"`
	Draft        bool   `json:"draft"`
	// CIState is success, failure, pending, none or unknown.
	CIState string `json:"ci_state"`
	// Mergeable is mergeable, conflicting or unknown.
	Mergeable   string                `json:"mergeable"`
	State       string                `json:"state"`
	BaseRef     string                `json:"base_ref"`
	HeadRef     string                `json:"head_ref"`
	HTMLURL     string                `json:"html_url"`
	CreatedAt   time.Time             `json:"created_at"`
	UpdatedAt   time.Time             `json:"updated_at"`
	UpdatesRead string                `json:"updates_read"`
	Updates     []GitDependencyUpdate `json:"updates"`
	HeadSHA     string                `json:"head_sha"`
	// ClaudeVisible tells whether its repository is visible by Claude.
	ClaudeVisible bool `json:"claude_visible"`
	// ToExamine: an open dependency update of a visible repository, without an
	// examination of its current commit.
	ToExamine bool `json:"to_examine"`
	// Check is the latest examination, null before the first one.
	Check *GitPullCheck `json:"check"`
	// Priority is the highest one of the linked watch lines still open or to
	// check, empty without one.
	Priority string `json:"priority"`
}

// Results of an examination.
const (
	GitCheckFixes         = "fixes"
	GitCheckFixesPartly   = "fixes_partly"
	GitCheckNoneFound     = "none_found"
	GitCheckNotVerifiable = "not_verifiable"
)

// GitCheckResults lists the results of an examination.
var GitCheckResults = []string{GitCheckFixes, GitCheckFixesPartly, GitCheckNoneFound, GitCheckNotVerifiable}

// GitPullCheck is the latest examination of a pull request by an MCP client. Its
// reason is untrusted and shown as plain text.
type GitPullCheck struct {
	// HeadSHA is the commit that was examined.
	HeadSHA   string    `json:"head_sha"`
	Result    string    `json:"result"`
	Reason    string    `json:"reason"`
	CheckedAt time.Time `json:"checked_at"`
	CheckedBy string    `json:"checked_by"`
	// Outdated tells that the pull request changed since.
	Outdated bool `json:"outdated"`
}

// GitLinkedVulnerability is a line of the security watch linked to a pull
// request.
type GitLinkedVulnerability struct {
	ID          int64    `json:"id"`
	Product     string   `json:"product"`
	Identifiers []string `json:"identifiers"`
	Priority    string   `json:"priority"`
	Status      string   `json:"status"`
	// Accepted tells that the owner accepted the risk, and that this applies.
	Accepted bool `json:"accepted"`
}

// GitPullURL is the address of a pull request on GitHub.
func GitPullURL(repository string, number int) string {
	return "https://github.com/" + repository + "/pull/" + strconv.Itoa(number)
}

// GitDependencyAlert is an open Dependabot alert.
type GitDependencyAlert struct {
	Number          int       `json:"number"`
	Ecosystem       string    `json:"ecosystem"`
	Package         string    `json:"package"`
	ManifestPath    string    `json:"manifest_path"`
	Scope           string    `json:"scope"`
	Severity        string    `json:"severity"`
	Identifiers     []string  `json:"identifiers"`
	Summary         string    `json:"summary"`
	VulnerableRange string    `json:"vulnerable_range"`
	FixedVersion    string    `json:"fixed_version"`
	HTMLURL         string    `json:"html_url"`
	CreatedAt       time.Time `json:"created_at"`
}

// GitPullRequestDetail is one pull request with its text and the open alerts of
// its repository.
type GitPullRequestDetail struct {
	PullRequest   GitPullRequest       `json:"pull_request"`
	Body          string               `json:"body"`
	BodyTruncated bool                 `json:"body_truncated"`
	Alerts        []GitDependencyAlert `json:"alerts"`
	// Vulnerabilities are the watch lines linked to it.
	Vulnerabilities []GitLinkedVulnerability `json:"vulnerabilities"`
}

// GitOverview is the head of the pull requests page.
type GitOverview struct {
	Accounts     []GitAccount    `json:"accounts"`
	Repositories []GitRepository `json:"repositories"`
	Refreshing   bool            `json:"refreshing"`
	// PublicURL is the configured address of this instance, empty when it cannot
	// receive GitHub's answer.
	PublicURL string `json:"public_url"`
	// Waiting counts the pull requests to examine for more than two days; 0
	// while none was ever examined.
	Waiting int `json:"waiting"`
}

// GitRepositoryOption is a repository an account can read.
type GitRepositoryOption struct {
	FullName      string `json:"full_name"`
	Private       bool   `json:"private"`
	Tracked       bool   `json:"tracked"`
	ClaudeVisible bool   `json:"claude_visible"`
}

// GitRepositoryChoice is what the owner ticked for one repository. A null
// ClaudeVisible takes the default: visible when the repository is public.
type GitRepositoryChoice struct {
	FullName      string `json:"full_name"`
	Tracked       bool   `json:"tracked"`
	ClaudeVisible *bool  `json:"claude_visible"`
}

// GitRepositorySelection changes the repositories of an account. The ones it
// does not name are left as they are.
type GitRepositorySelection struct {
	Repositories []GitRepositoryChoice `json:"repositories"`
}

// GitRepositoryAdd tracks a repository by its address, with an existing account,
// a new token saved as an account, or neither for a public one.
type GitRepositoryAdd struct {
	URL       string `json:"url"`
	AccountID string `json:"account_id"`
	Token     string `json:"token"`
}

// GitRepositoryUpdate changes what is visible by Claude.
type GitRepositoryUpdate struct {
	ClaudeVisible bool `json:"claude_visible"`
}

// GitTokenUpdate replaces the token of an account.
type GitTokenUpdate struct {
	Token string `json:"token"`
}

// GitManifestStart is the form the browser posts to GitHub.
type GitManifestStart struct {
	ActionURL string `json:"action_url"`
	Manifest  string `json:"manifest"`
}

// GitConversionRequest is what GitHub sends back once the app is created.
type GitConversionRequest struct {
	Code  string `json:"code"`
	State string `json:"state"`
}

// GitConversionResult says where to install the app that was just created.
type GitConversionResult struct {
	InstallURL string `json:"install_url"`
}

// GitInstallationRequest is what GitHub sends back once the app is installed.
type GitInstallationRequest struct {
	InstallationID int64 `json:"installation_id"`
}

// GitInstallationResult names the account that was installed.
type GitInstallationResult struct {
	AccountID string `json:"account_id"`
}
