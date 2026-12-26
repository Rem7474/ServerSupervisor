package logship

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"
)

// PostResult is what the server answered to one upload.
type PostResult struct {
	Status     int
	RetryAfter time.Duration
	// LogsDisabled is true when the server explicitly said centralized logs
	// are turned off (404 + X-Logs-Disabled). A bare 404 (reverse proxy,
	// server without the route) does not set it.
	LogsDisabled bool
}

// Poster uploads one gzip NDJSON batch. A non-nil error means no HTTP answer.
type Poster interface {
	PostLogs(ctx context.Context, gz []byte) (PostResult, error)
}

// Shipper batches lines into the spool and uploads spooled segments in order.
type Shipper struct {
	Spool      *Spool
	Poster     Poster
	FlushEvery time.Duration // default 5 s
	FlushBytes int           // default 1 MiB
	// DisabledPause is how long to stay quiet after a 404 (logs disabled on the
	// server). Default 10 min.
	DisabledPause time.Duration

	// disabledUntil (unix nanoseconds) is set after a 404: until then Batch
	// drops lines instead of spooling them, so a server with logs disabled
	// costs no disk writes. The first batch after the pause probes the server.
	disabledUntil atomic.Int64
}

func (s *Shipper) disabled() bool { return time.Now().UnixNano() < s.disabledUntil.Load() }

// Supervise runs the log sources while the server accepts logs: their context
// is cancelled when an upload learns that logs are disabled, and they are
// started again once the pause is over, so nothing is read from the journal or
// Docker in between. fresh is true on those later starts: the sources must
// begin at the present instead of replaying what was not wanted.
func (s *Shipper) Supervise(ctx context.Context, checkEvery time.Duration, start func(ctx context.Context, fresh bool)) {
	var running, fresh bool
	// Each run of the sources gets its own stop channel: closing it (or ctx
	// ending) cancels their context.
	var stop chan struct{}
	t := time.NewTicker(checkEvery)
	defer t.Stop()
	for {
		switch off := s.disabled(); {
		case off && running:
			close(stop)
			running, fresh = false, true
		case !off && !running:
			stop = make(chan struct{})
			start(stoppable(ctx, stop), fresh)
			running = true
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// stoppable derives a context that ends with ctx or when stop is closed.
func stoppable(ctx context.Context, stop <-chan struct{}) context.Context {
	child, cancel := context.WithCancel(ctx)
	go func() {
		defer cancel()
		select {
		case <-stop:
		case <-child.Done():
		}
	}()
	return child
}

// Batch consumes lines until ctx ends, writing a segment every FlushEvery or
// FlushBytes, and flushes what is pending on shutdown.
func (s *Shipper) Batch(ctx context.Context, in <-chan Line) {
	every, maxBytes := s.FlushEvery, s.FlushBytes
	if every <= 0 {
		every = 5 * time.Second
	}
	if maxBytes <= 0 {
		maxBytes = 1 << 20
	}
	var (
		lines   [][]byte
		size    int
		cursors = map[string]string{}
	)
	flush := func() {
		if len(lines) == 0 {
			return
		}
		if s.disabled() {
			lines, size, cursors = nil, 0, map[string]string{}
			return
		}
		if _, err := s.Spool.Append(lines, cursors); err != nil {
			slog.Warn("log spool write failed", "err", err)
		}
		lines, size, cursors = nil, 0, map[string]string{}
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case l, ok := <-in:
			if !ok {
				flush()
				return
			}
			lines = append(lines, l.JSON)
			size += len(l.JSON)
			if l.Cursor != "" {
				cursors[l.Source] = l.Cursor
			}
			if size >= maxBytes {
				flush()
			}
		case <-t.C:
			flush()
		case <-ctx.Done():
			flush()
			return
		}
	}
}

// Upload sends spooled segments oldest-first. Only a 204 acknowledges a segment
// (and moves its cursors); anything else leaves it for the next attempt.
func (s *Shipper) Upload(ctx context.Context) {
	pause := s.DisabledPause
	if pause <= 0 {
		pause = 10 * time.Minute
	}
	backoff := time.Second
	wait := func(d time.Duration) bool {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(d):
			return true
		}
	}
	for ctx.Err() == nil {
		seg, err := s.Spool.Oldest()
		if err != nil {
			slog.Warn("log spool read failed", "err", err)
		}
		if seg == nil {
			if !wait(time.Second) {
				return
			}
			continue
		}
		res, err := s.Poster.PostLogs(ctx, seg.Data)
		switch {
		case err != nil:
			slog.Warn("log upload failed", "err", err)
		case res.Status == 204:
			if err := s.Spool.Ack(seg); err != nil {
				slog.Warn("log spool ack failed", "err", err)
			}
			backoff = time.Second
			continue
		case res.Status == 413 || res.Status == 400:
			// Never going to be accepted as is: drop it so the pipe moves on.
			slog.Warn("server rejected a log batch, dropping it", "status", res.Status)
			_ = s.Spool.Discard(seg)
			continue
		case res.Status == 404 && !res.LogsDisabled:
			// Not an explicit "logs disabled": a proxy or an older server.
			// Keep the spool (bounded by its size cap) and retry later.
			slog.Warn("log endpoint not found on the server, keeping the spool and pausing uploads", "pause", pause)
			if !wait(pause) {
				return
			}
			continue
		case res.Status == 404:
			slog.Warn("centralized logs are not enabled on the server, pausing collection", "pause", pause)
			// Nothing is kept for a server that does not want logs: the
			// spool is emptied and Batch drops new lines until the probe.
			s.disabledUntil.Store(time.Now().Add(pause).UnixNano())
			_ = s.Spool.Discard(seg)
			for {
				next, _ := s.Spool.Oldest()
				if next == nil {
					break
				}
				_ = s.Spool.Discard(next)
			}
			if !wait(pause) {
				return
			}
			continue
		default:
			slog.Warn("log upload deferred", "status", res.Status)
			if res.RetryAfter > 0 {
				if !wait(res.RetryAfter) {
					return
				}
				continue
			}
		}
		if !wait(backoff) {
			return
		}
		if backoff < time.Minute {
			backoff *= 2
		}
	}
}
