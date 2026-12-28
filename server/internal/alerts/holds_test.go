package alerts

import (
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/models"
)

func TestHoldTracker(t *testing.T) {
	start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	crit := 90.0
	rule := models.AlertRule{ID: 1, Metric: "cpu", Operator: ">", ThresholdCrit: &crit, DurationSeconds: 120}
	host := models.Host{ID: "h1"}
	// pass evaluates once, d after the start, with the condition true or not.
	pass := func(h *HoldTracker, r models.AlertRule, d time.Duration, breached bool) bool {
		h.startPass()
		return breached && h.held(r, host, start.Add(d))
	}

	t.Run("fires once the duration has elapsed", func(t *testing.T) {
		h := NewHoldTracker()
		if pass(h, rule, 0, true) || pass(h, rule, time.Minute, true) {
			t.Fatal("fired before the duration")
		}
		if !pass(h, rule, 2*time.Minute-20*time.Millisecond, true) {
			t.Fatal("ticker jitter must not cost an extra evaluation")
		}
	})

	t.Run("a recovery starts the count again", func(t *testing.T) {
		h := NewHoldTracker()
		pass(h, rule, 0, true)
		pass(h, rule, time.Minute, false)
		if pass(h, rule, 2*time.Minute, true) {
			t.Fatal("fired although the condition was interrupted")
		}
		pass(h, rule, 3*time.Minute, true)
		if !pass(h, rule, 4*time.Minute, true) {
			t.Fatal("did not fire after a new full duration")
		}
	})

	t.Run("new thresholds start the count again", func(t *testing.T) {
		h := NewHoldTracker()
		pass(h, rule, 0, true)
		edited, lower := rule, 50.0
		edited.ThresholdCrit = &lower
		if pass(h, edited, 2*time.Minute, true) {
			t.Fatal("inherited the time of the former threshold")
		}
	})

	t.Run("without a duration, fires at once", func(t *testing.T) {
		r := rule
		r.DurationSeconds = 0
		if !pass(NewHoldTracker(), r, 0, true) {
			t.Fatal("did not fire")
		}
	})

	t.Run("an outage is dated by the last contact", func(t *testing.T) {
		r := rule
		r.Metric = "status_offline"
		h := NewHoldTracker()
		h.startPass()
		if h.held(r, models.Host{ID: "h1", LastSeen: start.Add(-time.Minute)}, start) {
			t.Fatal("fired after one minute of outage")
		}
		if !h.held(r, models.Host{ID: "h1", LastSeen: start.Add(-3 * time.Minute)}, start) {
			t.Fatal("did not fire after three minutes of outage")
		}
	})

	t.Run("metrics that use the duration themselves are not delayed twice", func(t *testing.T) {
		for _, m := range []string{"proxmox_auth_failures_recent", models.MetricUPSOnBattery} {
			r := rule
			r.Metric = m
			if !pass(NewHoldTracker(), r, 0, true) {
				t.Errorf("%s delayed", m)
			}
		}
	})
}
