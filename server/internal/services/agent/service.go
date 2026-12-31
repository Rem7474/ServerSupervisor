// Package agent is the application/service layer for the agent↔server protocol:
// report ingestion, command-result handling (with completion fan-out), live output
// streaming, agent-reported audit, and the host metric reads. It sits behind a
// Repository port + small StreamHub/NotificationPusher ports so it is unit-testable
// without a database or a live WebSocket hub.
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/config"
	"github.com/serversupervisor/server/internal/events"
	"github.com/serversupervisor/server/internal/logging"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/notify"
	"github.com/serversupervisor/server/internal/safego"
)

// CommandCompletionListener reacts to a remote command terminal state update.
type CommandCompletionListener interface {
	HandleCommandCompletion(commandID, status string)
}

// NotificationPusher broadcasts real-time events to connected frontend clients.
type NotificationPusher interface {
	Broadcast(payload interface{})
}

// StreamHub relays live command output/status to WebSocket clients.
// *ws.CommandStreamHub satisfies it.
type StreamHub interface {
	Broadcast(commandID, chunk string)
	BroadcastStatus(commandID, status, output string)
}

// CommandInterceptor lets a domain take part in command delivery without the
// agent protocol knowing about it: PrepareClaimed may enrich commands right
// before they are handed to the agent (e.g. inject short-lived credentials
// that are never persisted), and CancelRequested tells the agent, in the
// answer to a stream chunk, that an operator cancelled a running command.
type CommandInterceptor interface {
	PrepareClaimed(ctx context.Context, hostID string, cmds []models.PendingCommand) []models.PendingCommand
	CancelRequested(commandID string) bool
}

// Repository is the data-access port. *database.DB satisfies it structurally.
type Repository interface {
	GetHostStatus(ctx context.Context, id string) string
	UpdateHostStatus(ctx context.Context, id, status string) error
	FailRunningCommandsOnAgentReconnect(ctx context.Context, hostID string) error
	TouchRunningCommandsActivity(ctx context.Context, hostID string) error
	CleanupHostStalledCommands(ctx context.Context, hostID string, timeoutMinutes int) error
	FailOverdueCommands(ctx context.Context, hostID string) error
	ClaimPendingRemoteCommands(ctx context.Context, hostID string) ([]models.PendingCommand, error)
	GetProxmoxGuestLinkByHost(ctx context.Context, hostID string) (*models.ProxmoxGuestLink, error)
	IsProxmoxGuestDataFresh(ctx context.Context, hostID string) (bool, error)
	IsHostUsedAsProxmoxCPUTempSource(ctx context.Context, hostID string) bool
	IsHostUsedAsProxmoxFanRPMSource(ctx context.Context, hostID string) bool
	UpdateHost(ctx context.Context, id string, update *models.HostUpdate) error
	InsertUptimeMetrics(ctx context.Context, hostID string, uptime uint64, hostname string) error
	InsertMetrics(ctx context.Context, m *models.SystemMetrics) (int64, error)
	UpsertDockerContainers(ctx context.Context, hostID string, containers []models.DockerContainer) error
	UpsertUUStatus(ctx context.Context, hostID string, s models.UnattendedUpgradesStatus) error
	InsertUURunIfNew(ctx context.Context, hostID string, run models.UURun) (bool, error)
	UpdateUULastRun(ctx context.Context, hostID string, runAt time.Time, pkgCount int) error
	TouchAptLastAction(ctx context.Context, hostID, command string) error
	TouchAptLastUpgradeAt(ctx context.Context, hostID string, t time.Time) error
	GetHost(ctx context.Context, id string) (*models.Host, error)
	UpsertDockerNetworks(ctx context.Context, hostID string, networks []models.DockerNetwork) error
	UpsertComposeProjects(ctx context.Context, hostID string, projects []models.ComposeProject) error
	InsertDiskMetrics(ctx context.Context, metrics []models.DiskMetrics) error
	InsertDiskHealth(ctx context.Context, healthData []models.DiskHealth) error
	InsertNetworkFlowMetrics(ctx context.Context, hostID string, report *models.NetworkFlowsReport) error
	UpdateHostCustomTasks(ctx context.Context, hostID, tasksJSON string) error
	UpdateHostTasksConfigYAML(ctx context.Context, hostID, yaml string) error
	UpdateHostResticProfiles(ctx context.Context, hostID, profilesJSON string) error
	UpdateHostResticGroups(ctx context.Context, hostID, groupsJSON string) error
	UpdateHostCollectors(ctx context.Context, hostID, collectorsJSON string) error
	UpdateHostDiagnostics(ctx context.Context, hostID, diagnosticsJSON string) error
	UpdateHostWebLogs(ctx context.Context, hostID string, report *models.WebLogReport) error
	InsertWebLogSnapshot(ctx context.Context, hostID string, report *models.WebLogReport) error
	GetRemoteCommandByID(ctx context.Context, id string) (*models.RemoteCommand, error)
	UpdateRemoteCommandStatus(ctx context.Context, id, status, output string) error
	UpdateAuditLogStatus(ctx context.Context, id int64, status, details string) error
	UpdateScheduledTaskStatus(ctx context.Context, id, status string) error
	UpsertAptStatus(ctx context.Context, status *models.AptStatus) error
	UpsertAptPendingPackages(ctx context.Context, status *models.AptStatus) error
	UpsertAptRepositoryHealth(ctx context.Context, hostID string, problems []models.AptRepositoryProblem) (bool, error)
	UpsertResticStatus(ctx context.Context, hostID string, status *models.ResticStatus) error
	GetRecentCommandsByHost(ctx context.Context, hostID string, limit int) ([]models.RemoteCommand, error)
	GetMetricsHistory(ctx context.Context, hostID string, hours int) ([]models.SystemMetrics, error)
	GetMetricsAggregatesByType(ctx context.Context, hostID string, hours int, aggregationType string) ([]models.SystemMetrics, error)
	GetMetricsSummary(ctx context.Context, hostIDs []string, hours, bucketMinutes int) ([]models.SystemMetricsSummary, error)
	CreateAuditLog(ctx context.Context, username, action, hostID, ipAddress, details, status string) (int64, error)
	CreateCompletedRemoteCommand(ctx context.Context, hostID, module, action, target, output, triggeredBy string, status string, auditLogID *int64) error
}

