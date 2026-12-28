package ups

import (
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/hostscope"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/nutclient"
)

// flags are the words of ups.status. Drivers may add words of their own: those
// are kept for display and never interpreted.
type flags []string

func parseFlags(status string) flags { return strings.Fields(strings.ToUpper(status)) }

func (f flags) has(flag string) bool { return slices.Contains(f, flag) }

// readable is false while the status says nothing yet: absent, or upsd waiting
// for the first data of the driver.
func (f flags) readable() bool { return len(f) > 0 && !f.has("WAIT") }

// onBattery tells whether the UPS runs on its battery; known is false when the
// status says neither OL nor OB (off, bypass, waiting for data).
func (f flags) onBattery() (on, known bool) {
	switch {
	case f.has("OB"):
		return true, true
	case f.has("OL"):
		return false, true
	}
	return false, false
}

func state(u database.UPSRecord) string {
	f := parseFlags(u.Status)
	on, known := f.onBattery()
	switch {
	case !u.ConnectionEnabled:
		return models.UPSStatePaused
	case u.CommState == "":
		return models.UPSStateUnknown
	case u.CommState != models.UPSCommOK:
		return models.UPSStateUnreachable
	case on && f.has("LB"):
		return models.UPSStateLowBattery
	case on:
		return models.UPSStateOnBattery
	case f.has("OFF"):
		return models.UPSStateOff
	case f.has("BYPASS"):
		return models.UPSStateBypass
	case known:
		return models.UPSStateOnline
	default:
		return models.UPSStateUnknown
	}
}

// number reads a variable; nil when it is absent or not a number.
func number(vars map[string]string, name string) *float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(vars[name]), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	return &v
}

func firstNumber(vars map[string]string, names ...string) *float64 {
	for _, n := range names {
		if v := number(vars, n); v != nil {
			return v
		}
	}
	return nil
}

func metrics(vars map[string]string) models.UPSMetrics {
	return models.UPSMetrics{
		BatteryCharge:  number(vars, "battery.charge"),
		RuntimeSec:     number(vars, "battery.runtime"),
		BatteryVoltage: number(vars, "battery.voltage"),
		LoadPercent:    number(vars, "ups.load"),
		InputVoltage:   number(vars, "input.voltage"),
		OutputVoltage:  number(vars, "output.voltage"),
		RealPower:      number(vars, "ups.realpower"),
		Temperature:    firstNumber(vars, "ups.temperature", "battery.temperature"),
	}
}

func firstText(vars map[string]string, names ...string) string {
	for _, n := range names {
		if v := strings.TrimSpace(vars[n]); v != "" {
			return v
		}
	}
	return ""
}

// Present turns a stored UPS into what the interface receives, without the
// machines the account may not see.
func Present(u database.UPSRecord, scope hostscope.Scope) models.UPS {
	out := models.UPS{
		ID: u.ID, ConnectionID: u.ConnectionID, ConnectionName: u.ConnectionName, Name: u.Name, Description: u.Description,
		Manufacturer: firstText(u.Variables, "device.mfr", "ups.mfr"),
		Model:        firstText(u.Variables, "device.model", "ups.model"),
		State:        state(u), CommState: u.CommState,
		Flags:   append([]string{}, parseFlags(u.Status)...),
		Alarm:   u.Variables["ups.alarm"],
		Metrics: metrics(u.Variables),

		OnBatterySince: u.OnBatterySince, LowBatterySince: u.LowBatterySince,
		ReplaceBatterySince: u.ReplaceBatterySince, CommLostSince: u.CommLostSince,
		Hosts: append([]models.UPSHost{}, hostscope.Filter(scope, u.Hosts, func(h models.UPSHost) bool { return scope.Allows(h.ID) })...),
	}
	// A date that moves at each poll would push a new snapshot each time.
	if out.State == models.UPSStateUnreachable || out.State == models.UPSStatePaused {
		out.LastOKAt = u.LastOKAt
	}
	return out
}

// PresentAll applies Present to a list, never nil.
func PresentAll(list []database.UPSRecord, scope hostscope.Scope) []models.UPS {
	out := make([]models.UPS, 0, len(list))
	for _, u := range list {
		out = append(out, Present(u, scope))
	}
	return out
}

// read applies a fresh reading to a stored UPS and returns the events it causes.
// The comparison is made with what is stored, so a restart of the server neither
// loses nor repeats one. The very first reading is a starting point, not news.
func read(u *database.UPSRecord, vars map[string]string, now time.Time) []models.UPSEvent {
	first := u.LastOKAt == nil
	before, after := parseFlags(u.Status), parseFlags(vars["ups.status"])
	m := metrics(vars)
	var events []models.UPSEvent
	add := func(kind string, since *time.Time) {
		e := models.UPSEvent{Type: kind, OccurredAt: now, BatteryCharge: m.BatteryCharge, RuntimeSec: m.RuntimeSec}
		if since != nil {
			d := int64(now.Sub(*since).Seconds())
			e.DurationSec = &d
		}
		events = append(events, e)
	}
	// condition keeps the start date of a lasting condition up to date.
	condition := func(since **time.Time, holds bool, started, ended string) {
		switch {
		case holds && *since == nil:
			*since = &now
			add(started, nil)
		case !holds && *since != nil:
			add(ended, *since)
			*since = nil
		}
	}

	if u.CommLostSince != nil {
		add(models.UPSEventCommRestored, u.CommLostSince)
		u.CommLostSince = nil
	}
	if on, known := after.onBattery(); known {
		condition(&u.OnBatterySince, on, models.UPSEventPowerLost, models.UPSEventPowerRestored)
	}
	if after.readable() {
		condition(&u.LowBatterySince, after.has("LB"), models.UPSEventLowBattery, models.UPSEventLowBatteryCleared)
		condition(&u.ReplaceBatterySince, after.has("RB"), models.UPSEventReplaceBattery, models.UPSEventReplaceBatteryCleared)
		for _, c := range []struct{ flag, started, ended string }{
			{"OVER", models.UPSEventOverload, models.UPSEventOverloadCleared},
			{"BYPASS", models.UPSEventBypass, models.UPSEventBypassCleared},
			{"FSD", models.UPSEventForcedShutdown, ""},
		} {
			switch had, has := before.has(c.flag), after.has(c.flag); {
			case has && !had:
				add(c.started, nil)
			case had && !has && c.ended != "":
				add(c.ended, nil)
			}
		}
	}
	u.Status = vars["ups.status"]
	u.CommState = models.UPSCommOK
	u.Variables = vars
	u.LastOKAt = &now
	if first {
		return nil
	}
	return events
}

// lose records that a UPS cannot be read. Its last values and the conditions in
// progress stay as they were: losing the network during a power cut must not
// look like the power coming back.
func lose(u *database.UPSRecord, comm string, now time.Time) []models.UPSEvent {
	u.CommState = comm
	if u.CommLostSince != nil {
		return nil
	}
	u.CommLostSince = &now
	if u.LastOKAt == nil {
		return nil
	}
	m := metrics(u.Variables)
	return []models.UPSEvent{{Type: models.UPSEventCommLost, OccurredAt: now, BatteryCharge: m.BatteryCharge, RuntimeSec: m.RuntimeSec, Detail: comm}}
}

func asServerError(err error) (*nutclient.ServerError, bool) {
	var se *nutclient.ServerError
	ok := errors.As(err, &se)
	return se, ok
}
