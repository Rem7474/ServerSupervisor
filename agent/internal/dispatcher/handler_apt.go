package dispatcher

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os/exec"
	"time"

	"github.com/serversupervisor/agent/internal/collector"
	"github.com/serversupervisor/agent/internal/sender"
)

// aptStatusRefreshTimeout bounds the post-command CollectAPT(true) call below —
// on a fresh host with a large backlog, its per-package security/CVE lookups
// (agent/internal/collector/apt.go) are sequential subprocess + network calls
// that could otherwise run for tens of minutes.
const aptStatusRefreshTimeout = 5 * time.Minute

func handleApt(ctx context.Context, d *Dispatcher, s *sender.Sender, cmd sender.PendingCommand) {
	stream := boundedStream(ctx, s, cmd.ID)

	switch cmd.Action {
	case "repair_repository":
		d.repairRepository(ctx, s, cmd, stream)
		return

	case "install_uu":
		reportRunning(ctx, s, cmd)
		output, err := collector.InstallUnattendedUpgrades(stream)
		status, output := finaliseUUResult(err, output)
		reportUUTerminal(ctx, s, cmd, status, output)
		return

	case "toggle_uu":
		reportRunning(ctx, s, cmd)
		enable := cmd.Target == "enable"
		output, err := collector.ToggleUnattendedUpgrades(enable)
		status, output := finaliseUUResult(err, output)
		reportUUTerminal(ctx, s, cmd, status, output)
		return

	case "configure_uu":
		reportRunning(ctx, s, cmd)
		var cfg collector.UUConfig
		if jsonErr := json.Unmarshal([]byte(cmd.Payload), &cfg); jsonErr != nil {
			reportTerminal(ctx, s, cmd, "failed", fmt.Sprintf("invalid payload: %v", jsonErr))
			return
		}
		err := collector.ConfigureUnattendedUpgrades(cfg)
		status := "completed"
		output := "Configuration applied."
		if err != nil {
			status = "failed"
			output = fmt.Sprintf("ERROR: %v", err)
		}
		reportUUTerminal(ctx, s, cmd, status, output)
		return

	case "run_uu":
		reportRunning(ctx, s, cmd)
		output, err := collector.RunUnattendedUpgrades(stream)
		status, output := finaliseUUResult(err, output)
		reportRunUUTerminal(ctx, s, cmd, status, output)
		return
	}

	// Default: standard apt action (update/upgrade/full-upgrade/autoremove…)
	reportRunning(ctx, s, cmd)

	d.runApt(ctx, s, cmd.Action, stream, func(status, output string, fast *collector.AptStatus) {
		result := &sender.CommandResult{CommandID: cmd.ID, Status: status, Output: output}
		// The server applies AptStatus at once: the pending count the UI shows
		// follows the command without waiting for the CVE enrichment.
		if fast != nil {
			result.AptStatus = fast
		}
		if action := cmd.Action; action == "update" {
			result.AptRepositories = d.readRepositories(ctx)
		}
		if err := s.ReportCommandResult(ctx, result); err != nil {
			slog.Warn("failed to report apt command result", "err", err)
		}
	})
}

// aptOps is what an apt action does to the machine; replaced in tests.
type aptOps struct {
	available func() bool
	execute   func(action string, stream func(string)) (string, error)
	update    func(stream func(string), options ...string) (output, byStream string, err error)
	fast      func(context.Context) (*collector.AptStatus, error)
	full      func(context.Context) (*collector.AptStatus, error)
}

func machineApt() aptOps {
	return aptOps{
		available: func() bool {
			_, err := exec.LookPath("apt-get")
			return err == nil
		},
		execute: collector.ExecuteAptCommandWithStreaming,
		update:  collector.RunAptUpdate,
		fast:    collector.CollectAPTFast,
		full: func(ctx context.Context) (*collector.AptStatus, error) {
			return collector.CollectAPT(ctx, true)
		},
	}
}

// runApt is the one apt operation, behind a command from the server and behind
// the refresh at the start of the service: run the action, read the pending
// count, report, then push the security and CVE detail. The caller holds aptMu.
// The returned channel is closed once that detail has been pushed or given up.
func (d *Dispatcher) runApt(ctx context.Context, s *sender.Sender, action string, stream func(string),
	report func(status, output string, fast *collector.AptStatus)) <-chan struct{} {
	var output string
	var err error
	if action == "update" {
		var byStream string
		output, byStream, err = d.apt.update(stream)
		if d.repos != nil {
			d.repos.Observe(ctx, byStream)
		}
	} else {
		output, err = d.apt.execute(action, stream)
		if d.repos != nil {
			d.repos.Invalidate()
		}
	}
	status := "completed"
	if err != nil {
		status = "failed"
		output = decorateErrorOutput(err, output)
		slog.Error("apt command failed", "action", action, "err", err)
	} else {
		slog.Info("apt command completed", "action", action)
	}

	fast, fastErr := d.apt.fast(ctx)
	if fastErr != nil {
		slog.Warn("fast apt status collection failed", "action", action, "err", fastErr)
		output += unreadCount(fastErr)
		fast = nil
	}

	// Reported before the (slow, network-bound) CVE enrichment, so that the
	// command is never delayed by it, nor timed out because of it.
	report(status, output, fast)

	return d.pushAptStatus(s, action)
}

