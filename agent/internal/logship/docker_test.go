package logship

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeDocker struct {
	mu         sync.Mutex
	containers []ContainerInfo
	// per container name: lines to emit on the first Follow, then block.
	script map[string]func(since time.Time, stdout, stderr io.Writer)
	since  map[string][]time.Time
}

func (f *fakeDocker) Running(context.Context) ([]ContainerInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]ContainerInfo(nil), f.containers...), nil
}

func (f *fakeDocker) Follow(ctx context.Context, c ContainerInfo, since time.Time, stdout, stderr io.Writer) error {
	f.mu.Lock()
	f.since[c.Name] = append(f.since[c.Name], since)
	fn := f.script[c.Name]
	f.mu.Unlock()
	if fn != nil {
		fn(since, stdout, stderr)
	}
	<-ctx.Done()
	return ctx.Err()
}

func (f *fakeDocker) sinceFor(name string) []time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]time.Time(nil), f.since[name]...)
}

func collect(t *testing.T, ch <-chan Line, n int) []Line {
	t.Helper()
	var got []Line
	deadline := time.After(10 * time.Second)
	for len(got) < n {
		select {
		case l := <-ch:
			got = append(got, l)
		case <-deadline:
			t.Fatalf("timeout: got %d/%d lines", len(got), n)
		}
	}
	return got
}

