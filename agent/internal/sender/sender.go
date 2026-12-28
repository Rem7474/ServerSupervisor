package sender

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/serversupervisor/agent/internal/aptrepo"
	"github.com/serversupervisor/agent/internal/collector"
	"github.com/serversupervisor/agent/internal/config"
	"github.com/serversupervisor/agent/internal/logship"
)

type Sender struct {
	cfg           *config.Config
	reportClient  *http.Client // 30s — periodic reports
	commandClient *http.Client // 30min — long-running command results/streaming
}

// Capabilities reports which collectors are active on this agent. It mirrors the
// server-side models.AgentCapabilities; the JSON tags MUST stay in sync — this is
// enforced by the cross-module contract test (see protocol/agent_report.golden.json).
type Capabilities struct {
	Docker       bool `json:"docker"`
	APT          bool `json:"apt"`
	SMART        bool `json:"smart"`
	CPUTemp      bool `json:"cpu_temp"`
	WebLogs      bool `json:"web_logs"`
	Systemd      bool `json:"systemd"`
	Journal      bool `json:"journal"`
	Restic       bool `json:"restic"`
	NetworkFlows bool `json:"network_flows"`
	Exposure     bool `json:"exposure"`
	// NetworkDiscovery is always true on agents that ship the discovery
	// module (ARP table read); NetworkScan mirrors allow_network_scan (port
	// scan and SNMP probes).
	NetworkDiscovery bool `json:"network_discovery"`
	NetworkScan      bool `json:"network_scan"`
	// Options that live inside another collector, reported so the interface can
	// tell each of them apart.
	DockerLogs         bool `json:"docker_logs"`
	CrowdSec           bool `json:"crowdsec"`
	NetworkFlowsL7     bool `json:"network_flows_l7"`
	CustomTasks        bool `json:"custom_tasks"`
	InventoryAppProbes bool `json:"inventory_app_probes"`
}

// DockerPayload is the "docker" section of a report. The server decodes it into
// models.DockerReport, which adds server-only fields (host_id, timestamp).
type DockerPayload struct {
	Containers []collector.DockerContainer `json:"containers"`
}

// Report is the full status payload POSTed to /api/agent/report. Every field is
// strongly typed (no interface{}) so the compiler catches shape mistakes on the
// agent side; the cross-module contract test guarantees the JSON these types emit
// decodes losslessly into the server's models.AgentReport.
type Report struct {
	HostID             string                              `json:"host_id"`
	AgentVersion       string                              `json:"agent_version"`
	Capabilities       *Capabilities                       `json:"capabilities"` // Agent collector status (docker, smart, cpu_temp, web_logs, etc.)
	Diagnostics        []collector.DiagnosticIssue         `json:"diagnostics"`  // Config-vs-reality mismatches found by collector.CheckConfig — always sent (even empty) so a fixed issue clears server-side
	Metrics            *collector.SystemMetrics            `json:"metrics"`
	Docker             *DockerPayload                      `json:"docker"`
	UnattendedUpgrades *collector.UnattendedUpgradesStatus `json:"unattended_upgrades,omitempty"`
	// AptStatus is only set when this report caught a new unattended-upgrades
	// run (UnattendedUpgrades.NewRuns non-empty) — a cheap CollectAPTFast()
	// snapshot so the pending-package count reflects what UU just installed,
	// instead of staying at whatever the last live-dispatched `apt
	// update`/`upgrade` command left it at (or 0, if none ever ran). The
	// slower CVE-enriched security_updates/cve_list refresh is triggered
	// alongside this (see reporter.Send) but pushed separately and
	// out-of-band via SendAptStatus, same as after a live-dispatched command.
	AptStatus *collector.AptStatus `json:"apt_status,omitempty"`
	// AptRepositories lists the apt repositories that cannot be relied on; nil
	// (not read yet, or apt not collected) leaves the server's last reading.
	AptRepositories *aptrepo.Report               `json:"apt_repositories,omitempty"`
	WebLogs         *collector.WebLogReport       `json:"web_logs,omitempty"`
	DockerNetworks  []collector.DockerNetwork     `json:"docker_networks,omitempty"`   // Network topology data
	ComposeProjects []collector.ComposeProject    `json:"compose_projects,omitempty"`  // Docker Compose projects
	DiskMetrics     []collector.DiskMetrics       `json:"disk_metrics,omitempty"`      // Detailed disk usage with inodes
	DiskHealth      []collector.DiskHealth        `json:"disk_health,omitempty"`       // SMART disk health data
	CustomTasks     []config.TaskSummary          `json:"custom_tasks,omitempty"`      // Available custom tasks from tasks.yaml
	TasksConfigYAML string                        `json:"tasks_config_yaml,omitempty"` // Raw tasks.yaml content
	Restic          *collector.ResticStatus       `json:"restic,omitempty"`
	ResticProfiles  []string                      `json:"restic_profiles,omitempty"` // Profile names from resticprofile.yaml
	ResticGroups    []string                      `json:"restic_groups,omitempty"`   // Group names from resticprofile.yaml's "groups" section
	NetworkFlows    *collector.NetworkFlowsReport `json:"network_flows,omitempty"`   // Per-cycle "top talkers" (conntrack-derived), see collector.CollectNetworkFlows
	Exposure        *collector.ExposureReport     `json:"exposure,omitempty"`        // Listening sockets, Docker daemon + sshd posture, see collector.CollectExposure
	Timestamp       time.Time                     `json:"timestamp"`
}

