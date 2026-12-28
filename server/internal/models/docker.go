package models

import "time"

// ========== Docker Containers ==========

type DockerContainer struct {
	ID          string            `json:"id" db:"id"`
	HostID      string            `json:"host_id" db:"host_id"`
	Hostname    string            `json:"hostname" db:"hostname"` // Host's ServerSupervisor display name (hosts.name) — not the raw agent-reported system hostname
	ContainerID string            `json:"container_id" db:"container_id"`
	Name        string            `json:"name" db:"name"`
	Image       string            `json:"image" db:"image"`
	ImageTag    string            `json:"image_tag" db:"image_tag"`
	ImageID     string            `json:"image_id" db:"image_id"`
	ImageDigest string            `json:"image_digest" db:"image_digest"` // manifest sha256 (RepoDigest)
	// ImageDigests are all the digests of the container's repository; empty
	// with an agent that only reports ImageDigest.
	ImageDigests []string `json:"image_digests,omitempty" db:"image_digests"`
	State       string            `json:"state" db:"state"`               // running, stopped, paused, etc.
	Status      string            `json:"status" db:"status"`
	Created     time.Time         `json:"created" db:"created"`
	Ports       string            `json:"ports" db:"ports"`
	Labels      map[string]string `json:"labels" db:"-"`
	EnvVars     map[string]string `json:"env_vars" db:"-"`
	Volumes     []string          `json:"volumes" db:"-"`
	Networks    []string          `json:"networks" db:"-"`
	// IPAddresses are the container's Docker-assigned addresses across its
	// attached networks. Reported by the agent (which needs them locally to
	// attribute container traffic in the network-flow collector — see
	// agent/internal/collector/container_ips.go) and accepted here as container
	// metadata; not persisted, same as Labels/EnvVars/Volumes above.
	IPAddresses []string  `json:"ip_addresses" db:"-"`
	NetRxBytes  uint64    `json:"net_rx_bytes" db:"net_rx_bytes"`
	NetTxBytes  uint64    `json:"net_tx_bytes" db:"net_tx_bytes"`
	UpdatedAt   time.Time `json:"updated_at" db:"updated_at"`
}

type DockerReport struct {
	HostID     string            `json:"host_id"`
	Containers []DockerContainer `json:"containers"`
	Timestamp  time.Time         `json:"timestamp"`
}

// ========== Docker Compose Projects ==========

type ComposeProject struct {
	ID         string    `json:"id" db:"id"`
	HostID     string    `json:"host_id" db:"host_id"`
	Hostname   string    `json:"hostname" db:"hostname"` // Host's ServerSupervisor display name (hosts.name), same convention as DockerContainer.Hostname
	Name       string    `json:"name" db:"name"`
	WorkingDir string    `json:"working_dir" db:"working_dir"`
	ConfigFile string    `json:"config_file" db:"config_file"`
	Services   []string  `json:"services" db:"-"`
	RawConfig  string    `json:"raw_config" db:"raw_config"`
	UpdatedAt  time.Time `json:"updated_at" db:"updated_at"`
}

// ========== Docker image version cache (ambient update detection) ==========

// DockerImageRef is a normalized (image, tag) pair — the cache key of the
// ambient image-version engine and the unit of work of its refresh job.
type DockerImageRef struct {
	Image    string `json:"image"`
	ImageTag string `json:"image_tag"`
}

// DockerImageVersion is one row of the docker_image_versions cache: the latest
// digest a registry published for an (image, tag), refreshed on a slow ticker
// by internal/services/dockerversions. It is the single source of truth for
// "is there something newer upstream" — both the WS version badges and the
// release-tracker poller read it instead of calling a registry themselves.
type DockerImageVersion struct {
	Image                 string     `json:"image"`
	ImageTag              string     `json:"image_tag"`
	Registry              string     `json:"registry"`
	LatestDigest          string     `json:"latest_digest"`
	LatestTag             string     `json:"latest_tag"`
	RegistryCredentialsID string     `json:"registry_credentials_id,omitempty"`
	CheckedAt             *time.Time `json:"checked_at,omitempty"`
	LastError             string     `json:"last_error,omitempty"`
	// UnknownReason is why the published image could not be read: one of the
	// UnknownReason* codes, empty after a successful check.
	UnknownReason string `json:"unknown_reason,omitempty"`
}

