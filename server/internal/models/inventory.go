package models

import "time"

// Kinds of inventory target.
const (
	InventoryTargetHost       = "host"
	InventoryTargetStandalone = "standalone"
	InventoryTargetProxmox    = "proxmox_node"
)

// Sections of an inventory, each read and dated on its own.
const (
	InventorySectionOS              = "os"
	InventorySectionKernel          = "kernel"
	InventorySectionReboot          = "reboot"
	InventorySectionSecurityUpdates = "security_updates"
	InventorySectionPackages        = "packages"
	InventorySectionDocker          = "docker"
	InventorySectionContainers      = "containers"
	InventorySectionApps            = "apps"
)

// State of a section reading.
const (
	InventoryOK            = "ok"
	InventoryUnknown       = "unknown"
	InventoryNotApplicable = "not_applicable"
)

// Kinds of component.
const (
	InventoryKindOS             = "os"
	InventoryKindKernel         = "kernel"
	InventoryKindPackage        = "package"
	InventoryKindSecurityUpdate = "security_update"
	InventoryKindRuntime        = "runtime"
	InventoryKindContainer      = "container"
	InventoryKindApp            = "app"
)

// State of a target's inventory as a whole. "current" qualifies the reading,
// not the machine: pending security updates are reported separately.
const (
	InventoryStatusCurrent    = "current"
	InventoryStatusIncomplete = "incomplete"
	InventoryStatusStale      = "stale"
	InventoryStatusSilent     = "silent"
	InventoryStatusNever      = "never"
)

// InventoryReport is the body of POST /api/agent/inventory. Contract pinned by
// protocol/agent_inventory.golden.json.
type InventoryReport struct {
	Schema       int                      `json:"schema"`
	AgentVersion string                   `json:"agent_version"`
	Sections     []InventorySectionReport `json:"sections"`
}

// InventorySectionReport is one section as read by the agent.
type InventorySectionReport struct {
	Name        string                     `json:"name"`
	Status      string                     `json:"status"`
	Reason      string                     `json:"reason,omitempty"`
	Source      string                     `json:"source"`
	CollectedAt time.Time                  `json:"collected_at"`
	Details     InventorySectionDetails    `json:"details"`
	Components  []InventoryComponentReport `json:"components,omitempty"`
}

// InventorySectionDetails holds the facts of a section that are not versions.
type InventorySectionDetails struct {
	RebootRequired *bool    `json:"reboot_required,omitempty"`
	RebootPackages []string `json:"reboot_packages,omitempty"`
	// ListsUpdatedAt is when the package lists were last refreshed: the pending
	// updates are only as fresh as they are.
	ListsUpdatedAt *time.Time `json:"lists_updated_at,omitempty"`
	// SharedKernel is set in a container, whose kernel is its host's.
	SharedKernel bool `json:"shared_kernel,omitempty"`
}

// InventoryComponentReport is one installed thing. An empty Version means
// unknown and comes with UnknownReason.
type InventoryComponentReport struct {
	Kind             string `json:"kind"`
	Scope            string `json:"scope,omitempty"` // container name for an app
	Name             string `json:"name"`
	Arch             string `json:"arch,omitempty"`
	Version          string `json:"version,omitempty"`
	UnknownReason    string `json:"unknown_reason,omitempty"`
	InstalledVersion string `json:"installed_version,omitempty"`
	Image            string `json:"image,omitempty"`
	Tag              string `json:"tag,omitempty"`
	Digest           string `json:"digest,omitempty"`
}

// InventoryComponent is a stored component. Version is nil when it is unknown;
// LastKnownVersion then says what it was, and LastKnownAt when.
type InventoryComponent struct {
	ID               int64      `json:"id"`
	TargetID         string     `json:"target_id"`
	TargetName       string     `json:"target_name,omitempty"`
	Section          string     `json:"section"`
	Kind             string     `json:"kind"`
	Scope            string     `json:"scope,omitempty"`
	Name             string     `json:"name"`
	Arch             string     `json:"arch,omitempty"`
	Version          *string    `json:"version"`
	UnknownReason    string     `json:"unknown_reason,omitempty"`
	InstalledVersion string     `json:"installed_version,omitempty"`
	Image            string     `json:"image,omitempty"`
	Tag              string     `json:"tag,omitempty"`
	Digest           string     `json:"digest,omitempty"`
	LastKnownVersion *string    `json:"last_known_version,omitempty"`
	LastKnownAt      *time.Time `json:"last_known_at,omitempty"`
	Source           string     `json:"source"`
	CollectedAt      time.Time  `json:"collected_at"`
	FirstSeenAt      time.Time  `json:"first_seen_at"`
	ChangedAt        time.Time  `json:"changed_at"`
}

