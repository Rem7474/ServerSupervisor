// Package reporter builds and sends the periodic host report to the server.
package reporter

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/serversupervisor/agent/internal/aptrepo"
	"github.com/serversupervisor/agent/internal/collector"
	"github.com/serversupervisor/agent/internal/config"
	"github.com/serversupervisor/agent/internal/sender"
)

// collectionTimeout bounds the parallel metric-collection phase of Send as a
// last-resort safety net. Every individual collector already bounds its own
// external commands (see docker.go, crowdsec.go, disk.go), but this catches
// any collector — present or future — that doesn't: without it, one stuck
// goroutine leaves wg.Wait() blocked forever, and since Send runs
// synchronously in the agent's single main-loop goroutine with a ticker that
// drops (does not queue) ticks while busy, that one hang would silently and
// permanently stop all future reporting.
const collectionTimeout = 25 * time.Second

// fastAptTimeout keeps the package count inside collectionTimeout.
const fastAptTimeout = 20 * time.Second

// postUUAptRefreshTimeout bounds the detached full CollectAPT(true) call
// triggered after a new unattended-upgrades run — same rationale and value as
// the dispatcher's aptStatusRefreshTimeout for a live-dispatched apt command:
// on a fresh host with a large pending-package backlog, the per-package
// security/CVE lookups are sequential subprocess + network calls that could
// otherwise run for tens of minutes.
const postUUAptRefreshTimeout = 5 * time.Minute

// Reporter builds and sends periodic host reports.
type Reporter struct {
	cfg         *config.Config
	tasks       *config.TasksConfig
	skipMetrics *atomic.Bool
	version     string

	repos *aptrepo.Tracker // nil reports no apt repository

	// webLogsRunning guards against overlapping web-log collections. Unlike
	// every other collector here, CollectWebLogs does its own unbounded,
	// synchronous file I/O (see collectionTimeout's doc comment) — on a huge
	// or stuck log file, ctx cancellation only stops it between reads, not
	// mid-syscall. The report loop's ticker fires again regardless of
	// whether the previous Send finished (it drops, not queues, missed
	// ticks — see agent/CLAUDE.md), so without this guard a collector stuck
	// in a blocking read would get a brand new goroutine piled on top of it
	// every cycle: an unbounded goroutine/memory leak ending in an OOM kill,
	// not just one slow report.
	webLogsRunning atomic.Bool
}

// New returns a ready Reporter. skipMetrics is shared with the caller — the
// reporter updates it after each successful send based on the server directive.
func New(cfg *config.Config, tasks *config.TasksConfig, skipMetrics *atomic.Bool, version string) *Reporter {
	return &Reporter{
		cfg:         cfg,
		tasks:       tasks,
		skipMetrics: skipMetrics,
		version:     version,
	}
}

// SetAptRepositories gives the reporter the tracker it shares with the
// dispatcher. Call it before the first Send.
func (r *Reporter) SetAptRepositories(t *aptrepo.Tracker) { r.repos = t }

// aptRepositories is the tracker's last reading; it never waits for one.
func (r *Reporter) aptRepositories() *aptrepo.Report { return r.repos.Report() }