type ReportResponse struct {
	Status   string           `json:"status"`
	Commands []PendingCommand `json:"commands"`
	// SkipMetrics is true when the server designates Proxmox as the metrics source
	// for this host. The agent should omit system metrics (CPU/RAM/load) from the
	// next report cycles to avoid redundant collection and storage.
	SkipMetrics bool `json:"skip_metrics"`
}

type PendingCommand struct {
	ID      string `json:"id"`      // UUID
	Module  string `json:"module"`  // docker | apt | systemd | journal
	Action  string `json:"action"`  // start, stop, upgrade, logs, list, …
	Target  string `json:"target"`  // container / service name; empty for apt
	Payload string `json:"payload"` // JSON extra args
}

type CommandResult struct {
	CommandID string      `json:"command_id"` // UUID
	Status    string      `json:"status"`
	Output    string      `json:"output"`
	AptStatus interface{} `json:"apt_status,omitempty"` // Full APT status after update/upgrade
	// UnattendedUpgrades is a fresh collector.CollectUnattendedUpgrades() snapshot
	// bundled by handler_apt.go's install_uu/toggle_uu/configure_uu/run_uu cases —
	// same fast/synchronous pattern as AptStatus above, so the UU section doesn't
	// have to wait for the agent's next periodic report to reflect the change.
	UnattendedUpgrades interface{} `json:"unattended_upgrades,omitempty"`
	// AptRepositories is the reading taken after a command that changes it.
	AptRepositories *aptrepo.Report `json:"apt_repositories,omitempty"`
}

func New(cfg *config.Config) *Sender {
	if cfg.InsecureSkipVerify {
		slog.Warn("TLS certificate verification is disabled — not suitable for production")
	}

	transport := &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: cfg.InsecureSkipVerify,
		},
	}

	return &Sender{
		cfg: cfg,
		reportClient: &http.Client{
			Timeout:   30 * time.Second,
			Transport: transport,
		},
		commandClient: &http.Client{
			Timeout:   30 * time.Minute,
			Transport: transport,
		},
	}
}

// maxResponseBytes bounds what the agent reads back from the server.
const maxResponseBytes = 16 << 20

// SendReport sends a full report to the server and returns any pending commands
func (s *Sender) SendReport(ctx context.Context, report *Report) (*ReportResponse, error) {
	data, err := json.Marshal(report)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal report: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", s.cfg.ServerURL+"/api/agent/report", bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", s.cfg.APIKey)

	resp, err := s.reportClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send report: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("server returned status %d: %s", resp.StatusCode, string(body))
	}

	var response ReportResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return &response, nil
}

