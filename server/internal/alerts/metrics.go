package alerts

import (
	"context"
	"strings"
	"time"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/services/logdetect"
)

// guestReadingMaxAge is the age from which a Proxmox reading no longer counts
// toward a rule's duration: the connection is not being read any more.
const guestReadingMaxAge = 15 * time.Minute

// GetMetricValue retrieves the current value of a metric for a host according to a rule.
func GetMetricValue(ctx context.Context, db *database.DB, host models.Host, rule models.AlertRule) (float64, bool) {
	if scopedRule, ok := proxmoxScopedRuleForSyntheticTarget(rule, host.ID); ok {
		rule = scopedRule
	}

	now := time.Now()

	if key, ok := logdetect.MetricKey(rule.Metric); ok {
		// Matches of a log detection rule on this host over the rule's window;
		// unknown until the rule has been evaluated once.
		n, evaluated, err := db.LogDetectionCount(ctx, key, host.ID)
		if err != nil || !evaluated {
			return 0, false
		}
		return float64(n), true
	}

	if rule.Metric == logdetect.SilenceMetric {
		// Seconds since the host last had a log stored; unknown for a host
		// that has never shipped logs.
		secs, known, err := db.HostLogSilenceSeconds(ctx, host.ID)
		if err != nil || !known {
			return 0, false
		}
		return secs, true
	}

	if models.IsUPSMetric(rule.Metric) {
		return upsMetricValue(ctx, db, host.ID, rule, now)
	}

	switch rule.Metric {
	case "status_offline":
		if host.Status == "offline" {
			return 1, true
		}
		return 0, true
	case "heartbeat_timeout":
		// Returns seconds since the agent last reported. Threshold is the silence duration in seconds.
		return now.Sub(host.LastSeen).Seconds(), true
	case "cpu", "memory", "disk", "load", "cpu_temperature":
		// When a host is explicitly linked to a Proxmox guest in confirmed+auto mode,
		// CPU/RAM alerts must use guest metrics collected from Proxmox (hypervisor view).
		if rule.Metric == "cpu" || rule.Metric == "memory" {
			if link, err := db.GetProxmoxGuestLinkByHost(ctx, host.ID); err == nil && link != nil && link.Status == "confirmed" && link.MetricsSource == "auto" {
				cpuPct, memPct, ts, err := db.GetLatestProxmoxGuestMetricPercent(ctx, link.GuestID)
				if err == nil {
					if rule.DurationSeconds > 0 && now.Sub(ts) > guestReadingMaxAge {
						return 0, false
					}
					if rule.Metric == "cpu" {
						return cpuPct, true
					}
					return memPct, true
				}
			}
		}

		// The last reading of a silent host says nothing about how long its
		// condition has lasted.
		if rule.DurationSeconds > 0 && host.Status == "offline" {
			return 0, false
		}
		metrics, err := db.GetLatestMetrics(ctx, host.ID)
		if err != nil {
			return 0, false
		}
		switch rule.Metric {
		case "cpu":
			return metrics.CPUUsagePercent, true
		case "cpu_temperature":
			temp, ok := db.GetEffectiveHostCPUTemperature(ctx, host.ID, metrics.CPUTemperature)
			if !ok || temp <= 0 {
				return 0, false
			}
			return temp, true
		case "memory":
			return metrics.MemoryPercent, true
		case "disk":
			// Disk usage now lives in disk_metrics (the legacy disk_info table was
			// removed in V2); take the worst mount point for the host.
			disks, err := db.GetLatestDiskMetrics(ctx, host.ID)
			if err != nil || len(disks) == 0 {
				return 0, false
			}
			maxDisk := 0.0
			for _, d := range disks {
				if d.UsedPercent > maxDisk {
					maxDisk = d.UsedPercent
				}
			}
			return maxDisk, true
		case "load":
			return metrics.LoadAvg1, true
		}
		return 0, false
	case "bandwidth_vs_rolling_avg":
		return resolveBandwidthVsRollingAvg(ctx, db, host.ID, rule)
	case "disk_smart_status":
		// Returns 1 if any disk has FAILED SMART status, 0 otherwise.
		healthData, err := db.GetLatestDiskHealth(ctx, host.ID)
		if err != nil || len(healthData) == 0 {
			return 0, false
		}
		for _, h := range healthData {
			if h.SmartStatus == "FAILED" {
				return 1, true
			}
		}
		return 0, true
	case "disk_temperature":
		// Returns the maximum temperature (°C) across all disks for this host.
		healthData, err := db.GetLatestDiskHealth(ctx, host.ID)
		if err != nil || len(healthData) == 0 {
			return 0, false
		}
		maxTemp := 0.0
		for _, h := range healthData {
			if float64(h.Temperature) > maxTemp {
				maxTemp = float64(h.Temperature)
			}
		}
		return maxTemp, true
	case "proxmox_storage_percent":
		pct := resolveProxmoxStoragePercent(ctx, db, rule)
		return pct, true
	case "proxmox_node_cpu_percent":
		pct := resolveProxmoxNodeCPUPercent(ctx, db, rule)
		return pct, true
	case "proxmox_node_memory_percent":
		pct := resolveProxmoxNodeMemoryPercent(ctx, db, rule)
		return pct, true
	case "proxmox_node_cpu_temperature":
		return resolveProxmoxNodeCPUTemperature(ctx, db, rule), true
	case "proxmox_node_fan_rpm":
		return resolveProxmoxNodeFanRPM(ctx, db, rule), true
	case "proxmox_guest_cpu_percent":
		return resolveProxmoxGuestCPUPercent(ctx, db, rule), true
	case "proxmox_guest_memory_percent":
		return resolveProxmoxGuestMemoryPercent(ctx, db, rule), true
	case "proxmox_node_pending_updates":
		return resolveProxmoxNodePendingUpdates(ctx, db, rule), true
	case "proxmox_recent_failed_tasks_24h":
		return resolveProxmoxRecentFailedTasks24h(ctx, db, rule), true
	case "proxmox_auth_failures_recent":
		return resolveProxmoxAuthFailuresRecent(ctx, db, rule), true
	case "proxmox_disk_failed_count":
		return resolveProxmoxDiskFailedCount(ctx, db, rule), true
	case "proxmox_disk_min_wearout_percent":
		return resolveProxmoxDiskMinWearoutPercent(ctx, db, rule), true
	case "pve_firewall_findings_open", "pve_firewall_max_severity":
		return resolvePVEFirewallMetric(ctx, db, rule)
	case "docker_container_state":
		// host.ID is "docker:container:<db-uuid>".
		// Returns 0 (running/ok), 1.0 (warn state), 2.0 (crit state).
		// threshold_warn=0.5, threshold_crit=1.5, operator='>' are always set by the form.
		containerID := strings.TrimPrefix(host.ID, "docker:container:")
		c, err := db.GetDockerContainerByID(ctx, containerID)
		if err != nil || c == nil {
			return 0, false
		}
		scope := rule.DockerScope
		if scope == nil {
			return 0, false
		}
		for _, s := range scope.CritStates {
			if c.State == s {
				return 2.0, true
			}
		}
		for _, s := range scope.WarnStates {
			if c.State == s {
				return 1.0, true
			}
		}
		return 0.0, true
	case "docker_compose_degraded_services":
		// value = declared - running service count.
		hostID, projectName, ok := parseDockerComposeScopeID(host.ID)
		if !ok {
			return 0, false
		}
		declared, running, err := db.GetDockerComposeServiceCounts(ctx, hostID, projectName)
		if err != nil {
			return 0, false
		}
		degraded := declared - running
		if degraded < 0 {
			degraded = 0
		}
		return float64(degraded), true
	case "restic_backup_age_hours":
		// Hours since the last *successful* backup — prefers the richer
		// ServerSupervisor-dispatched history (backup_runs), falls back to the
		// agent's periodic passive snapshot (restic_status) for hosts whose
		// backups aren't dispatched by ServerSupervisor at all.
		var lastSuccess time.Time
		if run, err := db.GetLatestSuccessfulBackupRunByHost(ctx, host.ID); err == nil && run.FinishedAt != nil {
			lastSuccess = *run.FinishedAt
		} else if status, err := db.GetResticStatus(ctx, host.ID); err == nil && status.LastStatus == "ok" && status.LastRunAt != nil {
			lastSuccess = *status.LastRunAt
		}
		if lastSuccess.IsZero() {
			return 0, false
		}
		return now.Sub(lastSuccess).Hours(), true
	case "restic_repo_size_bytes":
		if run, err := db.GetLatestBackupRunByHost(ctx, host.ID); err == nil && run.RepoSizeBytes != nil {
			return float64(*run.RepoSizeBytes), true
		}
		if status, err := db.GetResticStatus(ctx, host.ID); err == nil && status.RepoSizeBytes != nil {
			return float64(*status.RepoSizeBytes), true
		}
		return 0, false
	case "exposure_max_severity":
		// Rank of the host's most severe open, unacknowledged exposure finding:
		// 0 none, 1 low, 2 medium, 3 high, 4 critical. A host that has never
		// reported exposure data yields 0, not "unknown" — no finding, no alert.
		rank, err := db.ExposureMaxSeverityRank(ctx, host.ID)
		if err != nil {
			return 0, false
		}
		return float64(rank), true
	case "exposure_new_listener":
		n, err := db.CountOpenExposureFindings(ctx, host.ID, "new_listener")
		if err != nil {
			return 0, false
		}
		return float64(n), true
	case "apt_repository_problems":
		// Repositories of the host that cannot be relied on. An agent that does
		// not report them is unknown, not at zero: nothing is evaluated.
		health, err := db.GetAptRepositoryHealth(ctx, host.ID)
		if err != nil || health == nil {
			return 0, false
		}
		return float64(len(health.Problems)), true
	case "uptime_down_count":
		// Global: how many enabled uptime probes are currently DOWN.
		n, err := db.CountDownProbes(ctx)
		if err != nil {
			return 0, false
		}
		return float64(n), true
	case "ssl_min_days_remaining":
		// Global: smallest "days until expiration" across all enabled SSL certs.
		// Returns false (skip evaluation) when no cert has a known valid_to yet.
		days, ok, err := db.GetMinSSLDaysRemaining(ctx)
		if err != nil || !ok {
			return 0, false
		}
		return float64(days), true
	}
	return 0, false
}