// Service holds the agent-protocol use-cases + the completion-listener registry.
type Service struct {
	repo                Repository
	cfg                 *config.Config
	streamHub           StreamHub
	notifPusher         NotificationPusher
	bus                 *events.Bus
	exposure            ExposureIngestor
	completionListeners []CommandCompletionListener
	completionMu        sync.RWMutex
	interceptors        []CommandInterceptor
}

// ExposureIngestor stores a host's passive network-exposure report and derives
// its findings (satisfied by *exposure.Service). Optional: nil disables ingestion.
type ExposureIngestor interface {
	Ingest(ctx context.Context, hostID string, report *models.ExposureReport) error
}

// SetExposureIngestor wires the exposure domain after construction (it depends
// on the same repository, but keeping it a port avoids an import cycle).
func (s *Service) SetExposureIngestor(i ExposureIngestor) { s.exposure = i }

func NewService(repo Repository, cfg *config.Config, streamHub StreamHub, notifPusher NotificationPusher, bus *events.Bus) *Service {
	return &Service{repo: repo, cfg: cfg, streamHub: streamHub, notifPusher: notifPusher, bus: bus}
}

func (s *Service) AddCompletionListener(listener CommandCompletionListener) {
	if listener == nil {
		return
	}
	s.completionMu.Lock()
	defer s.completionMu.Unlock()
	s.completionListeners = append(s.completionListeners, listener)
}

// AddCommandInterceptor registers an interceptor. Call it during wiring,
// before the server starts serving agents.
func (s *Service) AddCommandInterceptor(i CommandInterceptor) {
	if i == nil {
		return
	}
	s.completionMu.Lock()
	defer s.completionMu.Unlock()
	s.interceptors = append(s.interceptors, i)
}

func (s *Service) commandInterceptors() []CommandInterceptor {
	s.completionMu.RLock()
	defer s.completionMu.RUnlock()
	return append([]CommandInterceptor(nil), s.interceptors...)
}

// ReportResult is the outcome of an agent report: the commands to run + whether
// the agent should stop collecting CPU/RAM (Proxmox is the metrics source).
type ReportResult struct {
	Commands    []models.PendingCommand
	SkipMetrics bool
}

