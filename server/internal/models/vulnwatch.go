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
	// DueAt is null for P3 and once closed.
	DueAt *time.Time `json:"due_at"`
}

// VulnCounts counts vulnerabilities that are open or to be checked.
type VulnCounts struct {
	P0 int `json:"p0"`
	P1 int `json:"p1"`
	P2 int `json:"p2"`
	P3 int `json:"p3"`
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