// Send collects host metrics, builds the report, sends it, then enqueues any
// commands returned by the server. If the command queue is full the commands
// are immediately reported as failed so the server does not wait out the
// stalled-command cleanup timeout.
func (r *Reporter) Send(ctx context.Context, s *sender.Sender, cmdQueue chan<- []sender.PendingCommand) {
	var (
		collectedMetrics *collector.SystemMetrics
		dockerData       *sender.DockerPayload
		dockerNetworks   []collector.DockerNetwork
		composeProjects  []collector.ComposeProject
		diskMetrics      []collector.DiskMetrics
		diskHealth       []collector.DiskHealth
		uuData           *collector.UnattendedUpgradesStatus
		aptStatus        *collector.AptStatus
		webLogs          *collector.WebLogReport
		resticStatus     *collector.ResticStatus
		resticProfiles   []string
		resticGroups     []string
		networkFlows     *collector.NetworkFlowsReport
		exposure         *collector.ExposureReport
	)

	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		if r.skipMetrics.Load() {
			slog.Debug("system metrics collection skipped (Proxmox is the designated metrics source)")
			m, err := collector.CollectMinimalMetrics()
			if err != nil {
				slog.Error("failed to collect minimal metrics", "err", err)
				return
			}
			collectedMetrics = m
		} else {
			m, err := collector.CollectSystem(r.cfg.CollectCPUTemperature)
			if err != nil {
				slog.Error("failed to collect system metrics", "err", err)
				return
			}
			collectedMetrics = m
		}
	}()

	if r.cfg.CollectDocker {
		wg.Add(1)
		go func() {
			defer wg.Done()
			containers, err := collector.CollectDocker()
			if err != nil {
				slog.Warn("docker collection skipped", "err", err)
				return
			}
			dockerData = &sender.DockerPayload{Containers: containers}

			if networks, err := collector.CollectDockerNetworks(); err == nil {
				dockerNetworks = networks
			}

			if projects, err := collector.CollectComposeProjects(); err == nil {
				composeProjects = projects
			} else {
				slog.Warn("compose projects collection skipped", "err", err)
			}
		}()
	} else {
		dockerData = &sender.DockerPayload{Containers: []collector.DockerContainer{}}
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		uuData = collector.CollectUnattendedUpgrades()
		// A UU run just installed packages autonomously — the pending/security
		// counts the UI shows (last refreshed by a live-dispatched apt
		// update/upgrade, if any, or never) are now stale. Mirrors
		// dispatcher/handler_apt.go's post-command refresh exactly: a fast,
		// CVE-free CollectAPTFast snapshot bundled into this same report so
		// the pending-package count updates the instant the report lands
		// (below), plus a detached full CollectAPT(true) pushed out-of-band
		// via SendAptStatus so security_updates/cve_list catch up too, same as
		// after a live-dispatched apt command.
		if r.cfg.CollectAPT && len(uuData.NewRuns) > 0 {
			go func() {
				collectCtx, cancel := context.WithTimeout(context.Background(), postUUAptRefreshTimeout)
				defer cancel()
				apt, err := collector.CollectAPT(collectCtx, true)
				if err != nil {
					slog.Warn("post-UU CVE-enriched apt status refresh failed", "err", err)
					return
				}
				sendCtx, sendCancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer sendCancel()
				if err := s.SendAptStatus(sendCtx, apt); err != nil {
					slog.Warn("post-UU apt status push failed", "err", err)
				}
			}()
			fastCtx, fastCancel := context.WithTimeout(ctx, fastAptTimeout)
			defer fastCancel()
			if status, err := collector.CollectAPTFast(fastCtx); err != nil {
				slog.Warn("post-UU fast apt status refresh failed", "err", err)
			} else {
				aptStatus = status
			}
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		var err error
		diskMetrics, err = collector.CollectDiskMetrics()
		if err != nil {
			slog.Error("failed to collect disk metrics", "err", err)
		}
	}()

	if r.cfg.CollectSMART {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var err error
			diskHealth, err = collector.CollectDiskHealth()
			if err != nil {
				slog.Warn("failed to collect disk health (smartctl may not be installed)", "err", err)
			}
		}()
	}

	if r.cfg.CollectWebLogs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if !r.webLogsRunning.CompareAndSwap(false, true) {
				slog.Warn("web logs collection skipped: previous run is still in progress")
				return
			}
			defer r.webLogsRunning.Store(false)

			// CollectWebLogs has no timeout of its own (unlike docker.go/
			// crowdsec.go/disk.go — see collectionTimeout's doc comment), so
			// it needs its own bounded context here: tied to the same
			// collectionTimeout the outer select already uses to stop
			// waiting, so this goroutine actually stops doing work around
			// the same time instead of continuing on discarded past that
			// point (see webLogsRunning's doc comment for why that matters).
			webLogsCtx, cancel := context.WithTimeout(context.Background(), collectionTimeout)
			defer cancel()

			globs := r.cfg.WebLogGlobs()
			slog.Debug("web logs scan starting", "globs", globs, "crowdsec", r.cfg.CollectCrowdSecCorrelation)
			report, err := collector.CollectWebLogs(
				webLogsCtx,
				globs,
				r.cfg.WebLogsTailLines,
				r.cfg.WebLogsTopN,
				r.cfg.WebLogsRequestsLimit,
				r.cfg.WebLogsCursorFile,
				r.cfg.CrowdSecConnectionString,
				r.cfg.CrowdSecAPIKey,
				r.cfg.CrowdSecAlertsMachineID,
				r.cfg.CrowdSecAlertsPassword,
				r.cfg.CollectCrowdSecCorrelation,
			)
			if err != nil {
				slog.Warn("web logs collection skipped", "err", err)
				return
			}
			slog.Debug("web logs scan complete",
				"source", report.Source, "files", len(report.LogFilesScanned),
				"requests", report.TotalRequests)
			webLogs = report
		}()
	}

	if r.cfg.CollectNetworkFlows {
		wg.Add(1)
		go func() {
			defer wg.Done()
			flows, err := collector.CollectNetworkFlows(ctx, r.cfg.NetworkFlowsTopN, r.cfg.NetworkFlowsL7Capture)
			if err != nil {
				slog.Warn("network flows collection skipped", "err", err)
				return
			}
			networkFlows = flows
		}()
	}

	if r.cfg.CollectExposure {
		wg.Add(1)
		go func() {
			defer wg.Done()
			exp, err := collector.CollectExposure(ctx)
			if err != nil {
				slog.Warn("exposure collection skipped", "err", err)
				return
			}
			exposure = exp
		}()
	}

	if r.cfg.CollectRestic {
		wg.Add(1)
		go func() {
			defer wg.Done()
			status, err := collector.CollectResticStatus(ctx, r.cfg)
			if err != nil {
				slog.Warn("restic status collection skipped", "err", err)
				return
			}
			resticStatus = status
			profiles, err := collector.ListResticProfiles(r.cfg.ResticProfileConfigPath)
			if err != nil {
				slog.Warn("restic profile list collection skipped", "err", err)
				return
			}
			resticProfiles = profiles
			groups, err := collector.ListResticGroups(r.cfg.ResticProfileConfigPath)
			if err != nil {
				slog.Warn("restic group list collection skipped", "err", err)
				return
			}
			resticGroups = groups
		}()
	}

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(collectionTimeout):
		slog.Warn("metric collection exceeded the safety timeout — sending a partial report; the still-running collector goroutine(s) will finish in the background and their results are discarded",
			"timeout", collectionTimeout)
	}

	if collectedMetrics == nil {
		return
	}

	var customTasksList []config.TaskSummary
	if r.tasks != nil && len(r.tasks.Tasks) > 0 {
		customTasksList = r.tasks.Summaries()
	}

	capabilities := &sender.Capabilities{
		Docker:       r.cfg.CollectDocker,
		APT:          r.cfg.CollectAPT,
		SMART:        r.cfg.CollectSMART,
		CPUTemp:      r.cfg.CollectCPUTemperature,
		WebLogs:      r.cfg.CollectWebLogs,
		Systemd:      true,
		Journal:      true,
		Restic:       r.cfg.CollectRestic,
		NetworkFlows: r.cfg.CollectNetworkFlows,
		Exposure:     r.cfg.CollectExposure,

		NetworkDiscovery: true,
		NetworkScan:      r.cfg.AllowNetworkScan,

		DockerLogs:         r.cfg.CollectDocker && r.cfg.CollectDockerLogs,
		CrowdSec:           r.cfg.CollectCrowdSecCorrelation,
		NetworkFlowsL7:     r.cfg.CollectNetworkFlows && r.cfg.NetworkFlowsL7Capture,
		CustomTasks:        len(customTasksList) > 0,
		InventoryAppProbes: r.cfg.CollectInventory && r.cfg.InventoryAppProbes,
	}

	diagnostics := collector.CheckConfig(r.cfg)

	report := &sender.Report{
		AgentVersion:       r.version,
		Capabilities:       capabilities,
		Diagnostics:        diagnostics,
		Metrics:            collectedMetrics,
		Docker:             dockerData,
		UnattendedUpgrades: uuData,
		AptStatus:          aptStatus,
		AptRepositories:    r.aptRepositories(),
		WebLogs:            webLogs,
		DockerNetworks:     dockerNetworks,
		ComposeProjects:    composeProjects,
		DiskMetrics:        diskMetrics,
		DiskHealth:         diskHealth,
		CustomTasks:        customTasksList,
		TasksConfigYAML:    config.LoadTasksConfigRaw(),
		Restic:             resticStatus,
		ResticProfiles:     resticProfiles,
		ResticGroups:       resticGroups,
		NetworkFlows:       networkFlows,
		Exposure:           exposure,
		Timestamp:          time.Now(),
	}
	trimWebLogsForReportSize(report, r.cfg.MaxReportBodyBytes)

	response, err := s.SendReportWithRetry(ctx, report)
	if err != nil {
		slog.Error("failed to send report", "err", err)
		return
	}

	if r.skipMetrics.Load() {
		slog.Info("report sent", "source", "proxmox", "uptime_s", collectedMetrics.Uptime)
	} else {
		slog.Info("report sent",
			"cpu_pct", collectedMetrics.CPUUsagePercent,
			"ram_pct", collectedMetrics.MemoryPercent,
			"disks", len(diskMetrics))
	}

	r.skipMetrics.Store(response.SkipMetrics)

	if len(response.Commands) == 0 {
		return
	}
	select {
	case cmdQueue <- response.Commands:
	default:
		slog.Warn("command queue full, reporting commands as failed",
			"pending_batches", len(cmdQueue), "dropped_commands", len(response.Commands))
		for _, cmd := range response.Commands {
			if err := s.ReportCommandResult(ctx, &sender.CommandResult{
				CommandID: cmd.ID,
				Status:    "failed",
				Output:    "command dropped: agent command queue was full — try again",
			}); err != nil {
				slog.Error("failed to report dropped command as failed", "command_id", cmd.ID, "err", err)
			}
		}
	}
}

