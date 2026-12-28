package dispatcher

import (
	"context"
	"log/slog"
	"time"

	"github.com/serversupervisor/agent/internal/boundedbuf"
	"github.com/serversupervisor/agent/internal/collector"
	"github.com/serversupervisor/agent/internal/sender"
)

const (
	// The refresh starts after a random delay up to this, so that a fleet
	// restarting together does not load its disks and mirrors at once.
	startAptMaxDelay = 5 * time.Minute
	// startAptOutput is what the history keeps of the output: both ends of it.
	startAptOutput = 64 << 10
)

// StartAptRefresh runs "apt-get update" once, shortly after the start of the
// service, through the same operation as a command from the server, and reports
// it in the host's history. It returns a channel closed when it is over, or nil
// when this agent runs none: apt not collected, inventory only, or no apt-get.
// It does not block; ctx cancels what has not started yet.
func (d *Dispatcher) StartAptRefresh(ctx context.Context, s *sender.Sender) <-chan struct{} {
	if !d.cfg.CollectAPT || d.cfg.InventoryOnly || !d.apt.available() {
		return nil
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		select {
		case <-ctx.Done():
			return
		case <-time.After(d.startDelay()):
		}
		if enriched := d.startAptUpdate(ctx, s); enriched != nil {
			select {
			case <-ctx.Done():
			case <-enriched:
			}
		}
	}()
	return done
}

func (d *Dispatcher) startAptUpdate(ctx context.Context, s *sender.Sender) <-chan struct{} {
	d.aptMu.Lock()
	defer d.aptMu.Unlock()
	if ctx.Err() != nil {
		return nil
	}
	// Like a command, the update is not cut short by a shutdown.
	cmdCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), maxCmdDuration)
	defer cancel()
	return d.runApt(cmdCtx, s, "update", nil, func(status, output string, _ *collector.AptStatus) {
		kept := boundedbuf.New(startAptOutput)
		_, _ = kept.WriteString(output)
		if err := s.SendAuditLog(cmdCtx, "apt", "update", status, kept.String()); err != nil {
			slog.Warn("failed to report the apt update run at start", "err", err)
		}
	})
}
