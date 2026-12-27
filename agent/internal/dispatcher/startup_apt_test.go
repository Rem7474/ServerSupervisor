package dispatcher

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/serversupervisor/agent/internal/collector"
	"github.com/serversupervisor/agent/internal/config"
	"github.com/serversupervisor/agent/internal/sender"
)

// journal records, in order, what the machine was asked and what was sent.
type journal struct {
	mu     sync.Mutex
	events []string
	bodies map[string]map[string]any
}

func (j *journal) add(event string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.events = append(j.events, event)
}

func (j *journal) list() []string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return slices.Clone(j.events)
}

func (j *journal) body(path string) map[string]any {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.bodies[path]
}

func (j *journal) server(t *testing.T) *sender.Sender {
	t.Helper()
	j.bodies = map[string]map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		j.mu.Lock()
		if body["status"] != "running" {
			j.events = append(j.events, "send "+r.URL.Path)
			j.bodies[r.URL.Path] = body
		}
		j.mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	return sender.New(&config.Config{ServerURL: srv.URL, APIKey: "k"})
}

func (j *journal) dispatcher(cfg *config.Config, output string, execErr, fastErr error) *Dispatcher {
	d := New(cfg, "", &config.TasksConfig{}, nil)
	d.startDelay = func() time.Duration { return 0 }
	d.apt = aptOps{
		available: func() bool { return true },
		execute: func(action string, _ func(string)) (string, error) {
			j.add("apt-get " + action)
			return output, execErr
		},
		update: func(_ func(string), _ ...string) (string, string, error) {
			j.add("apt-get update")
			return output, output, execErr
		},
		fast: func(context.Context) (*collector.AptStatus, error) {
			j.add("count")
			if fastErr != nil {
				return nil, fastErr
			}
			return &collector.AptStatus{PendingPackages: 7}, nil
		},
		full: func(context.Context) (*collector.AptStatus, error) {
			j.add("detail")
			return &collector.AptStatus{PendingPackages: 7, SecurityUpdates: 2}, nil
		},
	}
	return d
}

func wait(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("not done")
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for range 500 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("never happened")
}

func aptCfg() *config.Config { return &config.Config{CollectAPT: true} }

func TestStartRefreshAndCommandAreTheSameOperation(t *testing.T) {
	var atStart, command journal
	d := atStart.dispatcher(aptCfg(), "7 packages can be upgraded.\n", nil, nil)
	wait(t, d.StartAptRefresh(context.Background(), atStart.server(t)))

	s := command.server(t)
	d = command.dispatcher(aptCfg(), "7 packages can be upgraded.\n", nil, nil)
	d.Process(s, []sender.PendingCommand{{ID: "1", Module: "apt", Action: "update"}})
	waitFor(t, func() bool { return command.body("/api/agent/apt-status") != nil })

	want := []string{"apt-get update", "count", "send /api/agent/audit", "detail", "send /api/agent/apt-status"}
	if got := atStart.list(); !slices.Equal(got, want) {
		t.Errorf("at start: %q", got)
	}
	want[2] = "send /api/agent/command/result"
	if got := command.list(); !slices.Equal(got, want) {
		t.Errorf("command: %q", got)
	}
	audit := atStart.body("/api/agent/audit")
	if audit["module"] != "apt" || audit["action"] != "update" || audit["status"] != "completed" ||
		audit["details"] != command.body("/api/agent/command/result")["output"] {
		t.Errorf("audit: %v", audit)
	}
}

func TestStartRefreshReportsAFailureWithBoundedOutput(t *testing.T) {
	var j journal
	d := j.dispatcher(aptCfg(), "first line\n"+strings.Repeat("x", 1<<20)+"\nlast line\n", errors.New("exit status 100"), nil)
	wait(t, d.StartAptRefresh(context.Background(), j.server(t)))
	audit := j.body("/api/agent/audit")
	details, _ := audit["details"].(string)
	if audit["status"] != "failed" || !strings.Contains(details, "exit status 100") || !strings.Contains(details, "last line") {
		t.Errorf("status %v, details %.80q", audit["status"], details)
	}
	if len(details) > startAptOutput+100 {
		t.Errorf("details of %d bytes", len(details))
	}
}

func TestUnreadCountKeepsTheUpdateCompletedAndSendsNoCount(t *testing.T) {
	var j journal
	s := j.server(t)
	d := j.dispatcher(aptCfg(), "Reading package lists...\n", nil, errors.New("apt-get timed out"))
	d.Process(s, []sender.PendingCommand{{ID: "1", Module: "apt", Action: "update"}})
	result := j.body("/api/agent/command/result")
	out, _ := result["output"].(string)
	if result["status"] != "completed" || !strings.HasSuffix(strings.TrimSpace(out), "could not be read again: apt-get timed out") {
		t.Errorf("%v %q", result["status"], out)
	}
	if _, sent := result["apt_status"]; sent {
		t.Errorf("apt_status sent: %v", result["apt_status"])
	}
}

func TestStartRefreshNotRun(t *testing.T) {
	for name, c := range map[string]struct {
		cfg       *config.Config
		available bool
	}{
		"apt not collected": {&config.Config{}, true},
		"inventory only":    {&config.Config{CollectAPT: true, InventoryOnly: true}, true},
		"no apt-get":        {aptCfg(), false},
	} {
		var j journal
		d := j.dispatcher(c.cfg, "", nil, nil)
		d.apt.available = func() bool { return c.available }
		if d.StartAptRefresh(context.Background(), nil) != nil || len(j.list()) != 0 {
			t.Errorf("%s: it ran", name)
		}
	}
}

func TestStartRefreshStopsBeforeItsDelay(t *testing.T) {
	var j journal
	d := j.dispatcher(aptCfg(), "", nil, nil)
	d.startDelay = func() time.Duration { return time.Hour }
	ctx, cancel := context.WithCancel(context.Background())
	done := d.StartAptRefresh(ctx, nil)
	cancel()
	wait(t, done)
	if len(j.list()) != 0 {
		t.Errorf("%q", j.list())
	}
}

func TestStartRefreshAndCommandNeverOverlap(t *testing.T) {
	var j journal
	s := j.server(t)
	d := j.dispatcher(aptCfg(), "", nil, nil)
	started, release := make(chan struct{}, 2), make(chan struct{})
	d.apt.execute = func(action string, _ func(string)) (string, error) {
		j.add("begin " + action)
		started <- struct{}{}
		<-release
		j.add("end " + action)
		return "", nil
	}
	d.apt.update = func(stream func(string), _ ...string) (string, string, error) {
		out, err := d.apt.execute("update", stream)
		return out, out, err
	}
	done := d.StartAptRefresh(context.Background(), s)
	<-started
	processed := make(chan struct{})
	go func() {
		defer close(processed)
		d.Process(s, []sender.PendingCommand{{ID: "1", Module: "apt", Action: "upgrade"}})
	}()
	select {
	case <-started:
		t.Fatal("the command ran during the start refresh")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	wait(t, done)
	wait(t, processed)
	var order []string
	for _, e := range j.list() {
		if strings.HasPrefix(e, "begin") || strings.HasPrefix(e, "end") {
			order = append(order, e)
		}
	}
	if !slices.Equal(order, []string{"begin update", "end update", "begin upgrade", "end upgrade"}) {
		t.Errorf("%q", order)
	}
}