// trimWebLogsForReportSize shrinks web.Requests until the marshaled report fits
// within maxBodyBytes. Uses a proportional estimate (2 marshals in the common
// case) instead of the previous O(log N) full-report marshal loop.
func trimWebLogsForReportSize(report *sender.Report, maxBodyBytes int) {
	if report == nil || maxBodyBytes <= 0 {
		return
	}
	web := report.WebLogs
	if web == nil || len(web.Requests) == 0 {
		return
	}

	fullEncoded, err := json.Marshal(report)
	if err != nil || len(fullEncoded) <= maxBodyBytes {
		return
	}

	original := len(web.Requests)

	// Measure just the requests slice to estimate the budget available for it.
	reqEncoded, err := json.Marshal(web.Requests)
	if err != nil {
		return
	}
	overhead := len(fullEncoded) - len(reqEncoded)
	budget := maxBodyBytes - overhead

	if budget <= 0 {
		web.Requests = nil
	} else {
		ratio := float64(budget) / float64(len(reqEncoded))
		target := int(float64(original) * ratio * 0.9) // 10 % safety margin
		if target < 0 {
			target = 0
		}
		web.Requests = web.Requests[:target]
	}

	// One verification pass — halve further if the proportional estimate was off.
	for len(web.Requests) > 0 {
		encoded, encErr := json.Marshal(report)
		if encErr != nil || len(encoded) <= maxBodyBytes {
			break
		}
		web.Requests = web.Requests[:len(web.Requests)/2]
	}

	slog.Debug("web logs payload trimmed to fit report size",
		"requests_from", original, "requests_to", len(web.Requests), "max_report_body_bytes", maxBodyBytes)
}