// Why the published image of a reference is not known.
const (
	UnknownReasonNotChecked          = "not_checked"
	UnknownReasonPrivateRegistry     = "private_registry"
	UnknownReasonRegistryUnreachable = "registry_unreachable"
	UnknownReasonTagMissing          = "tag_missing"
	UnknownReasonLocalImage          = "local_image"
	UnknownReasonRateLimited         = "rate_limited"
)

// ========== Version Comparison ==========

// Version comparison statuses, computed server-side so the host Docker tab and
// the global Docker page can't drift on how they classify the same row.
const (
	VersionStatusUpToDate        = "up_to_date"
	VersionStatusUpdateAvailable = "update_available"
	VersionStatusUnknown         = "unknown"
	// VersionStatusRebuilt is the same version published again (base image
	// fixes): shown, never counted as an update.
	VersionStatusRebuilt = "rebuilt"
)

type VersionComparison struct {
	TrackerID   string `json:"tracker_id"`
	DockerImage string `json:"docker_image"`
	// ImageTag and ImageDigest name, with HostID and DockerImage, the containers
	// this row describes. Empty on a tracker with no container.
	ImageTag       string `json:"image_tag"`
	ImageDigest    string `json:"image_digest"`
	RunningVersion string `json:"running_version"`
	LatestVersion  string `json:"latest_version"`
	Status         string `json:"status"` // up_to_date | update_available | rebuilt | unknown
	IsUpToDate     bool   `json:"is_up_to_date"`
	// UpdateConfirmed is true when the digests differ and the verdict is
	// update_available.
	UpdateConfirmed bool       `json:"update_confirmed"`
	RunningBuiltAt  *time.Time `json:"running_built_at,omitempty"`
	LatestBuiltAt   *time.Time `json:"latest_built_at,omitempty"`
	ContainerCount  int        `json:"container_count"` // containers this row describes
	CustomTaskID    string     `json:"custom_task_id"`  // empty if monitoring-only (no auto-deployment task)
	RepoOwner       string     `json:"repo_owner"`
	RepoName        string     `json:"repo_name"`
	ReleaseURL      string     `json:"release_url"`
	HostID          string     `json:"host_id"`
	Hostname        string     `json:"hostname"`
	// UnknownReason explains an "unknown" status: one of the UnknownReason*
	// codes, empty when there is nothing more to say.
	UnknownReason string `json:"unknown_reason,omitempty"`
}

// ========== Network Topology (Docker Networks) ==========

// DockerNetwork represents a Docker network and its connected containers
type DockerNetwork struct {
	ID           string    `json:"id" db:"id"`
	HostID       string    `json:"host_id" db:"host_id"`
	NetworkID    string    `json:"network_id" db:"network_id"`
	Name         string    `json:"name" db:"name"`
	Driver       string    `json:"driver" db:"driver"`   // bridge, overlay, host, none
	Scope        string    `json:"scope" db:"scope"`     // local, swarm
	ContainerIDs []string  `json:"container_ids" db:"-"` // Stored as JSONB, not queried directly
	UpdatedAt    time.Time `json:"updated_at" db:"updated_at"`
}

// ========== APT Updates (belongs to host, included here for convenience) ==========

type CVEInfo struct {
	ID             string  `json:"id"`
	Severity       string  `json:"severity"`        // Mapped from UbuntuPriority
	UbuntuPriority string  `json:"ubuntu_priority"` // Raw Ubuntu priority (critical/high/medium/low/negligible)
	CVSSScore      float64 `json:"cvss_score"`      // CVSS v3 score (0 if unavailable)
	CVSSVector     string  `json:"cvss_vector,omitempty"`
	Package        string  `json:"package"`
}