// bandwidthCurrentRateWindowSeconds is the short window used as "current
// rate" for bandwidth_vs_rolling_avg — long enough to smooth over a single
// noisy sample at the default 30s agent report_interval (~10 samples), short
// enough to still react quickly to a real spike.
const bandwidthCurrentRateWindowSeconds = 5 * 60

// bandwidthDefaultBaselineWindowSeconds is used when
// AlertRule.BaselineWindowSeconds is unset (nil) — 1h, the shortest of the
// three presets the frontend offers (1h/6h/24h). Existing rules of every
// other metric never set this field, so this default only matters for a
// bandwidth_vs_rolling_avg rule created before the field existed.
const bandwidthDefaultBaselineWindowSeconds = 3600

// resolveBandwidthVsRollingAvg implements the bandwidth_vs_rolling_avg
// metric: value = (current bandwidth rate / rolling baseline rate) * 100,
// so the rule's existing threshold_warn/threshold_crit columns read
// naturally as "N% of baseline" with zero changes to severity.go's generic
// value-vs-threshold comparison. Both rates come from the same
// GetBandwidthRateBytesPerSec primitive (MAX-MIN counter delta / elapsed
// time), just over two different window lengths ending "now": a short one
// for "current rate" and the rule's configured window for the baseline.
//
// Returns (0, false) — this package's standard "not applicable / no data
// yet" signal (see e.g. cpu_temperature/disk_smart_status above) — when
// either window has too few samples, or when the baseline rate is zero
// (division-by-zero guard; a host with literally zero baseline traffic has
// no meaningful "% of baseline" to report).
func resolveBandwidthVsRollingAvg(ctx context.Context, db *database.DB, hostID string, rule models.AlertRule) (float64, bool) {
	baselineWindowSeconds := bandwidthDefaultBaselineWindowSeconds
	if rule.BaselineWindowSeconds != nil && *rule.BaselineWindowSeconds > 0 {
		baselineWindowSeconds = *rule.BaselineWindowSeconds
	}

	currentRate, ok := db.GetBandwidthRateBytesPerSec(ctx, hostID, bandwidthCurrentRateWindowSeconds)
	if !ok {
		return 0, false
	}
	baselineRate, ok := db.GetBandwidthRateBytesPerSec(ctx, hostID, baselineWindowSeconds)
	if !ok {
		return 0, false
	}
	if baselineRate <= 0 {
		return 0, false
	}
	return (currentRate / baselineRate) * 100, true
}