// pushAptStatus reads the security and CVE detail and sends it. It is read-only
// towards dpkg: it runs detached, outside aptMu, so that a following apt command
// does not wait for it. The command's context ends with it, hence its own.
func (d *Dispatcher) pushAptStatus(s *sender.Sender, action string) <-chan struct{} {
	enriched := make(chan struct{})
	go func() {
		defer close(enriched)
		collectCtx, cancel := context.WithTimeout(context.Background(), aptStatusRefreshTimeout)
		apt, aptErr := d.apt.full(collectCtx)
		cancel()
		if aptErr != nil {
			slog.Warn("failed to collect apt status", "action", action, "err", aptErr)
			return
		}
		slog.Debug("apt status collected", "packages", apt.PendingPackages, "security", apt.SecurityUpdates)
		sendCtx, sendCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer sendCancel()
		if err := s.SendAptStatus(sendCtx, apt); err != nil {
			slog.Warn("failed to push apt status", "action", action, "err", err)
		}
	}()
	return enriched
}

// unreadCount ends the output of a command whose pending count is unknown.
func unreadCount(err error) string {
	return fmt.Sprintf("\nWARNING: the number of pending packages could not be read again: %v\n", err)
}

func finaliseUUResult(err error, output string) (string, string) {
	if err == nil {
		return "completed", output
	}
	return "failed", decorateErrorOutput(err, output)
}

// reportUUTerminal reports a UU command's terminal status with a fresh
// CollectUnattendedUpgrades() snapshot bundled in — mirrors the default apt
// path's fast CollectAPTFast bundling (above) so the server (and the UI it
// drives) doesn't have to wait for the agent's next periodic report to see
// the install/enable/config/run-history change this command just made.
// CollectUnattendedUpgrades is cheap (dpkg -s + a few bounded file/systemctl
// reads, no per-package lookups), so this stays safe to run synchronously.
func reportUUTerminal(ctx context.Context, s *sender.Sender, cmd sender.PendingCommand, status, output string) {
	uuStatus := collector.CollectUnattendedUpgrades()
	if err := s.ReportCommandResult(ctx, &sender.CommandResult{
		CommandID:          cmd.ID,
		Status:             status,
		Output:             output,
		UnattendedUpgrades: uuStatus,
	}); err != nil {
		slog.Warn("failed to report uu command result", "err", err)
	}
}

// reportRunUUTerminal is run_uu's own variant of reportUUTerminal: unlike
// install/toggle/configure, a manual "Lancer maintenant" can itself install
// pending upgrades, so it also bundles a fast, CVE-free CollectAPTFast()
// package count — same synchronous treatment the default apt branch already
// gives update/upgrade/full-upgrade/autoremove. Without this, the
// pending-package KPI depended entirely on the agent's next periodic report
// to catch up; worse, that fallback never actually fired either, because
// CollectUnattendedUpgrades above reads from the same run-log cursor
// (readNewUURuns) the periodic report checks before deciding to refresh apt
// status — this command's own call already consumes the "new run" the
// periodic report was waiting to see. Deliberately doesn't also kick off a
// CVE-enriched detached resnapshot the way the default branch does: that
// refresh is a slower, best-effort improvement to the security_updates/
// cve_list detail already covered by the agent's regular periodic report,
// not something this specific staleness bug needed.
func reportRunUUTerminal(ctx context.Context, s *sender.Sender, cmd sender.PendingCommand, status, output string) {
	uuStatus := collector.CollectUnattendedUpgrades()
	result := &sender.CommandResult{CommandID: cmd.ID, Status: status, UnattendedUpgrades: uuStatus}
	if fastStatus, fastErr := collector.CollectAPTFast(ctx); fastErr != nil {
		slog.Warn("fast apt status collection failed", "action", cmd.Action, "err", fastErr)
		output += unreadCount(fastErr)
	} else {
		result.AptStatus = fastStatus
	}
	result.Output = output
	if err := s.ReportCommandResult(ctx, result); err != nil {
		slog.Warn("failed to report uu command result", "err", err)
	}
}
