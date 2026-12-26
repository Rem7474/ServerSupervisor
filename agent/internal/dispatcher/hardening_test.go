package dispatcher

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/serversupervisor/agent/internal/boundedbuf"
	"github.com/serversupervisor/agent/internal/config"
	"github.com/serversupervisor/agent/internal/sender"
)

func TestExecuteTaskRefusesInterpreterVariables(t *testing.T) {
	dir := t.TempDir()
	proof := filepath.Join(dir, "proof")
	script := filepath.Join(dir, "task.sh")
	if err := os.WriteFile(script, []byte("#!/bin/bash\necho repo=$SS_REPO_NAME\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	task := &config.CustomTask{ID: "t", Command: []string{script}, Timeout: 10}

	if _, err := executeTask(context.Background(), task, map[string]string{"BASH_ENV": "$(touch " + proof + ")"}, nil); err == nil {
		t.Error("BASH_ENV must be refused")
	}
	if _, err := os.Stat(proof); err == nil {
		t.Error("BASH_ENV was evaluated by the task's shell")
	}

	out, err := executeTask(context.Background(), task, map[string]string{"SS_REPO_NAME": "demo"}, nil)
	if err != nil || strings.TrimSpace(out) != "repo=demo" {
		t.Errorf("SS_ variables must reach the task: out=%q err=%v", out, err)
	}
}

func TestExecuteTaskOutputIsBounded(t *testing.T) {
	task := &config.CustomTask{ID: "t", Timeout: 1, Command: []string{"yes"}}
	out, err := executeTask(context.Background(), task, nil, nil)
	if err == nil {
		t.Error("an endless task must end on its timeout")
	}
	if len(out) > boundedbuf.MaxCaptured+100 || !strings.Contains(out, "bytes omitted") {
		t.Errorf("captured %d bytes, want a truncated output under %d", len(out), boundedbuf.MaxCaptured)
	}
}

// commandServer records what the agent sends for one command.
type commandServer struct {
	mu       sync.Mutex
	streamed int
	last     sender.CommandResult
}

func (c *commandServer) start(t *testing.T) *sender.Sender {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		defer c.mu.Unlock()
		if strings.HasSuffix(r.URL.Path, "/stream") {
			var b struct{ Chunk string }
			_ = json.NewDecoder(r.Body).Decode(&b)
			c.streamed += len(b.Chunk)
		} else {
			_ = json.NewDecoder(r.Body).Decode(&c.last)
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	return sender.New(&config.Config{ServerURL: srv.URL, APIKey: "k"})
}

func TestBoundedStreamStops(t *testing.T) {
	srv := &commandServer{}
	send := boundedStream(context.Background(), srv.start(t), "id")
	chunk := strings.Repeat("x", 1<<20)
	for range 20 {
		send(chunk)
	}
	if srv.streamed < maxStreamed || srv.streamed > maxStreamed+100 {
		t.Errorf("streamed %d bytes, want about %d", srv.streamed, maxStreamed)
	}
}

func TestHandleDockerRefusesUnsafeNames(t *testing.T) {
	for _, target := range []string{"", "../../images/x", "a/b", "--help", "a b"} {
		srv := &commandServer{}
		handleDocker(context.Background(), nil, srv.start(t), sender.PendingCommand{ID: "1", Module: "docker", Action: "restart", Target: target})
		if srv.last.Status != "failed" || !strings.Contains(srv.last.Output, "invalid container") {
			t.Errorf("target %q: got %+v", target, srv.last)
		}
	}
}
