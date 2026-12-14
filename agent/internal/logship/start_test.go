package logship

import (
	"context"
	"errors"
	"time"

	docker "github.com/fsouza/go-dockerclient"
	"os"
	"path/filepath"
	"testing"

	"github.com/serversupervisor/agent/internal/config"
)

type noPoster struct{}

func (noPoster) PostLogs(context.Context, []byte) (PostResult, error) {
	return PostResult{Status: 204}, nil
}

func TestStartIsInertWhenNoSourceIsEnabled(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "spool")
	Start(context.Background(), &config.Config{LogsSpoolDir: dir}, noPoster{}, nil)
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("disabled shipping must not touch the disk (stat err = %v)", err)
	}
}

func TestStartCreatesTheSpoolWhenJournaldIsEnabled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dir := filepath.Join(t.TempDir(), "spool")
	Start(ctx, &config.Config{CollectJournalStream: true, JournalMinPriority: 6, JournalBufferMaxMB: 1, LogsSpoolDir: dir}, noPoster{}, nil)
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("spool directory not created: %v", err)
	}
}

func TestStartSurvivesAnUnusableSpoolDirectory(t *testing.T) {
	file := filepath.Join(t.TempDir(), "afile")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// A path under a regular file cannot be created: shipping is skipped, not fatal.
	Start(context.Background(), &config.Config{CollectJournalStream: true, LogsSpoolDir: filepath.Join(file, "sub")}, noPoster{}, nil)
}

func TestStartWiresTheDockerSourceThroughTheInjectedClient(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	called := make(chan struct{}, 1)
	client := func() (*docker.Client, error) {
		select {
		case called <- struct{}{}:
		default:
		}
		return nil, errors.New("no docker here")
	}
	Start(ctx, &config.Config{CollectDockerLogs: true, JournalBufferMaxMB: 1, LogsSpoolDir: filepath.Join(t.TempDir(), "spool")}, noPoster{}, client)
	select {
	case <-called:
	case <-time.After(5 * time.Second):
		t.Fatal("the docker log source never asked for a client")
	}
}

func TestStartIgnoresDockerLogsWithoutAClient(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "spool")
	Start(context.Background(), &config.Config{CollectDockerLogs: true, JournalBufferMaxMB: 1, LogsSpoolDir: dir}, noPoster{}, nil)
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("spool still expected: %v", err)
	}
}
