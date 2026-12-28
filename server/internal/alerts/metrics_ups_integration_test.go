package alerts_test

import (
	"context"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/alerts"
	"github.com/serversupervisor/server/internal/config"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/dispatch"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/testutil"
)

type upsAlertFixture struct {
	t    *testing.T
	db   *database.DB
	conn string
}

func newUPSAlertFixture(t *testing.T) *upsAlertFixture {
	t.Helper()
	db := testutil.NewPostgresDB(t)
	conn, err := db.CreateUPSConnection(context.Background(), models.UPSConnectionRequest{Name: "salle", Host: "192.0.2.1", Port: 3493, Enabled: true, PollIntervalSec: 10})
	if err != nil {
		t.Fatal(err)
	}
	return &upsAlertFixture{t: t, db: db, conn: conn}
}

func (f *upsAlertFixture) ups(name string) database.UPSRecord {
	f.t.Helper()
	id, err := f.db.CreateUPS(context.Background(), f.conn, name, "")
	if err != nil {
		f.t.Fatal(err)
	}
	now := time.Now()
	u := database.UPSRecord{ID: id, Name: name, CommState: models.UPSCommOK, Status: "OL", Variables: map[string]string{}, LastOKAt: &now}
	f.save(u)
	return u
}

func (f *upsAlertFixture) save(u database.UPSRecord) {
	f.t.Helper()
	if err := f.db.SaveUPS(context.Background(), u, nil, nil); err != nil {
		f.t.Fatal(err)
	}
}

// rule creates an enabled rule that fires as critical.
func (f *upsAlertFixture) rule(metric, upsID string, duration int) *models.AlertRule {
	f.t.Helper()
	one := 1.0
	r := &models.AlertRule{
		SourceType: models.AlertSourceUPS, Metric: metric, Operator: ">=", ThresholdWarn: &one, ThresholdCrit: &one,
		DurationSeconds: duration, Enabled: true, Actions: models.AlertActions{Channels: []string{"browser"}},
	}
	if upsID != "" {
		r.UPSScope = &models.UPSMetricScope{UPSID: upsID}
	}
	if err := r.Validate(); err != nil {
		f.t.Fatal(err)
	}
	if err := f.db.CreateAlertRule(context.Background(), r); err != nil {
		f.t.Fatal(err)
	}
	return r
}

func (f *upsAlertFixture) evaluate() {
	alerts.EvaluateAlerts(context.Background(), f.db, &config.Config{}, dispatch.New(f.db), &stubPusher{}, nil, alerts.NewHoldTracker())
}

func (f *upsAlertFixture) expect(what string, r *models.AlertRule, upsID string, open bool) {
	f.t.Helper()
	inc, err := f.db.GetOpenAlertIncident(context.Background(), r.ID, models.UPSTargetPrefix+upsID)
	if (err == nil && inc != nil) != open {
		f.t.Errorf("%s: open incident = %t, want %t", what, !open, open)
	}
}

// Each condition opens an incident on the UPS concerned, and only on it.
func TestUPSAlerts_EachCondition(t *testing.T) {
	f := newUPSAlertFixture(t)
	calm, hit := f.ups("calm"), f.ups("hit")
	rules := map[string]*models.AlertRule{}
	for _, m := range []string{models.MetricUPSOnBattery, models.MetricUPSLowBattery, models.MetricUPSReplaceBattery, models.MetricUPSCommLost} {
		rules[m] = f.rule(m, "", 0)
	}
	f.evaluate()
	since := time.Now().Add(-time.Minute)
	for m, r := range rules {
		f.expect(m+" at rest", r, hit.ID, false)
		u := hit
		switch m {
		case models.MetricUPSOnBattery:
			u.OnBatterySince = &since
		case models.MetricUPSLowBattery:
			u.LowBatterySince = &since
		case models.MetricUPSReplaceBattery:
			u.ReplaceBatterySince = &since
		case models.MetricUPSCommLost:
			u.CommLostSince, u.CommState = &since, models.UPSCommStale
		}
		f.save(u)
		f.evaluate()
		for other, or := range rules {
			f.expect(m+" -> "+other, or, hit.ID, other == m)
			f.expect(m+" -> "+other+" on the calm UPS", or, calm.ID, false)
		}
		f.save(hit)
		f.evaluate()
		f.expect(m+" over", r, hit.ID, false)
	}
}