// InventorySection is the stored state of a section.
type InventorySection struct {
	Name        string                  `json:"name"`
	Status      string                  `json:"status"`
	Reason      string                  `json:"reason,omitempty"`
	Source      string                  `json:"source"`
	Details     InventorySectionDetails `json:"details"`
	CollectedAt time.Time               `json:"collected_at"`
	ReceivedAt  time.Time               `json:"received_at"`
	LastOKAt    *time.Time              `json:"last_ok_at,omitempty"`
	Components  int                     `json:"components"`
	Unknown     int                     `json:"unknown"`
}

// InventoryIssue says why a target is not "current": a section, or a component
// of it, that could not be read or is too old.
type InventoryIssue struct {
	Section string `json:"section"`
	Name    string `json:"name,omitempty"`
	Problem string `json:"problem"` // unknown | stale | missing
	Reason  string `json:"reason,omitempty"`
}

// InventoryTarget is the overview of one target.
type InventoryTarget struct {
	ID              string           `json:"id"`
	Kind            string           `json:"kind"`
	Name            string           `json:"name"`
	Status          string           `json:"status"`
	Issues          []InventoryIssue `json:"issues"`
	OS              *string          `json:"os"`
	Kernel          *string          `json:"kernel"`
	SharedKernel    bool             `json:"shared_kernel"`
	RebootRequired  *bool            `json:"reboot_required"`
	SecurityUpdates *int             `json:"security_updates"`
	// SecurityUpdatesIncomplete: the host has apt repositories that cannot be
	// relied on, so the count may be lower than reality.
	SecurityUpdatesIncomplete bool               `json:"security_updates_incomplete,omitempty"`
	Packages                  int                `json:"packages"`
	Containers                int                `json:"containers"`
	AgentVersion              string             `json:"agent_version,omitempty"`
	CollectedAt               *time.Time         `json:"collected_at"` // oldest section
	LastContactAt             *time.Time         `json:"last_contact_at"`
	Sections                  []InventorySection `json:"sections,omitempty"`
}

// InventoryChange is one recorded difference between two readings.
type InventoryChange struct {
	ID         int64     `json:"id"`
	TargetID   string    `json:"target_id"`
	TargetName string    `json:"target_name"`
	Change     string    `json:"change"` // added | removed | updated | unknown | known
	Kind       string    `json:"kind"`
	Scope      string    `json:"scope,omitempty"`
	Name       string    `json:"name"`
	OldVersion *string   `json:"old_version"`
	NewVersion *string   `json:"new_version"`
	OldTag     string    `json:"old_tag,omitempty"`
	NewTag     string    `json:"new_tag,omitempty"`
	OldDigest  string    `json:"old_digest,omitempty"`
	NewDigest  string    `json:"new_digest,omitempty"`
	Reason     string    `json:"reason,omitempty"`
	DetectedAt time.Time `json:"detected_at"`
}

// InventoryAgent is the enrolment state of a target that receives pushes.
type InventoryAgent struct {
	TargetID      string     `json:"target_id"`
	Kind          string     `json:"kind"`
	Name          string     `json:"name"`
	AgentVersion  string     `json:"agent_version,omitempty"`
	TokenPrefix   string     `json:"token_prefix,omitempty"` // empty = no active token
	TokenCreated  *time.Time `json:"token_created_at,omitempty"`
	LastUsedAt    *time.Time `json:"last_used_at,omitempty"`
	LastUsedIP    string     `json:"last_used_ip,omitempty"`
	EnrollBlocked bool       `json:"enroll_blocked"`
}

// InventoryAgentCreate registers a machine whose agent only sends its inventory.
type InventoryAgentCreate struct {
	Name string `json:"name" binding:"required"`
}

// InventoryTokenCreated carries a new token, shown once.
type InventoryTokenCreated struct {
	TargetID string `json:"target_id"`
	Token    string `json:"token"`
}

// InventoryPage is one page of components. NextCursor is empty on the last one.
type InventoryPage struct {
	Items      []InventoryComponent `json:"items"`
	NextCursor string               `json:"next_cursor,omitempty"`
}

// InventoryChangePage is one page of changes, newest first.
type InventoryChangePage struct {
	Items      []InventoryChange `json:"items"`
	NextCursor string            `json:"next_cursor,omitempty"`
}

// InventoryUncovered names a target where the absence of a component cannot be
// asserted, because the sections that would list it are missing or unreadable.
type InventoryUncovered struct {
	TargetID string `json:"target_id"`
	Name     string `json:"name"`
	Status   string `json:"status"`
	Reason   string `json:"reason"`
}

// InventorySearchResult separates "not found" from "not read".
type InventorySearchResult struct {
	Items      []InventoryComponent `json:"items"`
	NextCursor string               `json:"next_cursor,omitempty"`
	Uncovered  []InventoryUncovered `json:"uncovered"`
}