// parseDockerComposeScopeID splits the engine's synthetic compose-scope host
// ID, "docker:compose:<host-id>:<project-name>" (built in engine.go's
// buildDockerEvaluationTargets), back into its host ID and project name. Used
// both to resolve the metric (here) and to resolve the remediation command's
// target (notify.go's triggerAlertCommand) — keep both in sync if this ID
// format ever changes.
func parseDockerComposeScopeID(scopeID string) (hostID, projectName string, ok bool) {
	rest := strings.TrimPrefix(scopeID, "docker:compose:")
	idx := strings.Index(rest, ":")
	if idx < 0 {
		return "", "", false
	}
	return rest[:idx], rest[idx+1:], true
}

func resolveProxmoxStoragePercent(ctx context.Context, db *database.DB, rule models.AlertRule) float64 {
	scope := proxmoxScopeFromRule(rule)
	if scope == nil || scope.ScopeMode == "" || scope.ScopeMode == "global" {
		return db.GetMaxProxmoxStorageUsagePercent(ctx)
	}

	switch scope.ScopeMode {
	case "connection":
		if scope.ConnectionID == "" {
			return db.GetMaxProxmoxStorageUsagePercent(ctx)
		}
		return db.GetMaxProxmoxStorageUsagePercentByConnection(ctx, scope.ConnectionID)
	case "node":
		if scope.NodeID == "" {
			return db.GetMaxProxmoxStorageUsagePercent(ctx)
		}
		return db.GetMaxProxmoxStorageUsagePercentByNode(ctx, scope.NodeID)
	case "storage":
		if scope.StorageID == "" {
			return db.GetMaxProxmoxStorageUsagePercent(ctx)
		}
		return db.GetProxmoxStorageUsagePercentByStorage(ctx, scope.StorageID)
	default:
		return db.GetMaxProxmoxStorageUsagePercent(ctx)
	}
}

