package dispatcher

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/serversupervisor/agent/internal/collector"
	"github.com/serversupervisor/agent/internal/sender"
)

func handleDocker(ctx context.Context, _ *Dispatcher, s *sender.Sender, cmd sender.PendingCommand) {
	// Same allow-list for containers and compose projects: the name ends up in a
	// Docker API path or on a command line.
	if !validComposeName.MatchString(cmd.Target) {
		reportTerminal(ctx, s, cmd, "failed", fmt.Sprintf("invalid container or project name: %q", cmd.Target))
		return
	}

	reportRunning(ctx, s, cmd)

	isCompose := strings.HasPrefix(cmd.Action, "compose_")
	var output string
	var execErr error
	stream := boundedStream(ctx, s, cmd.ID)
	if isCompose {
		output, execErr = collector.ExecuteComposeCommand(cmd.Action, cmd.Target, stream)
	} else {
		output, execErr = collector.ExecuteDockerCommand(cmd.Action, cmd.Target, stream)
	}

	status := "completed"
	if execErr != nil {
		status = "failed"
		output = decorateErrorOutput(execErr, output)
		slog.Error("docker command failed", "action", cmd.Action, "target", cmd.Target, "err", execErr)
	} else {
		slog.Info("docker command completed", "action", cmd.Action, "target", cmd.Target)
	}
	reportTerminal(ctx, s, cmd, status, output)
}