// ReceiveReport ingests a full agent report and returns the pending commands.
// safeHostID is the log-sanitized host id (newlines stripped) for log lines.
func (s *Service) ReceiveReport(ctx context.Context, hostID, safeHostID string, report *models.AgentReport) (*ReportResult, error) {
	prevStatus := s.repo.GetHostStatus(ctx, hostID)

	if err := s.repo.UpdateHostStatus(ctx, hostID, "online"); err != nil {
		slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to update host %s status to online: %v", safeHostID, err))
	}

	// On reconnect, fail any 'running' commands from the previous dead session.
	if prevStatus == "offline" {
		if err := s.repo.FailRunningCommandsOnAgentReconnect(ctx, hostID); err != nil {
			slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to cleanup running commands on reconnect for host %s: %v", safeHostID, err))
		}
	}

	// This report proves the agent is alive: keep its in-flight commands fresh so the
	// stalled-command reaper below never fails a long-running command (e.g. a first
	// apt update + CVE enrichment) out from under a working agent. Must run before the
	// cleanup so a just-bumped command is not reaped in the same cycle.
	if err := s.repo.TouchRunningCommandsActivity(ctx, hostID); err != nil {
		slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to refresh running command activity for host %s: %v", safeHostID, err))
	}

	if err := s.repo.CleanupHostStalledCommands(ctx, hostID, 10); err != nil {
		slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to cleanup stalled commands for host %s: %v", safeHostID, err))
	}
	if err := s.repo.FailOverdueCommands(ctx, hostID); err != nil {
		slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to fail overdue commands for host %s: %v", safeHostID, err))
	}

	proxmoxIsMetricsSource := s.proxmoxIsMetricsSource(ctx, hostID)

	if err := s.storeMetrics(ctx, hostID, report, proxmoxIsMetricsSource); err != nil {
		return nil, apperr.Internal(err)
	}
	s.storeContainersAndPackages(ctx, hostID, safeHostID, report)
	s.storeDiskAndMetadata(ctx, hostID, safeHostID, report)

	commands, err := s.repo.ClaimPendingRemoteCommands(ctx, hostID)
	if err != nil {
		slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to get pending commands for host %s: %v", safeHostID, err))
	}
	if commands == nil {
		commands = []models.PendingCommand{}
	}
	for _, i := range s.commandInterceptors() {
		commands = i.PrepareClaimed(ctx, hostID, commands)
	}

	// A report refreshes everything the live views render for this host, so wake
	// the relevant snapshot subscribers (nil-safe when no bus is wired).
	s.bus.PublishAll(events.TopicDashboard, events.TopicDocker, events.TopicNetwork, events.TopicApt)
	s.bus.Publish(events.HostTopic(hostID))

	return &ReportResult{Commands: commands, SkipMetrics: proxmoxIsMetricsSource}, nil
}

