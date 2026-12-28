package alerts

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
)

// startedAt is when this process started: what was stored before says nothing
// about the UPS now.
var startedAt = time.Now()

// readSinceStart tells whether a UPS was read, or found out of contact, by this
// process. Its own dates count too: they are stored before the connection's.
func readSinceStart(u *database.UPSRecord) bool {
	for _, at := range []*time.Time{u.LastOKAt, u.CommLostSince, u.ConnectionPolledAt} {
		if at != nil && !at.Before(startedAt) {
			return true
		}
	}
	return false
}

// UPSTargets returns one target per UPS a rule covers. A UPS whose connection
// is disabled is not watched. A scope naming a UPS that no longer exists covers
// nothing, never every UPS.
func UPSTargets(ctx context.Context, db *database.DB, rule models.AlertRule) ([]models.Host, error) {
	list, err := db.ListUPS(ctx)
	if err != nil {
		return nil, err
	}
	targets := make([]models.Host, 0, len(list))
	for _, u := range list {
		if !u.ConnectionEnabled || (rule.UPSScope != nil && rule.UPSScope.UPSID != u.ID) {
			continue
		}
		targets = append(targets, models.Host{ID: models.UPSTargetPrefix + u.ID, Name: u.Name, Status: "online", LastSeen: time.Now()})
	}
	return targets, nil
}

// upsMetricValue is 1 once the condition has lasted for the rule's duration,
// else 0. Out of contact, the state of the power is unknown: an open incident
// stays open and none is created, only ups_comm_lost still answers. The same
// holds for every condition until the first reading after a start: a power cut
// that ended while the server was down must not raise an alert.
func upsMetricValue(ctx context.Context, db *database.DB, targetID string, rule models.AlertRule, now time.Time) (float64, bool) {
	id, ok := strings.CutPrefix(targetID, models.UPSTargetPrefix)
	if !ok {
		return 0, false
	}
	u, err := db.GetUPS(ctx, id)
	if err != nil || u == nil || !u.ConnectionEnabled || u.CommState == "" || !readSinceStart(u) {
		return 0, false
	}
	var since *time.Time
	switch rule.Metric {
	case models.MetricUPSCommLost:
		since = u.CommLostSince
	case models.MetricUPSOnBattery:
		since = u.OnBatterySince
	case models.MetricUPSLowBattery:
		since = u.LowBatterySince
	case models.MetricUPSReplaceBattery:
		since = u.ReplaceBatterySince
	default:
		return 0, false
	}
	if rule.Metric != models.MetricUPSCommLost && u.CommState != models.UPSCommOK {
		return 0, false
	}
	if since == nil || now.Sub(*since) < time.Duration(rule.DurationSeconds)*time.Second {
		return 0, true
	}
	return 1, true
}

func upsConditionLabel(metric string) string {
	switch metric {
	case models.MetricUPSOnBattery:
		return "alimentation sur batterie"
	case models.MetricUPSLowBattery:
		return "batterie faible"
	case models.MetricUPSReplaceBattery:
		return "batterie à remplacer"
	default:
		return "communication perdue"
	}
}

func upsAlertMessage(metric, name string) string {
	return fmt.Sprintf("Onduleur %s : %s", name, upsConditionLabel(metric))
}
