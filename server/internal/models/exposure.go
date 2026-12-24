package models

import "time"

// ExposureReport mirrors agent/internal/collector.ExposureReport: the host's
// passive network-attack-surface snapshot (listening sockets, Docker daemon
// TCP exposure, effective sshd policy). The agent only reports facts; findings
// are derived server-side (internal/services/exposure). Distinct from
// HostExposure (host_exposure.go), which correlates NPM domains to a host.
type ExposureReport struct {
	Listeners    []HostListener        `json:"listeners"`
	Truncated    bool                  `json:"truncated,omitempty"`
	DockerDaemon *DockerDaemonExposure `json:"docker_daemon,omitempty"`
	SSHD         *SSHDExposure         `json:"sshd,omitempty"`
	HostFirewall *HostFirewall         `json:"host_firewall,omitempty"`
	CollectedAt  time.Time             `json:"collected_at"`
}

// HostListener is one listening socket. Scope is loopback | any | specific.
type HostListener struct {
	Proto   string `json:"proto"` // tcp | udp
	BindIP  string `json:"bind_ip"`
	Port    int    `json:"port"`
	PID     int    `json:"pid,omitempty"`
	Process string `json:"process,omitempty"`
	Scope   string `json:"scope"`
	// FirstSeen/LastSeen are server-side (never sent by the agent): when this
	// socket was first observed / last confirmed open.
	FirstSeen *time.Time `json:"first_seen,omitempty"`
	LastSeen  *time.Time `json:"last_seen,omitempty"`
}

// DockerDaemonExposure describes how dockerd listens beyond its unix socket.
type DockerDaemonExposure struct {
	TCPHosts  []string `json:"tcp_hosts"`
	TLSVerify bool     `json:"tls_verify"`
	Version   string   `json:"version,omitempty"` // engine version reported by the daemon
}

// HostFirewall summarises the input filtering of the host itself (nftables or
// iptables): default policy and rule count, without evaluating the rules.
type HostFirewall struct {
	Backend     string `json:"backend"`      // nftables | iptables
	InputPolicy string `json:"input_policy"` // drop | accept
	InputRules  int    `json:"input_rules"`
}

// SSHDExposure is the effective sshd policy reported by `sshd -T`.
type SSHDExposure struct {
	PasswordAuth       bool   `json:"password_auth"`
	PermitRootLogin    string `json:"permit_root_login"`
	X11Forwarding      bool   `json:"x11_forwarding"`
	AllowTCPForwarding string `json:"allow_tcp_forwarding"`
}

// Exposure finding severities, most to least severe.
const (
	ExposureSeverityCritical = "critical"
	ExposureSeverityHigh     = "high"
	ExposureSeverityMedium   = "medium"
	ExposureSeverityLow      = "low"
)

// ExposureFinding is one derived posture issue on a host (see
// internal/services/exposure for the rule catalog). Subject disambiguates
// several findings of the same rule on one host (e.g. "tcp/5432").
type ExposureFinding struct {
	ID             int64      `json:"id"`
	HostID         string     `json:"host_id"`
	HostName       string     `json:"host_name,omitempty"`
	RuleKey        string     `json:"rule_key"`
	Subject        string     `json:"subject"`
	Severity       string     `json:"severity"`
	Evidence       any        `json:"evidence"`
	FirstSeen      time.Time  `json:"first_seen"`
	LastSeen       time.Time  `json:"last_seen"`
	ResolvedAt     *time.Time `json:"resolved_at,omitempty"`
	AcknowledgedBy string     `json:"acknowledged_by,omitempty"`
	AcknowledgedAt *time.Time `json:"acknowledged_at,omitempty"`
	AckReason      string     `json:"ack_reason,omitempty"`
}

// ExposureFindingFilter narrows ListExposureFindings. HostIDs nil = every host.
type ExposureFindingFilter struct {
	HostIDs  []string
	HostID   string
	Severity string // exact severity, "" = any
	Status   string // open (default) | resolved | all
}

// ExposureAckRequest is the body of the acknowledge endpoint; Reason is mandatory.
type ExposureAckRequest struct {
	Reason string `json:"reason"`
}

// ExposureSummary counts open, unacknowledged findings by severity.
type ExposureSummary struct {
	Critical int `json:"critical"`
	High     int `json:"high"`
	Medium   int `json:"medium"`
	Low      int `json:"low"`
}

// HostExposureSurface is the per-host posture read by the host "Exposition"
// tab: current listeners plus the non-listener state of the last report.
type HostExposureSurface struct {
	Listeners    []HostListener        `json:"listeners"`
	Truncated    bool                  `json:"truncated"`
	DockerDaemon *DockerDaemonExposure `json:"docker_daemon,omitempty"`
	SSHD         *SSHDExposure         `json:"sshd,omitempty"`
	HostFirewall *HostFirewall         `json:"host_firewall,omitempty"`
	CollectedAt  *time.Time            `json:"collected_at,omitempty"`
}