func TestDockerShipsEligibleContainersOnly(t *testing.T) {
	agentStart := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	emit := func(prefix string) func(time.Time, io.Writer, io.Writer) {
		return func(_ time.Time, so, se io.Writer) {
			_, _ = so.Write([]byte("2026-12-14T10:05:00.000000001Z " + prefix + " out token=SECRET123\n"))
			_, _ = se.Write([]byte("2026-12-14T10:05:01.000000001Z " + prefix + " err\n"))
		}
	}
	f := &fakeDocker{
		containers: []ContainerInfo{
			{Name: "web", ID: "1", Image: "nginx:1", LogDriver: "json-file", StartedAt: agentStart.Add(time.Minute),
				Labels: map[string]string{"com.docker.compose.project": "shop", "com.docker.compose.service": "web"}},
			{Name: "jrnl", ID: "2", LogDriver: "journald", StartedAt: agentStart.Add(time.Minute)},
			{Name: "quiet", ID: "3", LogDriver: "none", StartedAt: agentStart.Add(time.Minute)},
			{Name: "skipme-1", ID: "4", LogDriver: "json-file", StartedAt: agentStart.Add(time.Minute)},
		},
		script: map[string]func(time.Time, io.Writer, io.Writer){"web": emit("web"), "jrnl": emit("jrnl"), "quiet": emit("quiet"), "skipme-1": emit("skip")},
		since:  map[string][]time.Time{},
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := make(chan Line, 16)
	d := NewDocker(f, DockerOptions{Exclude: []string{"skipme-*"}, PollInterval: 20 * time.Millisecond, Now: func() time.Time { return agentStart }})
	go d.Run(ctx, func(string) string { return "" }, out)

	got := collect(t, out, 2)
	time.Sleep(150 * time.Millisecond) // journald/none/excluded must stay silent
	if len(out) != 0 {
		t.Fatalf("lines from ineligible containers: %d", len(out))
	}
	var rec map[string]string
	streams := map[string]string{}
	for _, l := range got {
		_ = json.Unmarshal(l.JSON, &rec)
		streams[rec["stream"]] = rec["_msg"]
		if rec["unit"] != "web" || rec["image"] != "nginx:1" || rec["compose_project"] != "shop" || rec["compose_service"] != "web" || rec["source"] != "docker" {
			t.Fatalf("rec = %v", rec)
		}
		if l.Source != "docker:web" || l.Cursor == "" {
			t.Fatalf("source/cursor = %q %q", l.Source, l.Cursor)
		}
	}
	if streams["stdout"] != "web out token=***" || streams["stderr"] != "web err" {
		t.Fatalf("streams = %v (secret must be masked)", streams)
	}
	// Container started after the agent: ship from its start, not from now.
	if s := f.sinceFor("web"); len(s) == 0 || !s[0].Equal(agentStart.Add(time.Minute)) {
		t.Fatalf("since = %v", s)
	}
}

func TestDockerStartPointAndDedupOnReconnect(t *testing.T) {
	agentStart := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	d := NewDocker(nil, DockerOptions{Now: func() time.Time { return agentStart.Add(time.Hour) }})
	old := ContainerInfo{Name: "old", StartedAt: agentStart.Add(-24 * time.Hour)}
	if got := d.startPoint(old, agentStart, ""); !got.Equal(agentStart.Add(time.Hour)) {
		t.Fatalf("existing container without cursor must start at the end (now), got %v", got)
	}
	cur := "2026-12-14T09:00:00.5Z"
	if got := d.startPoint(old, agentStart, cur); got.Format(time.RFC3339Nano) != cur {
		t.Fatalf("cursor ignored: %v", got)
	}

	// A reconnect replays the same second: lines at or before the last shipped
	// timestamp must not be emitted twice.
	calls := 0
	f := &fakeDocker{
		containers: []ContainerInfo{{Name: "app", ID: "1", LogDriver: "json-file", StartedAt: agentStart.Add(time.Minute)}},
		script: map[string]func(time.Time, io.Writer, io.Writer){"app": func(_ time.Time, so, _ io.Writer) {
			calls++
			_, _ = so.Write([]byte("2026-12-14T10:05:00.000000001Z first\n"))
			if calls > 1 {
				_, _ = so.Write([]byte("2026-12-14T10:05:02.000000001Z second\n"))
			}
		}},
		since: map[string][]time.Time{},
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := make(chan Line, 16)
	// Follow returns on ctx only; emulate a dropped stream by cancelling the
	// per-tail context through a short-lived Follow.
	short := &droppingDocker{fakeDocker: f}
	go NewDocker(short, DockerOptions{PollInterval: time.Hour, Now: func() time.Time { return agentStart }}).Run(ctx, func(string) string { return "" }, out)
	got := collect(t, out, 2)
	var msgs []string
	for _, l := range got {
		var rec map[string]string
		_ = json.Unmarshal(l.JSON, &rec)
		msgs = append(msgs, rec["_msg"])
	}
	if strings.Join(msgs, ",") != "first,second" {
		t.Fatalf("messages = %v (reconnect duplicated or lost a line)", msgs)
	}
}

// droppingDocker ends the first Follow immediately (stream dropped) so the
// tailer reconnects after its backoff.
type droppingDocker struct{ *fakeDocker }

func (d *droppingDocker) Follow(ctx context.Context, c ContainerInfo, since time.Time, so, se io.Writer) error {
	d.mu.Lock()
	d.since[c.Name] = append(d.since[c.Name], since)
	n := len(d.since[c.Name])
	fn := d.script[c.Name]
	d.mu.Unlock()
	fn(since, so, se)
	if n == 1 {
		return io.ErrUnexpectedEOF
	}
	<-ctx.Done()
	return ctx.Err()
}

func TestLineWriterSplitsAndFlushesPartialLine(t *testing.T) {
	var got []string
	w := &lineWriter{fn: func(b []byte) { got = append(got, string(b)) }}
	_, _ = w.Write([]byte("a\nb"))
	_, _ = w.Write([]byte("c\nd"))
	w.flush()
	if strings.Join(got, "|") != "a|bc|d" {
		t.Fatalf("got %v", got)
	}
}

type failingDocker struct {
	fakeDocker
	mu2 sync.Mutex
	err error
}

func (f *failingDocker) Running(ctx context.Context) ([]ContainerInfo, error) {
	f.mu2.Lock()
	err := f.err
	f.mu2.Unlock()
	if err != nil {
		return nil, err
	}
	return f.fakeDocker.Running(ctx)
}

// DockerError feeds the CheckConfig diagnostic: it must expose a failing
// Docker API and clear itself once the daemon answers again.
func TestDockerErrorTracksTheDaemonAvailability(t *testing.T) {
	f := &failingDocker{fakeDocker: fakeDocker{script: nil, since: map[string][]time.Time{}}, err: io.ErrUnexpectedEOF}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go NewDocker(f, DockerOptions{PollInterval: 20 * time.Millisecond}).Run(ctx, func(string) string { return "" }, make(chan Line, 4))
	waitFor := func(want func(string) bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !want(DockerError()) {
			if time.Now().After(deadline) {
				t.Fatalf("DockerError never reached the expected state (now %q)", DockerError())
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	waitFor(func(s string) bool { return s != "" })
	f.mu2.Lock()
	f.err = nil
	f.mu2.Unlock()
	waitFor(func(s string) bool { return s == "" })
}
