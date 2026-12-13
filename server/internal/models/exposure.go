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
}

// DockerDaemonExposure describes how dockerd listens beyond its unix socket.
type DockerDaemonExposure struct {
	TCPHosts  []string `json:"tcp_hosts"`
	TLSVerify bool     `json:"tls_verify"`
}

// SSHDExposure is the effective sshd policy reported by `sshd -T`.
type SSHDExposure struct {
	PasswordAuth       bool   `json:"password_auth"`
	PermitRootLogin    string `json:"permit_root_login"`
	X11Forwarding      bool   `json:"x11_forwarding"`
	AllowTCPForwarding string `json:"allow_tcp_forwarding"`
}