// Losing contact during a power cut must not close its incident: nothing says
// that the power came back.
func TestUPSAlerts_LostContactKeepsThePowerIncident(t *testing.T) {
	f := newUPSAlertFixture(t)
	u := f.ups("rack")
	power, comm := f.rule(models.MetricUPSOnBattery, u.ID, 0), f.rule(models.MetricUPSCommLost, u.ID, 0)
	since := time.Now().Add(-time.Minute)
	u.OnBatterySince = &since
	f.save(u)
	f.evaluate()
	f.expect("on battery", power, u.ID, true)

	u.CommState, u.CommLostSince = models.UPSCommUnreachable, &since
	f.save(u)
	f.evaluate()
	f.expect("contact lost, power", power, u.ID, true)
	f.expect("contact lost, comm", comm, u.ID, true)

	u.CommState, u.CommLostSince, u.OnBatterySince = models.UPSCommOK, nil, nil
	f.save(u)
	f.evaluate()
	f.expect("back, power", power, u.ID, false)
	f.expect("back, comm", comm, u.ID, false)
}

func TestUPSAlerts_Duration(t *testing.T) {
	f := newUPSAlertFixture(t)
	u := f.ups("rack")
	r := f.rule(models.MetricUPSOnBattery, u.ID, 120)
	short, long := time.Now().Add(-30*time.Second), time.Now().Add(-3*time.Minute)
	u.OnBatterySince = &short
	f.save(u)
	f.evaluate()
	f.expect("30 s of 120", r, u.ID, false)
	u.OnBatterySince = &long
	f.save(u)
	f.evaluate()
	f.expect("180 s of 120", r, u.ID, true)
}

// A rule whose UPS was deleted watches nothing: it never widens to every UPS.
func TestUPSAlerts_Scope(t *testing.T) {
	f := newUPSAlertFixture(t)
	ctx := context.Background()
	gone, other := f.ups("gone"), f.ups("other")
	since := time.Now().Add(-time.Minute)
	gone.OnBatterySince, other.OnBatterySince = &since, &since
	f.save(gone)
	f.save(other)
	r := f.rule(models.MetricUPSOnBattery, gone.ID, 0)
	f.evaluate()
	f.expect("named", r, gone.ID, true)
	f.expect("not named", r, other.ID, false)

	stored, err := f.db.GetAlertRuleByID(ctx, r.ID)
	if err != nil || stored.UPSScope == nil || stored.UPSScope.UPSID != gone.ID {
		t.Fatalf("scope read back = %+v, %v", stored, err)
	}
	if err := f.db.DeleteUPS(ctx, gone.ID); err != nil {
		t.Fatal(err)
	}
	f.evaluate()
	f.expect("deleted", r, gone.ID, false)
	f.expect("still not named", r, other.ID, false)

	all := f.rule(models.MetricUPSOnBattery, "", 0)
	f.evaluate()
	f.expect("every UPS", all, other.ID, true)
	items, err := f.db.GetRecentNotifications(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for _, it := range items {
		if it.SourceType != "ups" {
			t.Errorf("source type = %q", it.SourceType)
		}
		names[it.HostID] = it.HostName
	}
	if names["ups:"+other.ID] != "other" || names["ups:"+gone.ID] != "Onduleur supprimé" {
		t.Errorf("names = %v", names)
	}

	// Disabling the connection stops the watch, and its incidents with it.
	if err := f.db.UpdateUPSConnection(ctx, f.conn, models.UPSConnectionRequest{Name: "salle", Host: "192.0.2.1", Port: 3493, PollIntervalSec: 10}); err != nil {
		t.Fatal(err)
	}
	f.evaluate()
	f.expect("connection disabled", all, other.ID, false)
}

// What was stored before the server started is not news: a power cut that ended
// while it was down raises nothing, and an open incident waits for a reading.
func TestUPSAlerts_WaitForAReadingAfterAStart(t *testing.T) {
	f := newUPSAlertFixture(t)
	ctx := context.Background()
	u := f.ups("rack")
	cut := time.Now().Add(-time.Hour)
	seen := cut.Add(2 * time.Minute)
	u.Status, u.OnBatterySince, u.LastOKAt = "OB", &cut, &seen
	f.save(u)
	r := f.rule(models.MetricUPSOnBattery, "", 300)
	f.evaluate()
	f.expect("not read since the start", r, u.ID, false)

	now := time.Now()
	u.LastOKAt = &now
	f.save(u)
	f.evaluate()
	f.expect("read, still on battery", r, u.ID, true)

	u.Status, u.OnBatterySince, u.LastOKAt = "OL", nil, &seen
	f.save(u)
	f.evaluate()
	f.expect("open incident, not read", r, u.ID, true)

	// Out of contact since before the start: only the connection says it was tried.
	u.CommState, u.CommLostSince = models.UPSCommUnreachable, &cut
	f.save(u)
	lost := f.rule(models.MetricUPSCommLost, "", 0)
	f.evaluate()
	f.expect("contact not tried yet", lost, u.ID, false)
	if err := f.db.SetUPSConnectionResult(ctx, f.conn, "timeout", "timeout", time.Now()); err != nil {
		t.Fatal(err)
	}
	f.evaluate()
	f.expect("contact tried, still lost", lost, u.ID, true)
}