// resolveProxmoxNodeCPUPercent returns the CPU usage for a Proxmox node metric
// based on the scope defined in the rule (global, connection, or node).
func resolveProxmoxNodeCPUPercent(ctx context.Context, db *database.DB, rule models.AlertRule) float64 {
	scope := proxmoxScopeFromRule(rule)
	if scope == nil || scope.ScopeMode == "" || scope.ScopeMode == "global" {
		return db.GetMaxProxmoxNodeCPUUsagePercent(ctx)
	}

	switch scope.ScopeMode {
	case "connection":
		if scope.ConnectionID == "" {
			return db.GetMaxProxmoxNodeCPUUsagePercent(ctx)
		}
		return db.GetMaxProxmoxNodeCPUUsagePercentByConnection(ctx, scope.ConnectionID)
	case "node":
		if scope.NodeID == "" {
			return db.GetMaxProxmoxNodeCPUUsagePercent(ctx)
		}
		return db.GetProxmoxNodeCPUUsagePercentByNode(ctx, scope.NodeID)
	default:
		return db.GetMaxProxmoxNodeCPUUsagePercent(ctx)
	}
}

// resolveProxmoxNodeMemoryPercent returns the memory usage for a Proxmox node metric
// based on the scope defined in the rule (global, connection, or node).
func resolveProxmoxNodeMemoryPercent(ctx context.Context, db *database.DB, rule models.AlertRule) float64 {
	scope := proxmoxScopeFromRule(rule)
	if scope == nil || scope.ScopeMode == "" || scope.ScopeMode == "global" {
		return db.GetMaxProxmoxNodeMemoryUsagePercent(ctx)
	}

	switch scope.ScopeMode {
	case "connection":
		if scope.ConnectionID == "" {
			return db.GetMaxProxmoxNodeMemoryUsagePercent(ctx)
		}
		return db.GetMaxProxmoxNodeMemoryUsagePercentByConnection(ctx, scope.ConnectionID)
	case "node":
		if scope.NodeID == "" {
			return db.GetMaxProxmoxNodeMemoryUsagePercent(ctx)
		}
		return db.GetProxmoxNodeMemoryUsagePercentByNode(ctx, scope.NodeID)
	default:
		return db.GetMaxProxmoxNodeMemoryUsagePercent(ctx)
	}
}

func resolveProxmoxNodeCPUTemperature(ctx context.Context, db *database.DB, rule models.AlertRule) float64 {
	scope := proxmoxScopeFromRule(rule)
	if scope == nil || scope.ScopeMode == "" || scope.ScopeMode == "global" {
		return db.GetMaxProxmoxNodeCPUTemperature(ctx)
	}

	switch scope.ScopeMode {
	case "connection":
		if scope.ConnectionID == "" {
			return db.GetMaxProxmoxNodeCPUTemperature(ctx)
		}
		return db.GetMaxProxmoxNodeCPUTemperatureByConnection(ctx, scope.ConnectionID)
	case "node":
		if scope.NodeID == "" {
			return db.GetMaxProxmoxNodeCPUTemperature(ctx)
		}
		return db.GetProxmoxNodeCPUTemperatureByNode(ctx, scope.NodeID)
	default:
		return db.GetMaxProxmoxNodeCPUTemperature(ctx)
	}
}