// ReportCommandResult records a command's terminal result, updates linked records,
// streams the status and fans out to completion listeners.
func (s *Service) ReportCommandResult(ctx context.Context, hostID string, result models.CommandResult) error {
	cmd, err := s.repo.GetRemoteCommandByID(ctx, result.CommandID)
	if err != nil || cmd.HostID != hostID {
		return apperr.Forbidden("command does not belong to host")
	}
	if err := s.repo.UpdateRemoteCommandStatus(ctx, result.CommandID, result.Status, result.Output); err != nil {
		return apperr.Failed("failed to update command")
	}

	if cmd.AuditLogID != nil {
		details := ""
		if result.Status == "failed" {
			details = truncateOutput(result.Output, 2000)
		}
		if err := s.repo.UpdateAuditLogStatus(ctx, *cmd.AuditLogID, result.Status, details); err != nil {
			slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to update audit log %d for command %s: %v", *cmd.AuditLogID, logging.Sanitize(result.CommandID), err))
		}
	}

	s.streamHub.BroadcastStatus(result.CommandID, result.Status, result.Output)

	if cmd.ScheduledTaskID != nil && (result.Status == "completed" || result.Status == "failed") {
		if err := s.repo.UpdateScheduledTaskStatus(ctx, *cmd.ScheduledTaskID, result.Status); err != nil {
			slog.ErrorContext(ctx, fmt.Sprintf("Failed to update scheduled task %s status: %v", *cmd.ScheduledTaskID, err))
		}
	}

	if result.Status == "completed" || result.Status == "failed" {
		s.completionMu.RLock()
		listeners := make([]CommandCompletionListener, len(s.completionListeners))
		copy(listeners, s.completionListeners)
		s.completionMu.RUnlock()
		for _, listener := range listeners {
			commandID, status := result.CommandID, result.Status
			safego.Go(ctx, "command-completion-listener", func() { listener.HandleCommandCompletion(commandID, status) })
		}
	}

	if cmd.Module == "apt" {
		// Whatever the outcome: a failed update or a refused correction is when
		// the reading matters most.
		s.applyAptRepositories(ctx, cmd.HostID, result.AptRepositories)
		if result.Status == "completed" {
			action := cmd.Action
			// A correction ends with a full apt-get update: it counts as one,
			// under the same condition as the command, no repository in error.
			if action == models.AptRepositoryAction && listsUpdated(result.AptRepositories) {
				action = "update"
			}
			_ = s.repo.TouchAptLastAction(ctx, cmd.HostID, action)
			if result.AptStatus != nil {
				result.AptStatus.HostID = cmd.HostID
				// Partial, not UpsertAptStatus: this is the fast, CVE-free package
				// count bundled into the terminal command report (handler_apt.go's
				// CollectAPTFast) — a full upsert here would wipe the real
				// security_updates/cve_list back to 0/"[]" until the slower,
				// out-of-band CVE-enriched refresh (UpdateAptStatus, below) lands.
				if err := s.repo.UpsertAptPendingPackages(ctx, result.AptStatus); err != nil {
					slog.ErrorContext(ctx, fmt.Sprintf("Failed to update APT status: %v", err))
				}
			}
			// Same fast-refresh treatment for install_uu/toggle_uu/configure_uu/run_uu:
			// see applyUUReport's doc comment for why this can't just wait for the
			// next periodic report.
			if result.UnattendedUpgrades != nil {
				safeHostID := strings.ReplaceAll(strings.ReplaceAll(cmd.HostID, "\n", ""), "\r", "")
				s.applyUUReport(ctx, cmd.HostID, safeHostID, result.UnattendedUpgrades)
			}
		}
		// Published on failure too, not just completed: the apt/host-detail WS
		// snapshots (and every history-driven "command still running" badge/
		// spinner they feed — AptHostCard.vue's activeCommand, HostAptTab.vue's
		// button spinners) are built from remote_commands' status, which
		// UpdateRemoteCommandStatus above already set to "failed". Without this
		// publish on the failed branch, that status change never reaches those
		// snapshot subscribers — the command-stream WS (BroadcastStatus above)
		// still correctly shows the live console as failed, but the card/tab's
		// own spinner, sourced from the stale snapshot, keeps spinning until the
		// next unrelated report or the 60s safety-interval rebuild happens to
		// touch this host.
		if result.Status == "completed" || result.Status == "failed" {
			s.bus.Publish(events.TopicApt)
			s.bus.Publish(events.HostTopic(cmd.HostID))
		}
	}
	return nil
}

// StreamCommandOutput relays a live output chunk after verifying host
// ownership, and reports whether an operator asked to cancel the command so
// the handler can tell the agent in its answer.
func (s *Service) StreamCommandOutput(ctx context.Context, hostID, commandID, chunk string) (bool, error) {
	cmd, err := s.repo.GetRemoteCommandByID(ctx, commandID)
	if err != nil || cmd.HostID != hostID {
		return false, apperr.Forbidden("command does not belong to host")
	}
	s.streamHub.Broadcast(commandID, chunk)
	for _, i := range s.commandInterceptors() {
		if i.CancelRequested(commandID) {
			return true, nil
		}
	}
	return false, nil
}

// UpdateAptStatus upserts a host's APT status pushed out-of-band by the agent.
// The agent reports an apt command's terminal status immediately, then pushes the
// CVE-enriched APT snapshot here once the (slow, network-bound) enrichment finishes,
// so command completion is never blocked on it. Publishes the apt topic so the
// event-driven snapshots refresh.
func (s *Service) UpdateAptStatus(ctx context.Context, hostID string, status *models.AptStatus) error {
	if status == nil {
		return apperr.Validation("apt status is required")
	}
	status.HostID = hostID
	if err := s.repo.UpsertAptStatus(ctx, status); err != nil {
		return apperr.Failed("failed to update apt status")
	}
	s.bus.Publish(events.TopicApt)
	s.bus.Publish(events.HostTopic(hostID))
	return nil
}

// UpdateResticStatus upserts a host's Restic status pushed out-of-band by the
// agent — used right after a run_backup command completes, so the UI reflects
// the fresh state without waiting for the next periodic report.
func (s *Service) UpdateResticStatus(ctx context.Context, hostID string, status *models.ResticStatus) error {
	if status == nil {
		return apperr.Validation("restic status is required")
	}
	if err := s.repo.UpsertResticStatus(ctx, hostID, status); err != nil {
		return apperr.Failed("failed to update restic status")
	}
	s.bus.Publish(events.HostTopic(hostID))
	return nil
}

