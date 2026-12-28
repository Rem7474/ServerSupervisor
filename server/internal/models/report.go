package models

import "time"

// ========== Agent Capabilities ==========

// AgentCapabilities tracks which collectors are active on the agent
type AgentCapabilities struct {
	Docker  bool `json:"docker"`   // Docker collector enabled
	APT     bool `json:"apt"`      // APT package collector enabled
	SMART   bool `json:"smart"`    // SMART disk health enabled
	CPUTemp bool `json:"cpu_temp"` // CPU temperature collector enabled
	WebLogs bool `json:"web_logs"` // Web access log parsing enabled
	Systemd bool `json:"systemd"`  // Systemd unit monitoring enabled
	Journal bool `json:"journal"`  // Journald log collection enabled
	Restic  bool `json:"restic"`   // Restic backup collector enabled
	// NetworkFlows only reflects whether the collector ran, not whether the
	// kernel could actually provide byte counters — see NetworkFlowsReport.Available.
	NetworkFlows bool `json:"network_flows"`
	// Exposure: the agent collects listening sockets / Docker daemon / sshd posture.
	Exposure bool `json:"exposure"`
	// NetworkDiscovery: the agent ships the discovery module (ARP read).
	// NetworkScan: the agent's allow_network_scan opt-in for active probes
	// (port scan, SNMP).
	NetworkDiscovery bool `json:"network_discovery"`
	NetworkScan      bool `json:"network_scan"`
	// Pointers: an agent that does not report one of these must leave it absent,
	// not switched off, in the host's collectors.
	DockerLogs         *bool `json:"docker_logs,omitempty"`
	CrowdSec           *bool `json:"crowdsec,omitempty"`
	NetworkFlowsL7     *bool `json:"network_flows_l7,omitempty"`
	CustomTasks        *bool `json:"custom_tasks,omitempty"`
	InventoryAppProbes *bool `json:"inventory_app_probes,omitempty"`
}

// DiagnosticInfo is the severity of an issue that is not a problem.
const DiagnosticInfo = "info"

// DiagnosticIssue mirrors agent/internal/collector.DiagnosticIssue — one
// config-vs-reality mismatch found by the agent's CheckConfig (e.g.
// collect_restic: true with a resticconf path that doesn't exist). Severity
// is "error" (the collector will produce zero data), "warning" (partially
// degraded) or DiagnosticInfo (a prerequisite the machine lacks, not counted as
// a problem).
type DiagnosticIssue struct {
	Collector string `json:"collector"`
	Severity  string `json:"severity"`
	Message   string `json:"message"`
}

// ResticStatus mirrors agent/internal/collector.ResticStatus — the periodic,
// passive snapshot of Restic's state. Never contains resticconf content or
// resolved credential values.
type ResticStatus struct {
	Installed     bool       `json:"installed"`
	LastRunAt     *time.Time `json:"last_run_at,omitempty"`
	LastStatus    string     `json:"last_status,omitempty"`
	DurationSec   *int       `json:"duration_sec,omitempty"`
	FilesNew      *int       `json:"files_new,omitempty"`
	FilesChanged  *int       `json:"files_changed,omitempty"`
	BytesAdded    *int64     `json:"bytes_added,omitempty"`
	SnapshotID    string     `json:"snapshot_id,omitempty"`
	RepoSizeBytes *int64     `json:"repo_size_bytes,omitempty"`
	ErrorMessage  string     `json:"error_message,omitempty"`
	Source        string     `json:"source"`
}

// ========== Agent Heartbeat / Full Report ==========

// AgentReport is the full status report sent by the agent to the server
type AgentReport struct {
	HostID             string                    `json:"host_id"`
	AgentVersion       string                    `json:"agent_version"`
	Capabilities       *AgentCapabilities        `json:"capabilities,omitempty"` // Which collectors are enabled on this agent
	Diagnostics        []DiagnosticIssue         `json:"diagnostics"`            // Config-vs-reality mismatches found by the agent — always sent (even empty) so a fixed issue clears server-side
	Metrics            *SystemMetrics            `json:"metrics,omitempty"`
	Docker             *DockerReport             `json:"docker,omitempty"`
	UnattendedUpgrades *UnattendedUpgradesStatus `json:"unattended_upgrades,omitempty"`
	// AptStatus mirrors CommandResult.AptStatus's shape and purpose, but for a
	// periodic report that caught a new unattended-upgrades run rather than a
	// live-dispatched apt command — see agent/internal/reporter's AptStatus doc.
	AptStatus *AptStatus `json:"apt_status,omitempty"`
	// AptRepositories is nil when the agent does not read the repositories or
	// has not read them yet: that is "unknown", unlike an empty list.
	AptRepositories *AptRepositoryReport `json:"apt_repositories,omitempty"`
	WebLogs         *WebLogReport        `json:"web_logs,omitempty"`
	DockerNetworks  []DockerNetwork      `json:"docker_networks,omitempty"`
	ComposeProjects []ComposeProject     `json:"compose_projects,omitempty"`
	DiskMetrics     []DiskMetrics        `json:"disk_metrics,omitempty"`
	DiskHealth      []DiskHealth         `json:"disk_health,omitempty"`
	CustomTasks     []CustomTaskSummary  `json:"custom_tasks,omitempty"`
	TasksConfigYAML string               `json:"tasks_config_yaml,omitempty"`
	Restic          *ResticStatus        `json:"restic,omitempty"`
	ResticProfiles  []string             `json:"restic_profiles,omitempty"`
	ResticGroups    []string             `json:"restic_groups,omitempty"`
	NetworkFlows    *NetworkFlowsReport  `json:"network_flows,omitempty"`
	Exposure        *ExposureReport      `json:"exposure,omitempty"`
	Timestamp       time.Time            `json:"timestamp"`
}
