package models

import "time"

// ========== Security watch ==========

// Priorities of a vulnerability, most urgent first.
const (
	VulnP0 = "P0"
	VulnP1 = "P1"
	VulnP2 = "P2"
	VulnP3 = "P3"
)

// Statuses of a vulnerability, as written by the watch.
const (
	VulnOpen        = "open"
	VulnToCheck     = "to_check"
	VulnFixed       = "fixed"
	VulnNotAffected = "not_affected"
)

// VulnMachine is a machine a vulnerability concerns.
type VulnMachine struct {
	// HostID is the inventory id; null once the machine was deleted.
	HostID *string `json:"host_id"`
	Name   string  `json:"name"`
	// Kind is host, standalone or proxmox_node; empty once the machine was deleted.
	Kind             string `json:"kind"`
	InstalledVersion string `json:"installed_version"`
}

// Vulnerability is one line of the security watch. Its texts come from an MCP
// client that read web pages: they are untrusted and shown as plain text. An
// empty version is unknown.
type Vulnerability struct {
	ID          int64    `json:"id"`
	Identifiers []string `json:"identifiers"`
	Product     string   `json:"product"`
	// Location says where it is when that is not a supervised machine.
	Location         string        `json:"location"`
	Machines         []VulnMachine `json:"machines"`
	Priority         string        `json:"priority"`
	Status           string        `json:"status"`
	StatusReason     string        `json:"status_reason"`
	InstalledVersion string        `json:"installed_version"`
	FixedVersion     string        `json:"fixed_version"`
	Action           string        `json:"action"`
	Sources          []string      `json:"sources"`
	FirstSeenAt      time.Time     `json:"first_seen_at"`
	// UpdatedAt is the last real change; LastCheckedAt the last write, even an
	// identical one.
	UpdatedAt     time.Time  `json:"updated_at"`
	LastCheckedAt time.Time  `json:"last_checked_at"`
	ClosedAt      *time.Time `json:"closed_at"`
	// DueAt is null for P3, once closed and while Accepted.
	DueAt *time.Time `json:"due_at"`
	// Decision is the risk the owner accepted, null without one. A pass never
	// changes it.
	Decision *VulnDecision `json:"decision"`
	// Accepted tells that the decision applies: the line is open or to be checked,
	// its priority did not rise and the review date is not past. Otherwise the line
	// is among the open ones, with its decision still shown.
	Accepted bool `json:"accepted"`
	// OwnerComment is written by the owner only.
	OwnerComment   string     `json:"owner_comment"`
	OwnerUpdatedAt *time.Time `json:"owner_updated_at"`
	// PullRequests are those linked to the line. The reads of the watch leave
	// them out: whoever answers adds the ones its reader may see.
	PullRequests []VulnPullRequest `json:"pull_requests,omitempty"`
}

// VulnPullRequest is a pull request linked to a vulnerability. Its title is
// untrusted and shown as plain text.
type VulnPullRequest struct {
	ID         int64  `json:"id"`
	Repository string `json:"repository"`
	Number     int    `json:"number"`
	Title      string `json:"title"`
	// State is open, closed or merged.
	State   string `json:"state"`
	HTMLURL string `json:"html_url"`
}

// VulnDecision is a risk accepted by the owner.
type VulnDecision struct {
	AcceptedAt time.Time `json:"accepted_at"`
	AcceptedBy string    `json:"accepted_by"`
	Reason     string    `json:"reason"`
	// Priority is the one at the time of the decision.
	Priority string  `json:"priority"`
	ReviewOn *string `json:"review_on"` // YYYY-MM-DD, optional
	// PriorityRaised and ReviewDue say why the decision no longer applies.
	PriorityRaised bool `json:"priority_raised"`
	ReviewDue      bool `json:"review_due"`
}

// VulnDecisionUpdate accepts the risk of a vulnerability. Priority is the one
// that was shown: a different one in the database refuses the decision.
type VulnDecisionUpdate struct {
	Reason   string  `json:"reason"`
	Priority string  `json:"priority"`
	ReviewOn *string `json:"review_on"`
}

// VulnCommentUpdate replaces the owner's comment; empty removes it.
type VulnCommentUpdate struct {
	Comment string `json:"comment"`
}

// VulnCounts counts vulnerabilities that are open or to be checked, without the
// accepted ones.
type VulnCounts struct {
	P0 int `json:"p0"`
	P1 int `json:"p1"`
	P2 int `json:"p2"`
	P3 int `json:"p3"`
}

// VulnTarget counts the active lines of one machine of the inventory.
type VulnTarget struct {
	ID     string     `json:"id"`
	Counts VulnCounts `json:"counts"`
}

// VulnRun is one pass of the watch, at most one per day.
type VulnRun struct {
	RunDate string `json:"run_date"` // YYYY-MM-DD
	Verdict string `json:"verdict"`
	// NotVerified lists what the pass could not check.
	NotVerified []string `json:"not_verified"`
	// Counts are those at the time of the pass, P3 without a line of their own
	// included.
	Counts     VulnCounts `json:"counts"`
	RecordedAt time.Time  `json:"recorded_at"`
	RecordedBy string     `json:"recorded_by"`
}

// VulnSummary is the head of the security watch page.
type VulnSummary struct {
	LastRun *VulnRun `json:"last_run"`
	// Counts are the current ones. P3 adds those the last pass only counted.
	Counts VulnCounts `json:"counts"`
	// Accepted counts the accepted risks.
	Accepted int `json:"accepted"`
	// RecentlyClosed lists what was closed since the pass before the last one, so
	// that a line closed by mistake does not disappear unseen.
	RecentlyClosed []Vulnerability `json:"recently_closed"`
}

// VulnContext is what the owner writes about exposure. The watch reads it and
// can never change it.
type VulnContext struct {
	Body      string     `json:"body"`
	Version   int        `json:"version"`
	UpdatedAt *time.Time `json:"updated_at"`
	UpdatedBy string     `json:"updated_by"`
}

// VulnContextUpdate replaces the context. Version is the one that was read: a
// newer one in the database refuses the update.
type VulnContextUpdate struct {
	Body    string `json:"body"`
	Version int    `json:"version"`
}
