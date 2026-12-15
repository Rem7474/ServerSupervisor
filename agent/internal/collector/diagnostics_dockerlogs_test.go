package collector

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/serversupervisor/agent/internal/config"
	"github.com/serversupervisor/agent/internal/logship"
)

type deadDocker struct{}

func (deadDocker) Running(context.Context) ([]logship.ContainerInfo, error) {
	return nil, errors.New("permission denied")
}
func (deadDocker) Follow(context.Context, logship.ContainerInfo, time.Time, io.Writer, io.Writer) error {
	return nil
}

// A daemon that is configured but refuses the log source must be flagged; a
// host without any Docker endpoint (covered by the collect_docker check) and
// an explicit collect_docker_logs opt-out must not add a docker_logs issue.
func TestCheckConfig_DockerLogs(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go logship.NewDocker(deadDocker{}, logship.DockerOptions{PollInterval: time.Hour}).Run(ctx, func(string) string { return "" }, make(chan logship.Line, 1))
	deadline := time.Now().Add(5 * time.Second)
	for logship.DockerError() == "" {
		if time.Now().After(deadline) {
			t.Fatal("source never recorded its error")
		}
		time.Sleep(10 * time.Millisecond)
	}

	t.Setenv("DOCKER_HOST", "tcp://127.0.0.1:1")
	if !hasIssue(CheckConfig(&config.Config{CollectDocker: true, CollectDockerLogs: true}), "docker_logs") {
		t.Error("failing Docker log source with a configured endpoint must be flagged")
	}
	if hasIssue(CheckConfig(&config.Config{CollectDocker: true, CollectDockerLogs: false}), "docker_logs") {
		t.Error("collect_docker_logs: false is a legitimate opt-out")
	}
	if hasIssue(CheckConfig(&config.Config{CollectDocker: false, CollectDockerLogs: true}), "docker_logs") {
		t.Error("collect_docker: false turns the source off, nothing to flag")
	}
}
