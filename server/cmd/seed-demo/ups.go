package main

import (
	"context"
	"math"
	"strconv"
	"time"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
)

const demoUPSConnName = "Demo - NUT"

// seedUPS creates one upsd server with three UPS that expose different things:
// a complete one, one running on its battery, and one that only gives a status.
// The connection is enabled because a disabled one shows its UPS as paused; the
// UPS poller never runs in demo mode (cmd/server/main.go).
func seedUPS(ctx context.Context, db *database.DB) error {
	conns, err := db.ListUPSConnections(ctx)
	if err != nil {
		return err
	}
	for _, c := range conns {
		if c.Name == demoUPSConnName {
			if err := db.DeleteUPSConnection(ctx, c.ID); err != nil {
				return err
			}
		}
	}
	connID, err := db.CreateUPSConnection(ctx, models.UPSConnectionRequest{
		Name: demoUPSConnName, Host: "nut-demo.example.com", Port: 3493, Enabled: true, PollIntervalSec: 10,
	})
	if err != nil {
		return err
	}
	if err := db.SetUPSConnectionResult(ctx, connID, "", "", anchor); err != nil {
		return err
	}

	ago := func(d time.Duration) *time.Time { t := anchor.Add(-d); return &t }
	secs := func(n int64) *int64 { return &n }
	num := func(v float64) *float64 { return &v }

	rack := database.UPSRecord{
		Description: "Baie principale", CommState: models.UPSCommOK, Status: "OL CHRG", LastOKAt: &anchor,
		Variables: map[string]string{
			"device.mfr": "Eaton", "device.model": "Ellipse PRO 1600", "ups.status": "OL CHRG",
			"battery.charge": "97", "battery.runtime": "2460", "battery.voltage": "27.1", "battery.charge.low": "20",
			"input.voltage": "232.4", "output.voltage": "231.8", "ups.load": "24", "ups.realpower": "236",
			"ups.temperature": "28.5", "ups.beeper.status": "enabled", "ups.delay.shutdown": "20",
		},
	}
	lab := database.UPSRecord{
		Description: "Bureau", CommState: models.UPSCommOK, Status: "OB DISCHRG RB", LastOKAt: &anchor,
		OnBatterySince: ago(6 * time.Minute), ReplaceBatterySince: ago(72 * time.Hour),
		Variables: map[string]string{
			"device.mfr": "American Power Conversion", "device.model": "Back-UPS ES 700G", "ups.status": "OB DISCHRG RB",
			"battery.charge": "61", "battery.runtime": "780", "battery.voltage": "12.4", "input.voltage": "0.0", "ups.load": "38",
		},
	}
	box := database.UPSRecord{
		Description: "Box fibre", CommState: models.UPSCommOK, Status: "OL", LastOKAt: &anchor,
		Variables: map[string]string{"ups.status": "OL", "ups.mfr": "Generic"},
	}

	for _, d := range []struct {
		name   string
		rec    database.UPSRecord
		hosts  []string
		events []models.UPSEvent
		curve  func(i int) models.UPSMetrics
	}{
		{"baie", rack, []string{"demo-web-01", "demo-db-01"}, []models.UPSEvent{
			{Type: models.UPSEventPowerLost, OccurredAt: anchor.Add(-50 * time.Hour), BatteryCharge: num(100), RuntimeSec: num(2580)},
			{Type: models.UPSEventPowerRestored, OccurredAt: anchor.Add(-50*time.Hour + 4*time.Minute), DurationSec: secs(240), BatteryCharge: num(88), RuntimeSec: num(2210)},
		}, func(i int) models.UPSMetrics {
			wave := math.Sin(float64(i) / 11)
			return models.UPSMetrics{BatteryCharge: num(97), RuntimeSec: num(2460 - 90*wave), BatteryVoltage: num(27.1), LoadPercent: num(24 + 3*wave),
				InputVoltage: num(232 + 1.5*wave), OutputVoltage: num(231.5 + wave), RealPower: num(236 + 30*wave), Temperature: num(28.5 + wave)}
		}},
		{"bureau", lab, []string{"demo-worker-01"}, []models.UPSEvent{
			{Type: models.UPSEventReplaceBattery, OccurredAt: anchor.Add(-72 * time.Hour), BatteryCharge: num(100)},
			{Type: models.UPSEventPowerLost, OccurredAt: anchor.Add(-6 * time.Minute), BatteryCharge: num(100), RuntimeSec: num(1260)},
		}, func(i int) models.UPSMetrics {
			return models.UPSMetrics{BatteryCharge: num(100), LoadPercent: num(38 + 2*math.Sin(float64(i)/7)), InputVoltage: num(231), BatteryVoltage: num(13.6)}
		}},
		{"box", box, nil, nil, nil},
	} {
		id, err := db.CreateUPS(ctx, connID, d.name, d.rec.Description)
		if err != nil {
			return err
		}
		d.rec.ID = id
		if d.curve != nil {
			for i := range 24 * 12 {
				at := anchor.Add(-time.Duration(i) * 5 * time.Minute)
				p := &models.UPSHistoryPoint{Timestamp: at, UPSMetrics: d.curve(i)}
				if d.rec.OnBatterySince != nil && at.After(*d.rec.OnBatterySince) {
					p.OnBattery = true
					charge, _ := strconv.ParseFloat(d.rec.Variables["battery.charge"], 64)
					p.BatteryCharge, p.InputVoltage = &charge, num(0)
				}
				if err := db.SaveUPS(ctx, d.rec, nil, p); err != nil {
					return err
				}
			}
		}
		if err := db.SaveUPS(ctx, d.rec, d.events, nil); err != nil {
			return err
		}
		if len(d.hosts) > 0 {
			if err := db.SetUPSHosts(ctx, id, d.hosts); err != nil {
				return err
			}
		}
	}
	return nil
}