// HostCommandHistory returns recent commands for a host (never nil).
func (s *Service) HostCommandHistory(ctx context.Context, hostID string, limit int) ([]models.RemoteCommand, error) {
	cmds, err := s.repo.GetRecentCommandsByHost(ctx, hostID, limit)
	if err != nil {
		return nil, err
	}
	if cmds == nil {
		cmds = []models.RemoteCommand{}
	}
	return cmds, nil
}

// MetricsHistory returns raw metric history (never nil).
func (s *Service) MetricsHistory(ctx context.Context, hostID string, hours int) ([]models.SystemMetrics, error) {
	metrics, err := s.repo.GetMetricsHistory(ctx, hostID, hours)
	if err != nil {
		return nil, err
	}
	if metrics == nil {
		metrics = []models.SystemMetrics{}
	}
	return metrics, nil
}

// MetricsAggregated returns metrics with an aggregation chosen by time range and
// the aggregation type used (raw / hour / day).
func (s *Service) MetricsAggregated(ctx context.Context, hostID string, hours int) ([]models.SystemMetrics, string, error) {
	var metrics []models.SystemMetrics
	var err error
	var aggType string
	switch {
	case hours <= 24:
		metrics, err = s.repo.GetMetricsHistory(ctx, hostID, hours)
		aggType = "raw"
	case hours <= 720:
		metrics, err = s.repo.GetMetricsAggregatesByType(ctx, hostID, hours, "hour")
		aggType = "hour"
	default:
		metrics, err = s.repo.GetMetricsAggregatesByType(ctx, hostID, hours, "day")
		aggType = "day"
	}
	if err != nil {
		return nil, "", err
	}
	if metrics == nil {
		metrics = []models.SystemMetrics{}
	}
	return metrics, aggType, nil
}

// MetricsSummary returns the global metric summary (never nil).
func (s *Service) MetricsSummary(ctx context.Context, hostIDs []string, hours, bucketMinutes int) ([]models.SystemMetricsSummary, error) {
	summary, err := s.repo.GetMetricsSummary(ctx, hostIDs, hours, bucketMinutes)
	if err != nil {
		return nil, err
	}
	if summary == nil {
		summary = []models.SystemMetricsSummary{}
	}
	return summary, nil
}

// LogAuditAction records an agent-reported action (+ a completed remote_command
// when a module is given so it appears in the commands history).
func (s *Service) LogAuditAction(ctx context.Context, hostID, module, action, status, details, clientIP string) error {
	auditAction := action
	if module != "" {
		auditAction = module + "_" + action
	}
	auditLogID, err := s.repo.CreateAuditLog(ctx, "agent", auditAction, hostID, clientIP, details, status)
	if err != nil {
		slog.ErrorContext(ctx, fmt.Sprintf("Failed to log audit action: %v", err))
		return apperr.Failed("failed to record audit log")
	}
	if module != "" {
		var auditIDPtr *int64
		if auditLogID != 0 {
			auditIDPtr = &auditLogID
		}
		if cerr := s.repo.CreateCompletedRemoteCommand(ctx, hostID, module, action, "", details, "agent", status, auditIDPtr); cerr != nil {
			slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to create self-reported command record: %v", cerr))
		}
	}
	if action == "update" && status == "completed" {
		_ = s.repo.TouchAptLastAction(ctx, hostID, "update")
	}
	// A self-reported command shows up in the apt history + host views.
	if module != "" {
		s.bus.Publish(events.TopicApt)
		s.bus.Publish(events.HostTopic(hostID))
	}
	return nil
}

// ===== ingest helpers =====

func (s *Service) proxmoxIsMetricsSource(ctx context.Context, hostID string) bool {
	proxmoxIsMetricsSource := false
	if link, err := s.repo.GetProxmoxGuestLinkByHost(ctx, hostID); err == nil && link != nil {
		switch link.MetricsSource {
		case "proxmox":
			proxmoxIsMetricsSource = true
		case "auto":
			if fresh, err := s.repo.IsProxmoxGuestDataFresh(ctx, hostID); err == nil {
				proxmoxIsMetricsSource = fresh
			}
		}
	}
	if proxmoxIsMetricsSource && s.repo.IsHostUsedAsProxmoxCPUTempSource(ctx, hostID) {
		proxmoxIsMetricsSource = false
	}
	if proxmoxIsMetricsSource && s.repo.IsHostUsedAsProxmoxFanRPMSource(ctx, hostID) {
		proxmoxIsMetricsSource = false
	}
	return proxmoxIsMetricsSource
}

