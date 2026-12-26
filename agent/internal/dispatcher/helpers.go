package dispatcher

import (
	"context"
	"fmt"
	"log/slog"
	"sync/atomic"

	"github.com/serversupervisor/agent/internal/sender"
)

// reportRunning emits the intermediate "running" status so the UI can show
// the live spinner while output streams in. Returns nothing — failures are
// non-fatal (logged only) since the agent has nothing useful to fall back to.
func reportRunning(ctx context.Context, s *sender.Sender, cmd sender.PendingCommand) {
	if err := s.ReportCommandResult(ctx, &sender.CommandResult{
		CommandID: cmd.ID,
		Status:    "running",
	}); err != nil {
		slog.Warn("failed to report running status", "command_id", cmd.ID, "err", err)
	}
}

// reportTerminal emits the final completed/failed status with output.
// Designed to be the last line of a handler; the caller may pre-decorate
// output with "ERROR: ..." prefixes.
func reportTerminal(ctx context.Context, s *sender.Sender, cmd sender.PendingCommand, status, output string) {
	if err := s.ReportCommandResult(ctx, &sender.CommandResult{
		CommandID: cmd.ID,
		Status:    status,
		Output:    output,
	}); err != nil {
		slog.Warn("failed to report terminal status", "command_id", cmd.ID, "err", err)
	}
}

// streamChunk forwards a chunk of subprocess output to the server-side
// WebSocket buffer. Errors are logged and dropped — the chunk is best-effort.
func streamChunk(ctx context.Context, s *sender.Sender, commandID, chunk string) {
	if err := s.StreamCommandChunk(ctx, commandID, chunk); err != nil {
		slog.Warn("failed to stream chunk", "command_id", commandID, "err", err)
	}
}

// maxStreamed bounds the live output sent for one command. The final result
// still carries the captured beginning and end.
const maxStreamed = 8 << 20

// boundedStream returns a chunk callback that forwards output live until
// maxStreamed bytes, then says so once and goes quiet.
func boundedStream(ctx context.Context, s *sender.Sender, commandID string) func(string) {
	var sent atomic.Int64
	return func(chunk string) {
		total := sent.Add(int64(len(chunk)))
		switch {
		case total <= maxStreamed:
			streamChunk(ctx, s, commandID, chunk)
		case total-int64(len(chunk)) <= maxStreamed:
			streamChunk(ctx, s, commandID, "\n[... live output stopped: too long ...]\n")
		}
	}
}

// decorateErrorOutput wraps any execution error into the conventional
// "ERROR: ..." prefix on top of whatever subprocess output was produced.
func decorateErrorOutput(err error, existingOutput string) string {
	if err == nil {
		return existingOutput
	}
	return fmt.Sprintf("ERROR: %v\n%s", err, existingOutput)
}

// logUnknownModule is kept separate so registry.go does not need a log import.
func logUnknownModule(cmd sender.PendingCommand, err error) {
	slog.Warn("failed to report 'unknown module' result", "command_id", cmd.ID, "module", cmd.Module, "err", err)
}