func resolveProxmoxNodeFanRPM(ctx context.Context, db *database.DB, rule models.AlertRule) float64 {
	scope := proxmoxScopeFromRule(rule)
	if scope == nil || scope.ScopeMode == "" || scope.ScopeMode == "global" {
		return db.GetMaxProxmoxNodeFanRPM(ctx)
	}

	switch scope.ScopeMode {
	case "connection":
		if scope.ConnectionID == "" {
			return db.GetMaxProxmoxNodeFanRPM(ctx)
		}
		return db.GetMaxProxmoxNodeFanRPMByConnection(ctx, scope.ConnectionID)
	case "node":
		if scope.NodeID == "" {
			return db.GetMaxProxmoxNodeFanRPM(ctx)
		}
		return db.GetProxmoxNodeFanRPMByNode(ctx, scope.NodeID)
	default:
		return db.GetMaxProxmoxNodeFanRPM(ctx)
	}
}

func resolveProxmoxGuestCPUPercent(ctx context.Context, db *database.DB, rule models.AlertRule) float64 {
	scope := proxmoxScopeFromRule(rule)
	if scope == nil || scope.ScopeMode == "" || scope.ScopeMode == "global" {
		return db.GetMaxProxmoxGuestCPUUsagePercent(ctx)
	}

	switch scope.ScopeMode {
	case "connection":
		if scope.ConnectionID == "" {
			return db.GetMaxProxmoxGuestCPUUsagePercent(ctx)
		}
		return db.GetMaxProxmoxGuestCPUUsagePercentByConnection(ctx, scope.ConnectionID)
	case "node":
		if scope.NodeID == "" {
			return db.GetMaxProxmoxGuestCPUUsagePercent(ctx)
		}
		return db.GetMaxProxmoxGuestCPUUsagePercentByNode(ctx, scope.NodeID)
	case "guest":
		if scope.GuestID == "" {
			return db.GetMaxProxmoxGuestCPUUsagePercent(ctx)
		}
		cpu, _, _, err := db.GetLatestProxmoxGuestMetricPercent(ctx, scope.GuestID)
		if err != nil {
			return 0
		}
		return cpu
	default:
		return db.GetMaxProxmoxGuestCPUUsagePercent(ctx)
	}
}

func resolveProxmoxGuestMemoryPercent(ctx context.Context, db *database.DB, rule models.AlertRule) float64 {
	scope := proxmoxScopeFromRule(rule)
	if scope == nil || scope.ScopeMode == "" || scope.ScopeMode == "global" {
		return db.GetMaxProxmoxGuestMemoryUsagePercent(ctx)
	}

	switch scope.ScopeMode {
	case "connection":
		if scope.ConnectionID == "" {
			return db.GetMaxProxmoxGuestMemoryUsagePercent(ctx)
		}
		return db.GetMaxProxmoxGuestMemoryUsagePercentByConnection(ctx, scope.ConnectionID)
	case "node":
		if scope.NodeID == "" {
			return db.GetMaxProxmoxGuestMemoryUsagePercent(ctx)
		}
		return db.GetMaxProxmoxGuestMemoryUsagePercentByNode(ctx, scope.NodeID)
	case "guest":
		if scope.GuestID == "" {
			return db.GetMaxProxmoxGuestMemoryUsagePercent(ctx)
		}
		_, mem, _, err := db.GetLatestProxmoxGuestMetricPercent(ctx, scope.GuestID)
		if err != nil {
			return 0
		}
		return mem
	default:
		return db.GetMaxProxmoxGuestMemoryUsagePercent(ctx)
	}
}