// PostLogs uploads one gzip NDJSON batch to /api/agent/logs. The returned
// status is the server's answer (204 = stored); err is non-nil only when no
// HTTP answer was obtained.
func (s *Sender) PostLogs(ctx context.Context, gz []byte) (logship.PostResult, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", s.cfg.ServerURL+"/api/agent/logs", bytes.NewReader(gz))
	if err != nil {
		return logship.PostResult{}, err
	}
	req.Header.Set("Content-Type", "application/x-ndjson")
	req.Header.Set("Content-Encoding", "gzip")
	req.Header.Set("X-API-Key", s.cfg.APIKey)
	resp, err := s.reportClient.Do(req)
	if err != nil {
		return logship.PostResult{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	res := logship.PostResult{
		Status:       resp.StatusCode,
		LogsDisabled: resp.StatusCode == http.StatusNotFound && resp.Header.Get("X-Logs-Disabled") == "1",
	}
	if v := resp.Header.Get("Retry-After"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 3600 {
			res.RetryAfter = time.Duration(n) * time.Second
		}
	}
	return res, nil
}

// SendReportWithRetry wraps SendReport with exponential backoff (3 attempts).
// Only reports should be retried — command results must not be retried to avoid
// double-execution side effects.
func (s *Sender) SendReportWithRetry(ctx context.Context, report *Report) (*ReportResponse, error) {
	var lastErr error
	delays := []time.Duration{5 * time.Second, 15 * time.Second}
	for attempt := 0; attempt <= len(delays); attempt++ {
		if attempt > 0 {
			slog.Warn("retrying report",
				"attempt", attempt+1, "max_attempts", len(delays)+1, "delay", delays[attempt-1], "err", lastErr)
			select {
			case <-time.After(delays[attempt-1]):
			case <-ctx.Done():
				return nil, fmt.Errorf("report cancelled during retry backoff: %w", ctx.Err())
			}
		}
		resp, err := s.SendReport(ctx, report)
		if err == nil {
			return resp, nil
		}
		// Don't retry if the context was cancelled
		if ctx.Err() != nil {
			return nil, fmt.Errorf("report cancelled: %w", ctx.Err())
		}
		lastErr = err
	}
	return nil, fmt.Errorf("all %d report attempts failed: %w", len(delays)+1, lastErr)
}

// ReportCommandResult sends the result of a command execution back to the server.
// Uses the long-timeout commandClient to support lengthy operations (apt upgrade, etc.).
func (s *Sender) ReportCommandResult(ctx context.Context, result *CommandResult) error {
	data, err := json.Marshal(result)
	if err != nil {
		return fmt.Errorf("failed to marshal result: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", s.cfg.ServerURL+"/api/agent/command/result", bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", s.cfg.APIKey)

	resp, err := s.commandClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send command result: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
		return fmt.Errorf("server returned status %d: %s", resp.StatusCode, string(body))
	}

	slog.Debug("command result reported", "command_id", result.CommandID, "status", result.Status)
	return nil
}

// StreamCommandChunk sends a chunk of command output to the server for real-time streaming.
// Uses commandClient (30min timeout) since streaming can span long operations.
func (s *Sender) StreamCommandChunk(ctx context.Context, commandID string, chunk string) error {
	payload := struct {
		CommandID string `json:"command_id"`
		Chunk     string `json:"chunk"`
	}{
		CommandID: commandID,
		Chunk:     chunk,
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal chunk: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", s.cfg.ServerURL+"/api/agent/command/stream", bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", s.cfg.APIKey)

	resp, err := s.commandClient.Do(req)
	if err != nil {
		// Don't fail the command if streaming fails, just log it
		slog.Warn("failed to stream command chunk", "command_id", commandID, "err", err)
		return nil
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		slog.Warn("server returned non-OK status when streaming chunk", "status", resp.StatusCode)
	}

	return nil
}

// StreamProgress sends a progress chunk like StreamCommandChunk and reports
// whether the server asked to cancel the command: the server answers a
// stream chunk with {"cancel": true} once an operator cancelled it. A server
// that predates cancellation never sets the field, so this returns false.
// Delivery failures are logged and treated as "keep going".
func (s *Sender) StreamProgress(ctx context.Context, commandID string, chunk string) bool {
	data, err := json.Marshal(struct {
		CommandID string `json:"command_id"`
		Chunk     string `json:"chunk"`
	}{CommandID: commandID, Chunk: chunk})
	if err != nil {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, "POST", s.cfg.ServerURL+"/api/agent/command/stream", bytes.NewReader(data))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", s.cfg.APIKey)

	resp, err := s.commandClient.Do(req)
	if err != nil {
		slog.Warn("failed to stream progress", "command_id", commandID, "err", err)
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		slog.Warn("server returned non-OK status when streaming progress", "status", resp.StatusCode)
		return false
	}
	var body struct {
		Cancel bool `json:"cancel"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&body); err != nil {
		return false
	}
	return body.Cancel
}

// SendAptStatus pushes a fresh APT status snapshot to the server out-of-band, after
// an apt command has already reported its terminal status. This decouples command
// completion from the slow, network-bound CVE enrichment in CollectAPT(true).
// Best-effort: the periodic command flow remains the source of truth for the command.
func (s *Sender) SendAptStatus(ctx context.Context, status interface{}) error {
	data, err := json.Marshal(status)
	if err != nil {
		return fmt.Errorf("failed to marshal apt status: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", s.cfg.ServerURL+"/api/agent/apt-status", bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", s.cfg.APIKey)

	resp, err := s.commandClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send apt status: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		slog.Warn("server returned non-OK status when pushing apt status", "status", resp.StatusCode)
	}

	return nil
}

// SendResticStatus pushes a fresh Restic status snapshot to the server
// out-of-band, after a run_backup command has already reported its terminal
// status. This lets the UI refresh without waiting for the next periodic
// report. Best-effort: the periodic report remains the source of truth.
func (s *Sender) SendResticStatus(ctx context.Context, status *collector.ResticStatus) error {
	data, err := json.Marshal(status)
	if err != nil {
		return fmt.Errorf("failed to marshal restic status: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", s.cfg.ServerURL+"/api/agent/restic-status", bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", s.cfg.APIKey)

	resp, err := s.commandClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send restic status: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		slog.Warn("server returned non-OK status when pushing restic status", "status", resp.StatusCode)
	}

	return nil
}

// SendAuditLog sends an audit log entry for agent actions.
// module identifies the command type (e.g. "apt") and, when non-empty, causes the
// server to also create a completed remote_command entry in the commands history.
func (s *Sender) SendAuditLog(ctx context.Context, module, action, status, details string) error {
	auditLog := map[string]string{
		"module":  module,
		"action":  action,
		"status":  status,
		"details": details,
	}

	data, err := json.Marshal(auditLog)
	if err != nil {
		return fmt.Errorf("failed to marshal audit log: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", s.cfg.ServerURL+"/api/agent/audit", bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", s.cfg.APIKey)

	resp, err := s.reportClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send audit log: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		// Log but don't fail - audit logging is best-effort
		slog.Warn("server returned non-OK status when recording audit log", "status", resp.StatusCode)
	}

	return nil
}
