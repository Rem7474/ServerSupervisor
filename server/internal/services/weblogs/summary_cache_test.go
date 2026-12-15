package weblogs

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func key(since time.Time) summaryKey { return summaryKey{since: since, host: "h"} }

func TestSummaryCacheSharesOneComputationBetweenConcurrentCallers(t *testing.T) {
	c := newSummaryCache()
	var calls atomic.Int32
	release := make(chan struct{})
	compute := func(context.Context) (*SummaryResult, error) {
		calls.Add(1)
		<-release
		return &SummaryResult{}, nil
	}

	const callers = 5
	results := make([]*SummaryResult, callers)
	var wg sync.WaitGroup
	for i := range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := c.get(context.Background(), key(time.Unix(0, 0)), compute)
			if err != nil {
				t.Errorf("get: %v", err)
			}
			results[i] = r
		}()
	}
	// Let every caller reach the shared flight before it completes.
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()

	if got := calls.Load(); got != 1 {
		t.Fatalf("compute ran %d times, want 1", got)
	}
	for i := 1; i < callers; i++ {
		if results[i] != results[0] {
			t.Fatalf("caller %d got a different result", i)
		}
	}
}

func TestSummaryCacheServesFreshEntriesAndRecomputesExpiredOnes(t *testing.T) {
	c := newSummaryCache()
	now := time.Unix(1000, 0)
	c.now = func() time.Time { return now }
	var calls int
	compute := func(context.Context) (*SummaryResult, error) { calls++; return &SummaryResult{}, nil }

	a, _ := c.get(context.Background(), key(now), compute)
	b, _ := c.get(context.Background(), key(now), compute)
	if calls != 1 || a != b {
		t.Fatalf("fresh entry not reused: calls=%d", calls)
	}
	now = now.Add(summaryTTL + time.Second)
	if _, _ = c.get(context.Background(), key(now), compute); calls != 2 {
		t.Fatalf("expired entry not recomputed: calls=%d", calls)
	}
	if _, _ = c.get(context.Background(), summaryKey{since: now, host: "other"}, compute); calls != 3 {
		t.Fatalf("a different window must not share the entry: calls=%d", calls)
	}
}

func TestSummaryCacheDoesNotCacheErrors(t *testing.T) {
	c := newSummaryCache()
	boom := errors.New("boom")
	var calls int
	compute := func(context.Context) (*SummaryResult, error) {
		calls++
		if calls == 1 {
			return nil, boom
		}
		return &SummaryResult{}, nil
	}
	if _, err := c.get(context.Background(), key(time.Unix(0, 0)), compute); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	// The failed flight removes itself asynchronously; wait for it.
	deadline := time.Now().Add(time.Second)
	for {
		c.mu.Lock()
		n := len(c.calls)
		c.mu.Unlock()
		if n == 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if _, err := c.get(context.Background(), key(time.Unix(0, 0)), compute); err != nil {
		t.Fatalf("second call should recompute and succeed, got %v", err)
	}
}

func TestSummaryCacheCancelledCallerLeavesTheFlightToOthers(t *testing.T) {
	c := newSummaryCache()
	release := make(chan struct{})
	compute := func(context.Context) (*SummaryResult, error) { <-release; return &SummaryResult{}, nil }

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.get(ctx, key(time.Unix(0, 0)), compute); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled caller err = %v, want context.Canceled", err)
	}
	other := make(chan error, 1)
	go func() {
		_, err := c.get(context.Background(), key(time.Unix(0, 0)), compute)
		other <- err
	}()
	time.Sleep(20 * time.Millisecond)
	close(release)
	if err := <-other; err != nil {
		t.Fatalf("waiter on the same flight failed: %v", err)
	}
}

func TestSummaryCacheStaysBounded(t *testing.T) {
	c := newSummaryCache()
	compute := func(context.Context) (*SummaryResult, error) { return &SummaryResult{}, nil }
	for i := range summaryCacheMax * 2 {
		if _, err := c.get(context.Background(), key(time.Unix(int64(i), 0)), compute); err != nil {
			t.Fatal(err)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.calls) > summaryCacheMax {
		t.Fatalf("cache holds %d entries, cap is %d", len(c.calls), summaryCacheMax)
	}
}

func TestQuantizeGroupsRequestsOfTheSameInterval(t *testing.T) {
	a := time.Date(2026, 1, 1, 10, 0, 1, 0, time.UTC)
	b := a.Add(10 * time.Second)
	if !quantize(a).Equal(quantize(b)) {
		t.Fatal("requests within one interval must share a key")
	}
	if !quantize(time.Time{}).IsZero() {
		t.Fatal("zero time must stay zero")
	}
}