func resolveProxmoxNodePendingUpdates(ctx context.Context, db *database.DB, rule models.AlertRule) float64 {
	scope := proxmoxScopeFromRule(rule)
	if scope == nil || scope.ScopeMode == "" || scope.ScopeMode == "global" {
		return float64(db.GetMaxProxmoxNodePendingUpdates(ctx))
	}

	switch scope.ScopeMode {
	case "connection":
		if scope.ConnectionID == "" {
			return float64(db.GetMaxProxmoxNodePendingUpdates(ctx))
		}
		return float64(db.GetMaxProxmoxNodePendingUpdatesByConnection(ctx, scope.ConnectionID))
	case "node":
		if scope.NodeID == "" {
			return float64(db.GetMaxProxmoxNodePendingUpdates(ctx))
		}
		return float64(db.GetMaxProxmoxNodePendingUpdatesByNode(ctx, scope.NodeID))
	default:
		return float64(db.GetMaxProxmoxNodePendingUpdates(ctx))
	}
}

func resolveProxmoxRecentFailedTasks24h(ctx context.Context, db *database.DB, rule models.AlertRule) float64 {
	since := time.Now().Add(-24 * time.Hour)
	scope := proxmoxScopeFromRule(rule)
	if scope == nil || scope.ScopeMode == "" || scope.ScopeMode == "global" {
		count, err := db.GetRecentFailedTaskCount(ctx, since)
		if err != nil {
			return 0
		}
		return float64(count)
	}

	switch scope.ScopeMode {
	case "connection":
		if scope.ConnectionID == "" {
			count, err := db.GetRecentFailedTaskCount(ctx, since)
			if err != nil {
				return 0
			}
			return float64(count)
		}
		count, err := db.GetRecentFailedTaskCountByConnection(ctx, scope.ConnectionID, since)
		if err != nil {
			return 0
		}
		return float64(count)
	case "node":
		if scope.NodeID == "" {
			count, err := db.GetRecentFailedTaskCount(ctx, since)
			if err != nil {
				return 0
			}
			return float64(count)
		}
		count, err := db.GetRecentFailedTaskCountByNodeID(ctx, scope.NodeID, since)
		if err != nil {
			return 0
		}
		return float64(count)
	default:
		count, err := db.GetRecentFailedTaskCount(ctx, since)
		if err != nil {
			return 0
		}
		return float64(count)
	}
}

func resolveProxmoxDiskFailedCount(ctx context.Context, db *database.DB, rule models.AlertRule) float64 {
	scope := proxmoxScopeFromRule(rule)
	if scope == nil || scope.ScopeMode == "" || scope.ScopeMode == "global" {
		return float64(db.GetProxmoxDiskFailedCount(ctx))
	}

	switch scope.ScopeMode {
	case "connection":
		if scope.ConnectionID == "" {
			return float64(db.GetProxmoxDiskFailedCount(ctx))
		}
		return float64(db.GetProxmoxDiskFailedCountByConnection(ctx, scope.ConnectionID))
	case "node":
		if scope.NodeID == "" {
			return float64(db.GetProxmoxDiskFailedCount(ctx))
		}
		return float64(db.GetProxmoxDiskFailedCountByNodeID(ctx, scope.NodeID))
	case "disk":
		if scope.DiskID == "" {
			return float64(db.GetProxmoxDiskFailedCount(ctx))
		}
		return float64(db.GetProxmoxDiskFailedCountByDiskID(ctx, scope.DiskID))
	default:
		return float64(db.GetProxmoxDiskFailedCount(ctx))
	}
}

func resolveProxmoxDiskMinWearoutPercent(ctx context.Context, db *database.DB, rule models.AlertRule) float64 {
	scope := proxmoxScopeFromRule(rule)
	if scope == nil || scope.ScopeMode == "" || scope.ScopeMode == "global" {
		return db.GetProxmoxDiskMinWearoutPercent(ctx)
	}

	switch scope.ScopeMode {
	case "connection":
		if scope.ConnectionID == "" {
			return db.GetProxmoxDiskMinWearoutPercent(ctx)
		}
		return db.GetProxmoxDiskMinWearoutPercentByConnection(ctx, scope.ConnectionID)
	case "node":
		if scope.NodeID == "" {
			return db.GetProxmoxDiskMinWearoutPercent(ctx)
		}
		return db.GetProxmoxDiskMinWearoutPercentByNodeID(ctx, scope.NodeID)
	case "disk":
		if scope.DiskID == "" {
			return db.GetProxmoxDiskMinWearoutPercent(ctx)
		}
		return db.GetProxmoxDiskWearoutPercentByDiskID(ctx, scope.DiskID)
	default:
		return db.GetProxmoxDiskMinWearoutPercent(ctx)
	}
}