// storeMetrics persists host info + metrics. Returns a non-nil error only for the
// fatal cases (uptime/metrics insert) that must surface as HTTP 500.
func (s *Service) storeMetrics(ctx context.Context, hostID string, report *models.AgentReport, proxmoxIsMetricsSource bool) error {
	if report.Metrics != nil {
		update := models.HostUpdate{
			Hostname:     stringPtrIfNotEmpty(report.Metrics.Hostname),
			OS:           stringPtrIfNotEmpty(report.Metrics.OS),
			AgentVersion: stringPtrIfNotEmpty(report.AgentVersion),
		}
		if update.Hostname != nil || update.OS != nil || update.AgentVersion != nil {
			if err := s.repo.UpdateHost(ctx, hostID, &update); err != nil {
				slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to update host %s: %v", logging.Sanitize(hostID), err))
			}
		}
		if proxmoxIsMetricsSource {
			if err := s.repo.InsertUptimeMetrics(ctx, hostID, report.Metrics.Uptime, report.Metrics.Hostname); err != nil {
				return fmt.Errorf("failed to store uptime")
			}
		} else {
			report.Metrics.HostID = hostID
			report.Metrics.Timestamp = time.Now()
			if _, err := s.repo.InsertMetrics(ctx, report.Metrics); err != nil {
				return fmt.Errorf("failed to store metrics")
			}
		}
		return nil
	}
	if report.AgentVersion != "" {
		update := models.HostUpdate{AgentVersion: stringPtrIfNotEmpty(report.AgentVersion)}
		if err := s.repo.UpdateHost(ctx, hostID, &update); err != nil {
			slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to update host %s: %v", logging.Sanitize(hostID), err))
		}
	}
	return nil
}

// applyUUReport upserts a host's unattended-upgrades status and inserts any
// newly-seen runs (cursor-based, so already-recorded runs are skipped).
// Shared by both places a fresh UnattendedUpgradesStatus can arrive: every
// periodic report (storeContainersAndPackages, below) and the fast,
// synchronous snapshot bundled into a UU command's terminal CommandResult
// (ReportCommandResult) — without the latter, the UU section of the UI stayed
// stale until the agent's next periodic report landed, well after the
// install/toggle/configure/run-now command that triggered the change had
// already completed.
func (s *Service) applyUUReport(ctx context.Context, hostID, safeHostID string, uu *models.UnattendedUpgradesStatus) {
	if uu == nil {
		return
	}
	if err := s.repo.UpsertUUStatus(ctx, hostID, *uu); err != nil {
		slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to store UU status for host %s: %v", safeHostID, err))
	}
	for _, run := range uu.NewRuns {
		isNew, err := s.repo.InsertUURunIfNew(ctx, hostID, run)
		if err != nil {
			slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to insert UU run for host %s: %v", safeHostID, err))
			continue
		}
		if isNew {
			_ = s.repo.UpdateUULastRun(ctx, hostID, run.RunAt, len(run.Packages))
			_ = s.repo.TouchAptLastAction(ctx, hostID, "update")
			if len(run.Packages) > 0 {
				_ = s.repo.TouchAptLastUpgradeAt(ctx, hostID, run.RunAt)
				hostname := hostID
				if host, err := s.repo.GetHost(ctx, hostID); err == nil && host != nil {
					hostname = host.Hostname
				}
				s.pushUUNotification(hostname, hostID, run)
			}
		}
	}
}

// applyAptRepositories stores a reading of the repositories and says whether it
// changed anything. Nil means the agent said nothing about them.
func (s *Service) applyAptRepositories(ctx context.Context, hostID string, report *models.AptRepositoryReport) bool {
	if report == nil {
		return false
	}
	changed, err := s.repo.UpsertAptRepositoryHealth(ctx, hostID, report.Bounded())
	if err != nil {
		slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to store apt repository health for host %s: %v", logging.Sanitize(hostID), err))
		return false
	}
	return changed
}

