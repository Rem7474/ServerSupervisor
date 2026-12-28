package inventory

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/serversupervisor/agent/internal/apt"
)

// schedule runs p until it has waited n times and returns those waits.
func schedule(t *testing.T, p *Pusher, n int) []time.Duration {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var waits []time.Duration
	p.after = func(d time.Duration) <-chan time.Time {
		waits = append(waits, d)
		if len(waits) == n {
			cancel()
			return nil
		}
		c := make(chan time.Time, 1)
		c <- time.Time{}
		return c
	}
	p.Run(ctx)
	return waits
}

func TestRun_ReadsAgainOnlyAfterATimeout(t *testing.T) {
	for name, c := range map[string]struct {
		err   error
		again bool
	}{
		"timeout":      {apt.TimeoutError("apt-get timed out"), true},
		"deadline":     {context.DeadlineExceeded, true},
		"other reason": {errors.New("no security repository is configured"), false},
		"read":         {nil, false},
	} {
		p, _ := pusher(t, newServer(t))
		p.collect = func(ctx context.Context) Report {
			return collect(ctx, "1", []section{{"security_updates", "s", func(context.Context) (reading, error) {
				return reading{}, c.err
			}}}, time.Now)
		}
		waits := schedule(t, p, 5)[1:]
		normal := func(d time.Duration) bool { return d >= interval-jitter/2 && d < interval+jitter/2 }
		if c.again {
			if !slices.Equal(waits[:2], []time.Duration{5 * time.Minute, 15 * time.Minute}) || !normal(waits[2]) || waits[3] != 5*time.Minute {
				t.Errorf("%s: %v", name, waits)
			}
		} else if slices.ContainsFunc(waits, func(d time.Duration) bool { return !normal(d) }) {
			t.Errorf("%s: %v", name, waits)
		}
	}
}

func TestRun_FirstPush(t *testing.T) {
	p, _ := pusher(t, newServer(t))
	if first := schedule(t, p, 1)[0]; first < 0 || first >= startDelay {
		t.Errorf("without a refresh: %v", first)
	}

	ready := make(chan struct{})
	close(ready)
	p, _ = pusher(t, newServer(t))
	p.WaitFor(ready)
	// The bound is armed, then the push follows the refresh at once.
	var waits []time.Duration
	ctx, cancel := context.WithCancel(context.Background())
	p.after = func(d time.Duration) <-chan time.Time {
		waits = append(waits, d)
		if len(waits) == 2 {
			cancel()
		}
		return nil
	}
	p.Run(ctx)
	if !slices.Equal(waits, []time.Duration{readyTimeout, 0}) {
		t.Errorf("after a refresh: %v", waits)
	}
}

// A refresh that never ends does not hold the inventory for good.
func TestRun_BoundsTheWaitForTheRefresh(t *testing.T) {
	f := newServer(t)
	p, _ := pusher(t, f)
	p.WaitFor(make(chan struct{}))
	if waits := schedule(t, p, 3); waits[0] != readyTimeout || waits[1] != 0 || f.stored != 1 {
		t.Errorf("%v, stored %d", waits, f.stored)
	}
}

func TestCollect_LogsWhatWasNotRead(t *testing.T) {
	var logs strings.Builder
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	fail := func(err error) func(context.Context) (reading, error) {
		return func(context.Context) (reading, error) { return reading{}, err }
	}
	collect(context.Background(), "v", []section{
		{"security_updates", "a", fail(apt.TimeoutError("apt-get timed out"))},
		{"docker", "b", fail(excluded("excluded by the configuration"))},
		{"reboot", "c", fail(notApplicable("not here"))},
	}, time.Now)

	out := logs.String()
	for _, want := range []string{
		`level=WARN msg="inventory section not read" section=security_updates reason="apt-get timed out"`,
		`level=DEBUG msg="inventory section not read" section=docker`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "section=reboot") {
		t.Errorf("a section that does not apply is not logged:\n%s", out)
	}
}