type AptStatus struct {
	ID              int64     `json:"id" db:"id"`
	HostID          string    `json:"host_id" db:"host_id"`
	LastUpdate      time.Time `json:"last_update" db:"last_update"`
	LastUpgrade     time.Time `json:"last_upgrade" db:"last_upgrade"`
	PendingPackages int       `json:"pending_packages" db:"pending_packages"`
	PackageList     string    `json:"package_list" db:"package_list"` // JSON array of package names
	SecurityUpdates int       `json:"security_updates" db:"security_updates"`
	CVEList         string    `json:"cve_list" db:"cve_list"` // JSON array of CVEInfo
	UpdatedAt       time.Time `json:"updated_at" db:"updated_at"`
	// CVEUpdatedAt is when security_updates/cve_list were last actually
	// refreshed by the CVE-enriched pass — nil until the first one ever runs
	// for this host. Distinct from UpdatedAt, which also bumps on the faster
	// pending-packages-only path (UpsertAptPendingPackages) that never
	// touches CVE data — lets a consumer tell "package count is fresh" apart
	// from "CVE detail is fresh".
	CVEUpdatedAt *time.Time `json:"cve_updated_at,omitempty" db:"cve_updated_at"`
	// Repositories says which apt repositories cannot be relied on, which makes
	// the counts above incomplete. Nil when the agent does not report it.
	Repositories *AptRepositoryReport `json:"repositories,omitempty" db:"-"`
}

// AptCVESummary aggregates CVE severity counts across all hosts.
type AptCVESummary struct {
	HostsWithCritical int `json:"hosts_with_critical"`
	HostsWithHigh     int `json:"hosts_with_high"`
	CriticalCount     int `json:"critical_count"`
	HighCount         int `json:"high_count"`
	MediumCount       int `json:"medium_count"`
	TotalCVECount     int `json:"total_cve_count"`
}

type AptCommandRequest struct {
	HostIDs []string `json:"host_ids" binding:"required"`
	Command string   `json:"command" binding:"required,oneof=update upgrade dist-upgrade"`
}

// ========== Unattended-Upgrades ==========

type UUConfig struct {
	SecurityOnly   bool   `json:"security_only"`
	AutoReboot     bool   `json:"auto_reboot"`
	AutoRebootTime string `json:"auto_reboot_time"` // e.g. "02:00"
	RemoveUnused   bool   `json:"remove_unused"`
}

type UURun struct {
	RunAt      time.Time `json:"run_at"`
	Packages   []string  `json:"packages"`
	HadError   bool      `json:"had_error"`
	LogSnippet string    `json:"log_snippet,omitempty"`
}

// UnattendedUpgradesStatus is the state of unattended-upgrades on a host,
// reported by the agent on every cycle.
type UnattendedUpgradesStatus struct {
	Installed      bool     `json:"installed"`
	Enabled        bool     `json:"enabled"`
	RebootRequired bool     `json:"reboot_required"`
	Config         UUConfig `json:"config"`
	// NewRuns contains only runs discovered since the last agent report.
	NewRuns []UURun `json:"new_runs"`
}

// UnattendedUpgradesDB is the persisted view returned by API endpoints.
type UnattendedUpgradesDB struct {
	Installed       bool       `json:"installed"`
	Enabled         bool       `json:"enabled"`
	RebootRequired  bool       `json:"reboot_required"`
	LastRunAt       *time.Time `json:"last_run_at"`
	LastRunPackages int        `json:"last_run_packages"`
	Config          UUConfig   `json:"config"`
}

// UnattendedUpgradesConfigureRequest is the body for PUT /hosts/:id/apt/unattended-upgrades.
type UnattendedUpgradesConfigureRequest struct {
	Enabled bool     `json:"enabled"`
	Config  UUConfig `json:"config"`
}