func (s *Service) storeContainersAndPackages(ctx context.Context, hostID, safeHostID string, report *models.AgentReport) {
	if report.Docker != nil {
		for i := range report.Docker.Containers {
			report.Docker.Containers[i].HostID = hostID
		}
		if err := s.repo.UpsertDockerContainers(ctx, hostID, report.Docker.Containers); err != nil {
			slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to store docker containers for host %s: %v", safeHostID, err))
		}
	}

	s.applyUUReport(ctx, hostID, safeHostID, report.UnattendedUpgrades)

	if report.AptStatus != nil {
		report.AptStatus.HostID = hostID
		// Partial, not UpsertAptStatus — same reasoning as the live-dispatch
		// command-result path above: this is a fast, CVE-free snapshot, and a
		// full upsert would wipe security_updates/cve_list back to 0/"[]" until
		// the next out-of-band CVE-enriched refresh lands.
		if err := s.repo.UpsertAptPendingPackages(ctx, report.AptStatus); err != nil {
			slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to update APT status after UU run for host %s: %v", safeHostID, err))
		} else {
			s.bus.Publish(events.TopicApt)
		}
	}

	if s.applyAptRepositories(ctx, hostID, report.AptRepositories) {
		s.bus.Publish(events.TopicApt)
	}

	if report.DockerNetworks != nil {
		dbNetworks := make([]models.DockerNetwork, 0, len(report.DockerNetworks))
		for _, n := range report.DockerNetworks {
			dbNetworks = append(dbNetworks, models.DockerNetwork{
				ID:           fmt.Sprintf("%s-%s", hostID, n.NetworkID),
				HostID:       hostID,
				NetworkID:    n.NetworkID,
				Name:         n.Name,
				Driver:       n.Driver,
				Scope:        n.Scope,
				ContainerIDs: n.ContainerIDs,
				UpdatedAt:    time.Now(),
			})
		}
		if err := s.repo.UpsertDockerNetworks(ctx, hostID, dbNetworks); err != nil {
			slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to store docker networks for host %s: %v", safeHostID, err))
		}
	}

	if report.ComposeProjects != nil {
		if err := s.repo.UpsertComposeProjects(ctx, hostID, report.ComposeProjects); err != nil {
			slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to store compose projects for host %s: %v", safeHostID, err))
		}
	}

	if report.Restic != nil {
		if err := s.repo.UpsertResticStatus(ctx, hostID, report.Restic); err != nil {
			slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to store restic status for host %s: %v", safeHostID, err))
		}
	}
}

