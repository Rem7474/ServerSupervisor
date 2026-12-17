package weblogs

import (
	"context"
	"sync"
	"time"
)

// summaryTTL bounds how stale a served summary can be. The Traffic and
// Threats modes, several browser tabs and the auto-refresh timers all ask for
// the same expensive aggregate over the same window; within this interval they
// share one computation instead of each scanning web_log_requests.
const summaryTTL = 15 * time.Second

// summaryCacheMax caps the number of distinct windows kept; an entry is only
// ever useful for summaryTTL, so the bound is about memory, not hit rate.
const summaryCacheMax = 64

type summaryKey struct {
	since, until   time.Time
	host, src, scp string
}

type summaryCall struct {
	done   chan struct{}
	result *SummaryResult
	err    error
	at     time.Time
}

// summaryCache is a TTL cache with in-flight de-duplication ("single flight"):
// concurrent requests for the same key wait for the one computation already
// running. Errors are shared with the waiters of that flight but never cached.
// The cached *SummaryResult is shared between callers and must be treated as
// read-only.
type summaryCache struct {
	mu    sync.Mutex
	calls map[summaryKey]*summaryCall
	now   func() time.Time
}

func newSummaryCache() *summaryCache {
	return &summaryCache{calls: map[summaryKey]*summaryCall{}, now: time.Now}
}

// quantize aligns a period-mode window start (derived from "now" on every
// request, so never equal twice) to the TTL granularity, so requests made in the
// same interval map to the same key. A zero time stays zero.
func quantize(t time.Time) time.Time {
	if t.IsZero() {
		return t
	}
	return t.Truncate(summaryTTL)
}

func (c *summaryCache) get(ctx context.Context, key summaryKey, compute func(context.Context) (*SummaryResult, error)) (*SummaryResult, error) {
	c.mu.Lock()
	if call, ok := c.calls[key]; ok {
		select {
		case <-call.done:
			if call.err == nil && c.now().Sub(call.at) < summaryTTL {
				c.mu.Unlock()
				return call.result, nil
			}
			delete(c.calls, key)
		default:
			c.mu.Unlock()
			return c.wait(ctx, call)
		}
	}
	c.evictLocked()
	call := &summaryCall{done: make(chan struct{})}
	c.calls[key] = call
	c.mu.Unlock()

	// The computation outlives the first caller: if that request is cancelled,
	// the callers waiting on the same flight must still get a result.
	go func() {
		defer close(call.done)
		call.result, call.err = compute(context.WithoutCancel(ctx))
		call.at = c.now()
		if call.err != nil {
			c.mu.Lock()
			if c.calls[key] == call {
				delete(c.calls, key)
			}
			c.mu.Unlock()
		}
	}()
	return c.wait(ctx, call)
}

func (c *summaryCache) wait(ctx context.Context, call *summaryCall) (*SummaryResult, error) {
	select {
	case <-call.done:
		return call.result, call.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// evictLocked drops finished, expired entries and, if the map is still full,
// the oldest finished one. In-flight entries are never evicted.
func (c *summaryCache) evictLocked() {
	if len(c.calls) < summaryCacheMax {
		return
	}
	var oldestKey summaryKey
	var oldest time.Time
	found := false
	for k, call := range c.calls {
		select {
		case <-call.done:
		default:
			continue
		}
		if c.now().Sub(call.at) >= summaryTTL {
			delete(c.calls, k)
			continue
		}
		if !found || call.at.Before(oldest) {
			oldestKey, oldest, found = k, call.at, true
		}
	}
	if len(c.calls) >= summaryCacheMax && found {
		delete(c.calls, oldestKey)
	}
}
