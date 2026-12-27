// Package dispatcher runs agent commands with concurrency controls.
// APT commands are serialized via a mutex (dpkg cannot run concurrently).
// All other modules share a 4-slot semaphore, except network discovery,
// which runs on its own worker (one job at a time) so a long port scan never
// holds back the host's other commands.
//
// Each module ("docker", "apt", "journal"…) is implemented in its own
// handler_<module>.go file and registered in registry.go's moduleRegistry.
// The dispatcher itself only owns the concurrency control + ctx lifecycle.
package dispatcher

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/serversupervisor/agent/internal/aptrepo"
	"github.com/serversupervisor/agent/internal/config"
	"github.com/serversupervisor/agent/internal/sender"
)

// maxCmdDuration is an absolute guard timeout applied to every command execution.
// Prevents a permanently-stuck subprocess (e.g. blocked apt upgrade) from leaking
// the goroutine indefinitely.
const maxCmdDuration = 45 * time.Minute

// resticBackupMaxDuration is a last-resort safety ceiling for a restic
// run_backup command only. A large backup can legitimately run far longer
// than maxCmdDuration as long as it keeps progressing — the real cutoff for
// that case is the idle-timeout watchdog inside
// collector.RunResticBackupWithProgress (ResticBackupIdleTimeoutMinutes),
// which kills the subprocess on inactivity long before this ceiling is ever
// reached. Every other module keeps the maxCmdDuration behavior unchanged.
const resticBackupMaxDuration = 24 * time.Hour

// discoveryQueueSize is how many network discovery commands may wait behind
// the one running. The server already allows a single active job per agent;
// this bound only absorbs a re-delivery. Beyond it a command is failed.
const discoveryQueueSize = 2

type queuedCommand struct {
	s   *sender.Sender
	cmd sender.PendingCommand
}

// cmdTimeout returns the absolute ctx deadline for one command. Only
// module=restic action=run_backup gets an exception from maxCmdDuration.
func cmdTimeout(cmd sender.PendingCommand) time.Duration {
	if cmd.Module == "restic" && cmd.Action == "run_backup" {
		return resticBackupMaxDuration
	}
	return maxCmdDuration
}

// UpdaterFunc starts a detached self-update helper process. Injected from the
// main package so the dispatcher does not need the HTTP/binary-install logic.
type UpdaterFunc func(s *sender.Sender, cmd sender.PendingCommand, cfgPath string) error

// Dispatcher executes agent commands with concurrency controls.
type Dispatcher struct {
	aptMu     sync.Mutex // one apt operation at a time, commands and start refresh
	cmdSem    chan struct{}
	tasks     *config.TasksConfig
	cfg       *config.Config
	cfgPath   string
	updater   UpdaterFunc
	composeMu sync.Map // project name -> *sync.Mutex (serialize compose updates per project)

	apt        aptOps
	repos      repoTracker          // nil reads no repository
	startDelay func() time.Duration // before the refresh at the start of the service

	discoveryOnce sync.Once
	discoveryQ    chan queuedCommand
}

// SetAptRepositories gives the dispatcher the tracker it shares with the
// report loop. Call it before any command is processed.
func (d *Dispatcher) SetAptRepositories(t *aptrepo.Tracker) {
	if t != nil {
		d.repos = t
	}
}

// lockCompose serializes compose updates for a single project. Concurrent
// pull/up on the same project can corrupt container state, so each project gets
// its own mutex. Returns an unlock function for `defer`.
func (d *Dispatcher) lockCompose(project string) func() {
	muIface, _ := d.composeMu.LoadOrStore(project, &sync.Mutex{})
	mu := muIface.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// New returns a ready Dispatcher. updater is called for module=agent action=update.
func New(cfg *config.Config, cfgPath string, tasks *config.TasksConfig, updater UpdaterFunc) *Dispatcher {
	return &Dispatcher{
		cmdSem:     make(chan struct{}, 4),
		tasks:      tasks,
		cfg:        cfg,
		cfgPath:    cfgPath,
		updater:    updater,
		apt:        machineApt(),
		startDelay: func() time.Duration { return rand.N(startAptMaxDelay) },
	}
}

// Process runs each command in its own goroutine and waits for all to complete.
// APT commands serialise on aptMu (dpkg locks are exclusive); other modules
// share the 4-slot cmdSem.
func (d *Dispatcher) Process(s *sender.Sender, commands []sender.PendingCommand) {
	var wg sync.WaitGroup
	for _, cmd := range commands {
		if cmd.Module == "discovery" {
			d.enqueueDiscovery(s, cmd)
			continue
		}
		wg.Add(1)
		go func(c sender.PendingCommand) {
			defer wg.Done()
			if c.Module == "apt" {
				d.aptMu.Lock()
				defer d.aptMu.Unlock()
			} else {
				d.cmdSem <- struct{}{}
				defer func() { <-d.cmdSem }()
			}
			d.execute(s, c)
		}(cmd)
	}
	wg.Wait()
}

// execute is the per-command entry point: it builds a bounded ctx and hands
// the command off to the registered module handler.
func (d *Dispatcher) execute(s *sender.Sender, cmd sender.PendingCommand) {
	// Background parent so commands survive agent shutdown; cmdTimeout guards
	// against stuck subprocesses that would otherwise hold the goroutine forever.
	ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout(cmd))
	defer cancel()

	slog.Info("processing command", "command_id", cmd.ID, "module", cmd.Module, "action", cmd.Action, "target", cmd.Target)
	dispatch(ctx, d, s, cmd)
}

// enqueueDiscovery hands a network discovery command to the dedicated
// worker without waiting for it: Process (and so the agent's sequential
// command loop) returns while a scan runs. The worker runs one discovery
// job at a time; a command arriving while the queue is full is failed.
func (d *Dispatcher) enqueueDiscovery(s *sender.Sender, cmd sender.PendingCommand) {
	d.discoveryOnce.Do(func() {
		d.discoveryQ = make(chan queuedCommand, discoveryQueueSize)
		go d.discoveryWorker()
	})
	select {
	case d.discoveryQ <- queuedCommand{s: s, cmd: cmd}:
	default:
		slog.Warn("discovery queue full, command refused", "command_id", cmd.ID, "action", cmd.Action)
		reportTerminal(context.Background(), s, cmd, "failed", "ERROR: another network discovery is already running on this agent")
	}
}

func (d *Dispatcher) discoveryWorker() {
	for q := range d.discoveryQ {
		d.execute(q.s, q.cmd)
	}
}
