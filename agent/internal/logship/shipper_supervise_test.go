package logship

import (
	"context"
	"testing"
	"time"
)

func TestSuperviseStopsSourcesWhileLogsAreDisabled(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	type run struct {
		ctx   context.Context
		fresh bool
	}
	runs := make(chan run, 4)
	s := &Shipper{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.Supervise(ctx, time.Millisecond, func(c context.Context, fresh bool) { runs <- run{c, fresh} })
	}()
	next := func() run {
		t.Helper()
		select {
		case r := <-runs:
			return r
		case <-time.After(2 * time.Second):
			t.Fatal("sources not started")
			return run{}
		}
	}

	first := next()
	if first.fresh {
		t.Error("the first start resumes from the stored cursors")
	}

	s.disabledUntil.Store(time.Now().Add(100 * time.Millisecond).UnixNano())
	select {
	case <-first.ctx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("sources still running while logs are disabled")
	}

	second := next()
	if !second.fresh {
		t.Error("a restart after the pause must not replay the backlog")
	}
	if second.ctx.Err() != nil {
		t.Error("restarted sources must run")
	}

	stop()
	<-done
	if second.ctx.Err() == nil {
		t.Error("sources must stop with the parent context")
	}
}
