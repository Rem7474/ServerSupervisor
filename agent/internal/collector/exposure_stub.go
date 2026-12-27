//go:build !linux

package collector

import (
	"context"
	"time"
)

// ExposureReport mirrors the Linux implementation's wire shape (exposure.go).
type ExposureReport struct {
	Listeners    []Listener            `json:"listeners"`
	Truncated    bool                  `json:"truncated,omitempty"`
	DockerDaemon *DockerDaemonExposure `json:"docker_daemon,omitempty"`
	SSHD         *SSHDExposure         `json:"sshd,omitempty"`
	HostFirewall *HostFirewall         `json:"host_firewall,omitempty"`
	CollectedAt  time.Time             `json:"collected_at"`
}

type Listener struct {
	Proto   string `json:"proto"`
	BindIP  string `json:"bind_ip"`
	Port    int    `json:"port"`
	PID     int    `json:"pid,omitempty"`
	Process string `json:"process,omitempty"`
	Scope   string `json:"scope"`
}

type HostFirewall struct {
	Backend     string `json:"backend"`
	InputPolicy string `json:"input_policy"`
	InputRules  int    `json:"input_rules"`
}

type DockerDaemonExposure struct {
	TCPHosts  []string `json:"tcp_hosts"`
	TLSVerify bool     `json:"tls_verify"`
	Version   string   `json:"version,omitempty"`
}

type SSHDExposure struct {
	PasswordAuth       bool   `json:"password_auth"`
	PermitRootLogin    string `json:"permit_root_login"`
	X11Forwarding      bool   `json:"x11_forwarding"`
	AllowTCPForwarding string `json:"allow_tcp_forwarding"`
}

// CollectExposure is Linux-only (/proc); other platforms report nothing.
func CollectExposure(_ context.Context) (*ExposureReport, error) { return nil, nil }

func sshdLastError() string { return "" }

func sshdStopped() bool { return false }
