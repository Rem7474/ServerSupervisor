package ups

import (
	"slices"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/hostscope"
	"github.com/serversupervisor/server/internal/models"
)

var t0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func at(minutes int) time.Time { return t0.Add(time.Duration(minutes) * time.Minute) }

func status(s string) map[string]string { return map[string]string{"ups.status": s} }

func kinds(events []models.UPSEvent) []string {
	out := []string{}
	for _, e := range events {
		out = append(out, e.Type)
	}
	return out
}

func TestState(t *testing.T) {
	for _, c := range []struct{ comm, status, want string }{
		{"ok", "OL", "online"},
		{"ok", "OL CHRG LB", "online"}, // the battery is low but the mains are back
		{"ok", "OB DISCHRG", "on_battery"},
		{"ok", "ob lb", "low_battery"},
		{"ok", "OB OFF", "on_battery"},
		{"ok", "OL OFF", "off"},
		{"ok", "OL BYPASS", "bypass"},
		{"ok", "", "unknown"},
		{"ok", "WAIT", "unknown"},
		{"ok", "VENDOR-WORD", "unknown"},
		{"stale", "OL", "unreachable"},
		{"missing", "OB LB", "unreachable"},
		{"", "", "unknown"},
	} {
		u := database.UPSRecord{ConnectionEnabled: true, CommState: c.comm, Status: c.status}
		if got := state(u); got != c.want {
			t.Errorf("%s %q = %s, want %s", c.comm, c.status, got, c.want)
		}
		u.ConnectionEnabled = false
		if got := state(u); got != models.UPSStatePaused {
			t.Errorf("disabled connection: %s", got)
		}
	}
}

func TestFirstReadingIsNotNews(t *testing.T) {
	u := database.UPSRecord{}
	if ev := read(&u, status("OB LB RB"), at(0)); len(ev) != 0 {
		t.Errorf("events: %v", kinds(ev))
	}
	if u.OnBatterySince == nil || u.LowBatterySince == nil || u.ReplaceBatterySince == nil {
		t.Errorf("the conditions in progress are not dated: %+v", u)
	}
}

func TestPowerCut(t *testing.T) {
	u := database.UPSRecord{}
	read(&u, status("OL"), at(0))
	if ev := read(&u, status("OB DISCHRG"), at(1)); !slices.Equal(kinds(ev), []string{"power_lost"}) {
		t.Fatalf("cut: %v", kinds(ev))
	}
	if ev := read(&u, status("OB DISCHRG"), at(2)); len(ev) != 0 || !u.OnBatterySince.Equal(at(1)) {
		t.Fatalf("still on battery: %v since %v", kinds(ev), u.OnBatterySince)
	}
	if ev := read(&u, status("OB DISCHRG LB"), at(3)); !slices.Equal(kinds(ev), []string{"low_battery"}) {
		t.Fatalf("low: %v", kinds(ev))
	}
	ev := read(&u, status("OL CHRG"), at(11))
	if !slices.Equal(kinds(ev), []string{"power_restored", "low_battery_cleared"}) || *ev[0].DurationSec != 600 || *ev[1].DurationSec != 480 {
		t.Fatalf("back: %+v", ev)
	}
	if u.OnBatterySince != nil || u.LowBatterySince != nil {
		t.Errorf("conditions not closed: %+v", u)
	}
}

// The network usually falls with the power: silence must not end the cut.
func TestLosingContactKeepsThePowerCut(t *testing.T) {
	u := database.UPSRecord{}
	read(&u, status("OL"), at(0))
	read(&u, status("OB"), at(1))
	if ev := lose(&u, models.UPSCommUnreachable, at(2)); !slices.Equal(kinds(ev), []string{"comm_lost"}) {
		t.Fatalf("lost: %v", kinds(ev))
	}
	if ev := lose(&u, models.UPSCommStale, at(3)); len(ev) != 0 || !u.CommLostSince.Equal(at(2)) {
		t.Fatalf("still lost: %v since %v", kinds(ev), u.CommLostSince)
	}
	if u.OnBatterySince == nil || u.Status != "OB" {
		t.Fatalf("the power cut was forgotten: %+v", u)
	}
	if ev := read(&u, status("OL"), at(5)); !slices.Equal(kinds(ev), []string{"comm_restored", "power_restored"}) {
		t.Fatalf("back: %v", kinds(ev))
	}
}

func TestUnreadableStatusChangesNoCondition(t *testing.T) {
	u := database.UPSRecord{}
	read(&u, status("OB LB"), at(0))
	for _, s := range []string{"WAIT", ""} {
		if ev := read(&u, status(s), at(1)); len(ev) != 0 || u.OnBatterySince == nil || u.LowBatterySince == nil {
			t.Errorf("status %q: %v %+v", s, kinds(ev), u)
		}
	}
	// OFF says nothing about the mains either, but does say the battery is not low.
	if ev := read(&u, status("OFF"), at(2)); !slices.Equal(kinds(ev), []string{"low_battery_cleared"}) || u.OnBatterySince == nil {
		t.Errorf("OFF: %v", kinds(ev))
	}
}

func TestOtherEvents(t *testing.T) {
	u := database.UPSRecord{}
	read(&u, status("OL"), at(0))
	if ev := read(&u, status("OL OVER BYPASS FSD RB"), at(1)); !slices.Equal(kinds(ev), []string{"replace_battery", "overload", "bypass", "forced_shutdown"}) {
		t.Errorf("start: %v", kinds(ev))
	}
	if ev := read(&u, status("OL"), at(2)); !slices.Equal(kinds(ev), []string{"replace_battery_cleared", "overload_cleared", "bypass_cleared"}) {
		t.Errorf("end: %v", kinds(ev))
	}
}

// An absent or unreadable measure is absent, never zero.
func TestMetrics(t *testing.T) {
	m := metrics(map[string]string{"battery.charge": " 0 ", "battery.runtime": "NA", "ups.load": "", "input.voltage": "NaN", "battery.temperature": "21.5"})
	if m.BatteryCharge == nil || *m.BatteryCharge != 0 {
		t.Error("a real zero was dropped")
	}
	if m.RuntimeSec != nil || m.LoadPercent != nil || m.InputVoltage != nil || m.OutputVoltage != nil {
		t.Errorf("invented measures: %+v", m)
	}
	if m.Temperature == nil || *m.Temperature != 21.5 {
		t.Error("battery.temperature is not used")
	}
}

func TestPresentDatesOnlyOldValuesAndHidesHosts(t *testing.T) {
	u := database.UPSRecord{ConnectionEnabled: true, Hosts: []models.UPSHost{{ID: "a"}, {ID: "b"}}}
	read(&u, status("OL"), at(0))
	if Present(u, hostscope.All()).LastOKAt != nil {
		t.Error("a date that moves at each poll defeats the WebSocket deduplication")
	}
	lose(&u, models.UPSCommStale, at(1))
	got := Present(u, hostscope.Of("b"))
	if got.LastOKAt == nil || !got.LastOKAt.Equal(at(0)) {
		t.Errorf("old values are not dated: %v", got.LastOKAt)
	}
	if len(got.Hosts) != 1 || got.Hosts[0].ID != "b" {
		t.Errorf("hosts: %+v", got.Hosts)
	}
}
