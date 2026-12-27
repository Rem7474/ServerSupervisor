package models

import "time"

// ========== Remote Commands (unified: docker | apt | systemd | journal) ==========

// RemoteCommand represents any task dispatched to a remote agent.
// module ∈ "docker" | "apt" | "systemd" | "journal"
type RemoteCommand struct {
	ID                 string     `json:"id" db:"id"` // UUID v4
	HostID             string     `json:"host_id" db:"host_id"`
	Module             string     `json:"module" db:"module"`   // docker | apt | systemd | journal
	Action             string     `json:"action" db:"action"`   // start, stop, upgrade, logs, list, …
	Target             string     `json:"target" db:"target"`   // container / service name; empty for apt
	Payload            string     `json:"payload" db:"payload"` // JSON extra args (e.g. {"working_dir": "…"})
	Status             string     `json:"status" db:"status"`   // pending | running | completed | failed
	Output             string     `json:"output" db:"output"`
	TriggeredBy        string     `json:"triggered_by" db:"triggered_by"`
	AuditLogID         *int64     `json:"audit_log_id,omitempty" db:"audit_log_id"`
	ScheduledTaskID    *string    `json:"scheduled_task_id,omitempty" db:"scheduled_task_id"`
	RunbookExecutionID *string    `json:"runbook_execution_id,omitempty" db:"runbook_execution_id"`
	CreatedAt          time.Time  `json:"created_at" db:"created_at"`
	StartedAt          *time.Time `json:"started_at" db:"started_at"`
	EndedAt            *time.Time `json:"ended_at" db:"ended_at"`
}

type DockerCommandRequest struct {
	HostID        string `json:"host_id" binding:"required"`
	ContainerName string `json:"container_name" binding:"required"`
	Action        string `json:"action" binding:"required,oneof=start stop restart logs compose_up compose_down compose_restart compose_logs"`
	WorkingDir    string `json:"working_dir"` // required for compose_* actions
}

// ========== Commands (server → agent) ==========

type PendingCommand struct {
	ID      string `json:"id"`      // UUID
	Module  string `json:"module"`  // docker | apt | systemd | journal
	Action  string `json:"action"`  // start, stop, upgrade, logs, list, …
	Target  string `json:"target"`  // container / service name; empty for apt
	Payload string `json:"payload"` // JSON extra args
}

type CommandResult struct {
	CommandID string     `json:"command_id"` // UUID
	Status    string     `json:"status"`     // running | completed | failed
	Output    string     `json:"output"`
	AptStatus *AptStatus `json:"apt_status,omitempty"` // Full APT status after update/upgrade
	// AptRepositories is the reading of the repositories after an apt update or a
	// repository correction.
	AptRepositories *AptRepositoryReport `json:"apt_repositories,omitempty"`
	// UnattendedUpgrades is a fresh CollectUnattendedUpgrades() snapshot bundled
	// into the terminal report of install_uu/toggle_uu/configure_uu/run_uu, the
	// same "fast, synchronous" pattern AptStatus uses for update/upgrade/dist-upgrade —
	// without it, the UU section only refreshes on the agent's next periodic report.
	UnattendedUpgrades *UnattendedUpgradesStatus `json:"unattended_upgrades,omitempty"`
}

// ========== Host Timeline ==========

// HostTimelineEvent is a single merged event in a host's activity timeline.
// Type is one of "audit" | "command" | "incident".
type HostTimelineEvent struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
	Title     string    `json:"title"`
	Detail    string    `json:"detail,omitempty"`
	Status    string    `json:"status,omitempty"`
	Severity  string    `json:"severity,omitempty"`
	Module    string    `json:"module,omitempty"`
	// Action and Target are only set for Type=="command" — they mirror
	// remote_commands.action/.target and are what the frontend's
	// resolveStructuredOutput(module, action, output) needs to render a
	// command's output through the same per-type formatting (ProcessesTable /
	// SystemdTable / ResticBackupSummaryCard) as the Commandes/Audit views,
	// instead of falling back to a raw dump.
	Action string `json:"action,omitempty"`
	Target string `json:"target,omitempty"`
	// Output is the full, untruncated remote_commands.output for Type=="command"
	// (Detail above stays a short truncated summary for the table row) — the
	// structured-output parsers need the complete JSON, not a 120-char slice.
	// Empty for audit/incident-type events.
	Output string `json:"output,omitempty"`
	// User is the acting username, straight from audit_logs.username /
	// remote_commands.triggered_by — "system" for an automated trigger
	// (scheduled task, alert rule, release tracker), same convention already
	// used elsewhere for triggered_by (e.g. AptHostCard.vue). Empty for
	// incident-type events, which have no user concept.
	User string `json:"user,omitempty"`
}

// ========== Audit Log (APT & Admin Actions) ==========

type AuditLog struct {
	ID        int64     `json:"id" db:"id"`
	Username  string    `json:"username" db:"username"`     // Who
	Action    string    `json:"action" db:"action"`         // What (apt_update, apt_upgrade, user_created, etc.)
	HostID    string    `json:"host_id" db:"host_id"`       // On which host (nullable)
	HostName  string    `json:"host_name" db:"host_name"`   // Display name (if available)
	IPAddress string    `json:"ip_address" db:"ip_address"` // Client IP
	Details   string    `json:"details" db:"details"`       // JSON payload (command output, new privileges, etc.)
	Status    string    `json:"status" db:"status"`         // pending, completed, failed
	CreatedAt time.Time `json:"created_at" db:"created_at"`
	// Category is computed once at write time by CategorizeAuditAction (see
	// models/audit.go) — drives per-category retention and the audit log
	// browser's filter.
	Category string `json:"category" db:"category"`
	// APIKeyID is the API key that authenticated the request which produced
	// this entry; nil for a session, the agent or a background job.
	APIKeyID *int64 `json:"api_key_id,omitempty" db:"api_key_id"`
}
