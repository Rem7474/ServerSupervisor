package logship

import (
	"context"
	docker "github.com/fsouza/go-dockerclient"
	"log/slog"
	"runtime/debug"
	"sync/atomic"
	"time"

	"github.com/serversupervisor/agent/internal/config"
)

// DockerClient builds the shared Docker client; injected so logship does not
// own client construction (the collector package already does).
type DockerClient func() (*docker.Client, error)

// Start launches the enabled log sources plus the batching and upload loops.
// It returns immediately; everything stops with ctx. A failure to set up the
// spool disables log shipping and is logged — it never affects metrics.
func Start(ctx context.Context, cfg *config.Config, poster Poster, dockerClient DockerClient) {
	// Container logs are read through the Docker API: collect_docker: false
	// (Docker supervision opted out) turns the Docker source off with it.
	dockerLogs := cfg.CollectDockerLogs && cfg.CollectDocker && dockerClient != nil
	if !cfg.CollectJournalStream && !dockerLogs {
		return
	}
	spool, err := OpenSpool(cfg.LogsSpoolDir, int64(max(cfg.JournalBufferMaxMB, 1))<<20)
	if err != nil {
		slog.Warn("log shipping disabled: cannot open spool", "dir", cfg.LogsSpoolDir, "err", err)
		return
	}
	in := make(chan Line, 1024)
	sh := &Shipper{Spool: spool, Poster: poster}
	spawn("log-batch", func() { sh.Batch(ctx, in) })
	spawn("log-upload", func() { sh.Upload(ctx) })
	if cfg.CollectJournalStream {
		slog.Info("journald log shipping enabled", "min_priority", cfg.JournalMinPriority)
	}
	if dockerLogs {
		slog.Info("docker log shipping enabled")
	}
	spawn("log-sources", func() {
		sh.Supervise(ctx, time.Second, func(srcCtx context.Context, fresh bool) {
			// After a "logs disabled" pause the stored cursors are stale: resuming
			// from them would replay everything written in the meantime.
			resume := spool.ResumeCursor
			if fresh {
				resume = func(string) string { return "" }
			}
			if cfg.CollectJournalStream {
				j := NewJournald(JournalOptions{MinPriority: cfg.JournalMinPriority, ExcludeUnits: cfg.JournalUnitsExclude})
				cursor := resume(SourceJournald)
				spawn("log-journald", func() { j.Run(srcCtx, cursor, in) })
			}
			if dockerLogs {
				src := NewDocker(NewDockerAPI(dockerClient), DockerOptions{Exclude: cfg.DockerLogsExclude})
				spawn("log-docker", func() { src.Run(srcCtx, resume, in) })
			}
		})
	})
}

var dockerErr atomic.Value // string: last failure of the Docker source, "" when healthy

func setDockerError(msg string) { dockerErr.Store(msg) }

// DockerError returns the last error of the Docker log source (listing
// containers through the Docker API), or "" when it works or has not run yet.
func DockerError() string {
	s, _ := dockerErr.Load().(string)
	return s
}

// spawn runs fn in a goroutine that survives a panic in a log source: a
// logging bug must never take the agent (and its metrics) down.
func spawn(name string, fn func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("log shipping goroutine panicked", "name", name, "panic", r, "stack", string(debug.Stack()))
			}
		}()
		fn()
	}()
}