func (s *Service) storeDiskAndMetadata(ctx context.Context, hostID, safeHostID string, report *models.AgentReport) {
	if len(report.DiskMetrics) > 0 {
		batchTime := time.Now()
		for i := range report.DiskMetrics {
			report.DiskMetrics[i].HostID = hostID
			report.DiskMetrics[i].Timestamp = batchTime
		}
		if err := s.repo.InsertDiskMetrics(ctx, report.DiskMetrics); err != nil {
			slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to store disk metrics for host %s: %v", safeHostID, err))
		}
	}

	if len(report.DiskHealth) > 0 {
		for i := range report.DiskHealth {
			report.DiskHealth[i].HostID = hostID
			report.DiskHealth[i].CollectedAt = time.Now()
		}
		if err := s.repo.InsertDiskHealth(ctx, report.DiskHealth); err != nil {
			slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to store disk health for host %s: %v", safeHostID, err))
		}
	}

	// report.NetworkFlows is always sent when collect_network_flows is enabled
	// (even Available=false — a capability flag, not an error), but only ever
	// worth a write when it actually carries talkers/others for this cycle.
	if report.NetworkFlows != nil && report.NetworkFlows.Available {
		if err := s.repo.InsertNetworkFlowMetrics(ctx, hostID, report.NetworkFlows); err != nil {
			slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to store network flow metrics for host %s: %v", safeHostID, err))
		}
	}

	if report.Exposure != nil && s.exposure != nil {
		if err := s.exposure.Ingest(ctx, hostID, report.Exposure); err != nil {
			slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to store exposure for host %s: %v", safeHostID, err))
		}
	}

	if report.CustomTasks != nil {
		if b, err := json.Marshal(report.CustomTasks); err == nil {
			if err := s.repo.UpdateHostCustomTasks(ctx, hostID, string(b)); err != nil {
				slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to store custom tasks for host %s: %v", safeHostID, err))
			}
		}
	}

	if report.TasksConfigYAML != "" {
		if err := s.repo.UpdateHostTasksConfigYAML(ctx, hostID, report.TasksConfigYAML); err != nil {
			slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to store tasks config YAML for host %s: %v", safeHostID, err))
		}
	}

	if report.ResticProfiles != nil {
		if b, err := json.Marshal(report.ResticProfiles); err == nil {
			if err := s.repo.UpdateHostResticProfiles(ctx, hostID, string(b)); err != nil {
				slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to store restic profiles for host %s: %v", safeHostID, err))
			}
		}
	}

	if report.ResticGroups != nil {
		if b, err := json.Marshal(report.ResticGroups); err == nil {
			if err := s.repo.UpdateHostResticGroups(ctx, hostID, string(b)); err != nil {
				slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to store restic groups for host %s: %v", safeHostID, err))
			}
		}
	}

	if report.Capabilities != nil {
		if b, err := json.Marshal(report.Capabilities); err == nil {
			if err := s.repo.UpdateHostCollectors(ctx, hostID, string(b)); err != nil {
				slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to store collectors for host %s: %v", safeHostID, err))
			}
		}
	}

	// Unlike ResticProfiles (only meaningfully present when configured), a
	// current agent always sends Diagnostics — even as an
	// empty array once a prior misconfiguration is fixed — specifically so
	// this write always fires and clears a resolved issue. Only a
	// pre-diagnostics agent binary would decode this as nil; skipping that
	// case (rather than clobbering with an empty write) is intentional.
	if report.Diagnostics != nil {
		if b, err := json.Marshal(report.Diagnostics); err == nil {
			if err := s.repo.UpdateHostDiagnostics(ctx, hostID, string(b)); err != nil {
				slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to store diagnostics for host %s: %v", safeHostID, err))
			}
		}
	}

	if report.WebLogs != nil {
		// The agent no longer decides what's suspicious (see
		// models.ThreatSummary's doc comment) — both repo calls below
		// classify server-side (internal/threatdetect) before they persist.
		if err := s.repo.UpdateHostWebLogs(ctx, hostID, report.WebLogs); err != nil {
			slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to update web logs cache for host %s: %v", safeHostID, err))
		}
		if err := s.repo.InsertWebLogSnapshot(ctx, hostID, report.WebLogs); err != nil {
			slog.ErrorContext(ctx, fmt.Sprintf("Warning: failed to insert web logs snapshot for host %s: %v", safeHostID, err))
		}
	}
}

// pushUUNotification sends a browser + ntfy notification when unattended-upgrades
// installs packages.
func (s *Service) pushUUNotification(hostname, hostID string, run models.UURun) {
	pkgCount := len(run.Packages)
	title := fmt.Sprintf("Mises à jour auto — %s", hostname)
	msg := fmt.Sprintf("%d paquet(s) installé(s) : %s", pkgCount, strings.Join(run.Packages, ", "))
	if len(msg) > 200 {
		msg = msg[:197] + "..."
	}
	if s.notifPusher != nil {
		s.notifPusher.Broadcast(models.WSUnattendedUpgradeMessage{
			Type: "unattended_upgrade",
			Notification: models.WSUUNotification{
				ID:            fmt.Sprintf("uu:%s:%d", hostID, run.RunAt.UnixNano()),
				Type:          "unattended_upgrade",
				HostID:        hostID,
				HostName:      hostname,
				Packages:      run.Packages,
				PkgCount:      pkgCount,
				RunAt:         run.RunAt,
				BrowserNotify: true,
				Title:         title,
				Message:       msg,
			},
		})
	}
	if s.cfg.NotifyURL != "" {
		n := notify.New()
		if err := n.SendNtfy(s.cfg, s.cfg.NotifyURL, title, msg, ""); err != nil {
			slog.Error("UU ntfy notification failed", slog.String("host_id", logging.Sanitize(hostID)), slog.Any("err", err))
		}
	}
}

func truncateOutput(str string, max int) string {
	if max <= 0 || len(str) <= max {
		return str
	}
	return str[:max] + "..."
}

func stringPtrIfNotEmpty(value string) *string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return &value
}

// listsUpdated reports that apt gave no error on any repository; a missing
// reading says nothing.
func listsUpdated(r *models.AptRepositoryReport) bool {
	return r != nil && !slices.ContainsFunc(r.Problems, func(p models.AptRepositoryProblem) bool { return p.Message != "" })
}
