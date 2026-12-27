package alerts

import (
	"fmt"
	"time"

	"github.com/serversupervisor/server/internal/models"
)

// holdTolerance absorbs the jitter of the evaluation ticker: without it, a
// 60 s duration checked 59.99 s after the first breach would wait a full extra
// tick.
const holdTolerance = 5 * time.Second

// HoldTracker remembers since when each rule/target condition has been true,
// so a rule only fires once its duration has elapsed. It lives in memory, like
// the event bus and the WebSocket hubs: a restart starts the count again, while
// incidents already open are not affected. It is not safe for concurrent use:
// the evaluation job owns it.
type HoldTracker struct {
	previous map[string]time.Time
	current  map[string]time.Time
}

func NewHoldTracker() *HoldTracker {
	return &HoldTracker{previous: map[string]time.Time{}, current: map[string]time.Time{}}
}

// startPass begins an evaluation. A condition that was not seen true during the
// previous pass (recovered, unknown, in maintenance, rule disabled) is
// forgotten: its count starts again from zero.
func (h *HoldTracker) startPass() {
	h.previous, h.current = h.current, map[string]time.Time{}
}

// held records that the rule's condition is true for this target and reports
// whether it has been for the rule's duration.
func (h *HoldTracker) held(rule models.AlertRule, host models.Host, now time.Time) bool {
	if rule.DurationSeconds <= 0 || durationIsPartOfMetric(rule.Metric) {
		return true
	}
	key := holdKey(rule, host.ID)
	since, ok := h.previous[key]
	if !ok {
		since = now
	}
	if rule.Metric == "status_offline" {
		// The last contact dates the outage exactly, restarts included.
		since = host.LastSeen
	}
	h.current[key] = since
	return now.Sub(since)+holdTolerance >= time.Duration(rule.DurationSeconds)*time.Second
}

// durationIsPartOfMetric reports whether the metric already applies the rule's
// duration itself: a counting window for the authentication failures, the date
// of the condition for a UPS.
func durationIsPartOfMetric(metric string) bool {
	return metric == "proxmox_auth_failures_recent" || models.IsUPSMetric(metric)
}

// holdKey includes the condition, so that editing a rule's thresholds does not
// inherit the time spent above the former ones.
func holdKey(rule models.AlertRule, targetID string) string {
	threshold := func(v *float64) string {
		if v == nil {
			return "-"
		}
		return fmt.Sprint(*v)
	}
	return fmt.Sprintf("%d|%s|%s|%s|%s|%s", rule.ID, rule.Metric, rule.Operator,
		threshold(rule.ThresholdWarn), threshold(rule.ThresholdCrit), targetID)
}
