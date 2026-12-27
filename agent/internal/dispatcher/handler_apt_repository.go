package dispatcher

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"

	"github.com/serversupervisor/agent/internal/aptrepo"
	"github.com/serversupervisor/agent/internal/boundedbuf"
	"github.com/serversupervisor/agent/internal/sender"
)

// repairRequest is all a correction takes from the server: which problem and
// which correction, both checked against what this agent detects itself.
type repairRequest struct {
	ProblemID string `json:"problem_id"`
	Fix       string `json:"fix"`
}

var problemID = regexp.MustCompile(`^[0-9a-f]{16}$`)

func parseRepair(payload string) (repairRequest, error) {
	var req repairRequest
	dec := json.NewDecoder(strings.NewReader(payload))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.More() {
		return req, errors.New("invalid repository correction request")
	}
	if !problemID.MatchString(req.ProblemID) ||
		!slices.Contains([]string{aptrepo.FixReplaceSuite, aptrepo.FixDisable, aptrepo.FixAcceptReleaseInfo}, req.Fix) {
		return req, errors.New("invalid repository correction request")
	}
	return req, nil
}

// repoTracker is what the dispatcher asks of the apt repositories; replaced in
// tests.
type repoTracker interface {
	Observe(ctx context.Context, byStream string)
	Invalidate()
	Refresh(ctx context.Context) (*aptrepo.Report, error)
	Fix(ctx context.Context, id, fix string, env aptrepo.Env) error
}

// repairRepository corrects one apt repository. The caller holds aptMu.
func (d *Dispatcher) repairRepository(ctx context.Context, s *sender.Sender, cmd sender.PendingCommand, stream func(string)) {
	reportRunning(ctx, s, cmd)
	req, err := parseRepair(cmd.Payload)
	if err == nil && (d.repos == nil || !d.cfg.CollectAPT || !d.apt.available()) {
		err = errors.New("apt repositories are not managed by this agent")
	}
	if err != nil {
		reportTerminal(ctx, s, cmd, "failed", "ERROR: "+err.Error())
		return
	}

	shown := boundedbuf.New(1 << 20)
	log := func(line string) {
		_, _ = shown.WriteString(line + "\n")
		stream(line + "\n")
	}
	err = d.repos.Fix(ctx, req.ProblemID, req.Fix, aptrepo.Env{
		Update: func(options ...string) string {
			output, byStream, err := d.apt.update(stream, options...)
			_, _ = shown.WriteString(output)
			if err != nil {
				slog.Debug("apt-get update reported errors", "err", err)
			}
			return byStream
		},
		Log: log,
	})
	status := "completed"
	if err != nil {
		status = "failed"
		log(fmt.Sprintf("ERROR: %v", err))
		slog.Error("apt repository correction failed", "err", err)
	}

	result := &sender.CommandResult{CommandID: cmd.ID, Status: status, AptRepositories: d.readRepositories(ctx)}
	if fast, fastErr := d.apt.fast(ctx); fastErr != nil {
		log(strings.TrimSpace(unreadCount(fastErr)))
	} else {
		result.AptStatus = fast
	}
	result.Output = shown.String()
	if err := s.ReportCommandResult(ctx, result); err != nil {
		slog.Warn("failed to report apt command result", "err", err)
	}
	d.pushAptStatus(s, cmd.Action)
}

// readRepositories is the fresh reading sent with a command result; nil when
// it cannot be read, and then the server keeps the last one.
func (d *Dispatcher) readRepositories(ctx context.Context) *aptrepo.Report {
	if d.repos == nil {
		return nil
	}
	report, err := d.repos.Refresh(ctx)
	if err != nil {
		slog.Warn("failed to read the apt repositories", "err", err)
		return nil
	}
	return report
}
