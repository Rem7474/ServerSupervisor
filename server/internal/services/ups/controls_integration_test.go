package ups

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/events"
	"github.com/serversupervisor/server/internal/models"
)

func (f *fixture) command(name string, ack bool) error {
	return f.svc.RunCommand(context.Background(), admin, f.ups("rack").ID, models.UPSCommandRequest{Command: name, AcknowledgeRisk: ack})
}

func (f *fixture) set(name, value string, ack bool) error {
	return f.svc.SetVariable(context.Background(), admin, f.ups("rack").ID, models.UPSVariableRequest{Name: name, Value: value, AcknowledgeRisk: ack})
}

// changes returns the requests that would act on the UPS.
func (f *fixture) changes() (out []string) {
	for _, l := range f.upsd.Lines() {
		if strings.HasPrefix(l, "INSTCMD") || strings.HasPrefix(l, "SET") {
			out = append(out, l)
		}
	}
	return out
}

// lastAudit returns the status and the details of the latest audit row.
func (f *fixture) lastAudit() (status, details string) {
	f.t.Helper()
	f.must(f.db.QueryRow(context.Background(), `SELECT status, details FROM audit_logs ORDER BY id DESC LIMIT 1`).Scan(&status, &details))
	return status, details
}

func TestControls(t *testing.T) {
	f := newFixture(t)
	f.poll()
	c, err := f.svc.Controls(context.Background(), f.ups("rack").ID)
	f.must(err)
	if !c.CanWrite || len(c.Commands) != 2 || c.Commands[0].Name != "beeper.mute" || c.Commands[1].Risk != "medium" {
		t.Errorf("commands: %+v", c)
	}
	if !slices.Equal(c.Blocked, []string{"load.off", "outlet.1.load.off", "shutdown.return", "outlet.1.switch"}) {
		t.Errorf("blocked: %v", c.Blocked)
	}
	byName := map[string]models.UPSWritable{}
	for _, v := range c.Variables {
		byName[v.Name] = v
	}
	if v := byName["battery.charge.low"]; v.Kind != "range" || v.Value != "20" || v.Risk != "high" || !slices.Equal(v.Ranges, []models.UPSRange{{Min: "10", Max: "50"}}) || v.Description == "" {
		t.Errorf("range: %+v", v)
	}
	if v := byName["input.sensitivity"]; v.Kind != "enum" || !slices.Equal(v.Options, []string{"low", "high"}) {
		t.Errorf("enum: %+v", v)
	}
	if v := byName["ups.id"]; v.Kind != "text" || v.MaxLength != 8 || v.Risk != "low" {
		t.Errorf("text: %+v", v)
	}
	if len(f.changes()) != 0 || f.upsd.Received("PASSWORD") {
		t.Errorf("reading the controls sent %v", f.upsd.Lines())
	}
}

func TestRunCommand(t *testing.T) {
	f := newFixture(t)
	f.poll()

	// Refused before upsd hears of it, even when the risk is acknowledged.
	for _, c := range []string{"load.off", "shutdown.return", "outlet.1.load.off", "LOAD.OFF", "beeper.mute\nINSTCMD rack load.off"} {
		if err := f.command(c, true); code(err) != apperr.CodeUPSCommandBlocked {
			t.Errorf("%q: %v", c, err)
		}
		if status, details := f.lastAudit(); status != "failed" || !strings.Contains(details, "never sends") {
			t.Errorf("%q audited as %s %q", c, status, details)
		}
	}
	if err := f.command("test.battery.start.quick", false); code(err) != apperr.CodeUPSRiskNotAcknowledged {
		t.Errorf("risk not acknowledged: %v", err)
	}
	if err := f.command("test.battery.start.deep", true); code(err) != apperr.CodeUPSCommandUnsupported {
		t.Errorf("unsupported: %v", err)
	}
	for _, status := range []string{"OB", "OL LB", "BYPASS"} {
		f.upsd.SetVar("rack", "ups.status", status)
		if err := f.command("test.battery.start.quick", true); code(err) != apperr.CodeUPSTestNotNow {
			t.Errorf("battery test with %s: %v", status, err)
		}
	}
	if got := f.changes(); len(got) != 0 {
		t.Fatalf("upsd received %v", got)
	}

	f.upsd.SetVar("rack", "ups.status", "OL")
	f.must(f.command("beeper.mute", false))
	f.must(f.command("test.battery.start.quick", true))
	if got := f.changes(); !slices.Equal(got, []string{"INSTCMD rack beeper.mute", "INSTCMD rack test.battery.start.quick"}) {
		t.Fatalf("upsd received %v", got)
	}
	if status, details := f.lastAudit(); status != "success" || !strings.Contains(details, "test.battery.start.quick") {
		t.Errorf("audit: %s %q", status, details)
	}
	list, err := f.svc.Events(context.Background(), f.ups("rack").ID, 0, 1)
	f.must(err)
	if len(list) != 1 || list[0].Type != "command" || list[0].Username != "root" || list[0].Detail != "test.battery.start.quick" {
		t.Errorf("history: %+v", list)
	}
}

// Without an answer nobody knows what the UPS did: it is said so, and never sent twice.
func TestOutcomeUnknown(t *testing.T) {
	f := newFixture(t)
	f.poll()
	f.svc.timeout = 500 * time.Millisecond
	f.upsd.HangOn("INSTCMD")
	if err := f.command("beeper.mute", false); code(err) != apperr.CodeUPSOutcomeUnknown {
		t.Errorf("command: %v", err)
	}
	if status, details := f.lastAudit(); status != "failed" || !strings.Contains(details, "may have been carried out") {
		t.Errorf("audit: %s %q", status, details)
	}
	f.upsd.HangOn("")
	f.upsd.DropOn("SET VAR")
	if err := f.set("ups.id", "new", false); code(err) != apperr.CodeUPSOutcomeUnknown {
		t.Errorf("variable: %v", err)
	}
	if got := f.changes(); len(got) != 2 {
		t.Errorf("sent again: %v", got)
	}
}

func TestSetVariable(t *testing.T) {
	f := newFixture(t)
	f.poll()
	for _, c := range []struct {
		name, value string
		ack         bool
		want        string
	}{
		{"outlet.1.switch", "off", true, apperr.CodeUPSVariableBlocked},
		{"OUTLET.1.switch", "off", true, apperr.CodeUPSVariableBlocked},
		{"ups.timer.shutdown", "0", true, apperr.CodeUPSVariableBlocked},
		{"ups.status", "OL", true, apperr.CodeUPSVariableUnsupported},
		{"battery.charge.low", "90", true, apperr.CodeUPSValueInvalid},
		{"battery.charge.low", "30", false, apperr.CodeUPSRiskNotAcknowledged},
		{"input.sensitivity", "medium", true, apperr.CodeUPSValueInvalid},
		{"ups.id", "far too long", false, apperr.CodeUPSValueInvalid},
		{"ups.id", `a"b`, false, apperr.CodeUPSValueInvalid},
	} {
		if err := f.set(c.name, c.value, c.ack); code(err) != c.want {
			t.Errorf("%s = %s: %v, want %s", c.name, c.value, err, c.want)
		}
		if status, _ := f.lastAudit(); status != "failed" {
			t.Errorf("%s = %s audited as %s", c.name, c.value, status)
		}
	}
	if got := f.changes(); len(got) != 0 {
		t.Fatalf("upsd received %v", got)
	}
	f.must(f.set("battery.charge.low", "30", true))
	f.must(f.set("ups.id", "a b", false))
	if low, id := f.upsd.Var("rack", "battery.charge.low"), f.upsd.Var("rack", "ups.id"); low != "30" || id != "a b" {
		t.Errorf("values: %q, %q", low, id)
	}
	if got := f.events("rack"); !slices.Equal(got, []string{"variable_set", "variable_set"}) {
		t.Errorf("history: %v", got)
	}
}

// What the administrator is told, and that the password is in none of it.
func TestWriteFailures(t *testing.T) {
	f := newFixture(t)
	f.poll()
	ctx := context.Background()
	user, _ := f.upsd.Credentials()
	const secret = "hunter2-wrong"
	r := models.UPSConnectionRequest{Name: "nut", Host: f.upsd.Host, Port: f.upsd.Port, Username: user, Password: secret, Enabled: true}
	update := func() { t.Helper(); _, err := f.svc.UpdateConnection(ctx, admin, f.conn.ID, r); f.must(err) }

	update()
	denied := f.command("beeper.mute", false)
	if code(denied) != apperr.CodeUPSAccessDenied || !f.upsd.Received("PASSWORD") {
		t.Errorf("wrong password: %v", denied)
	}
	var audit string
	f.must(f.db.QueryRow(ctx, `SELECT string_agg(a::text, ' ') FROM audit_logs a`).Scan(&audit))
	raw, _ := json.Marshal(apperr.From(denied))
	if strings.Contains(audit, secret) || bytes.Contains(raw, []byte(secret)) || strings.Contains(denied.Error(), secret) {
		t.Error("the password shows")
	}

	r.Username, r.Password = "", ""
	update()
	if err := f.command("beeper.mute", false); code(err) != apperr.CodeUPSNoCredentials {
		t.Errorf("no user: %v", err)
	}
	if c, err := f.svc.Controls(ctx, f.ups("rack").ID); err != nil || c.CanWrite {
		t.Errorf("controls without a user: %+v, %v", c, err)
	}
	f.upsd.SetErr("rack", "DRIVER-NOT-CONNECTED")
	if err := f.command("beeper.mute", false); code(err) != apperr.CodeUPSRejected {
		t.Errorf("driver down: %v", err)
	}
	r.Enabled = false
	update()
	if err := f.command("beeper.mute", false); code(err) != apperr.CodeUPSConnectionDisabled {
		t.Errorf("disabled: %v", err)
	}
	r.Enabled = true
	update()
	f.upsd.Stop()
	if err := f.command("beeper.mute", false); code(err) != apperr.CodeUPSUnreachable {
		t.Errorf("stopped: %v", err)
	}
}

type noAudit struct{ Repository }

func (noAudit) CreateAuditLog(context.Context, string, string, string, string, string, string) (int64, error) {
	return 0, context.DeadlineExceeded
}

func TestNoChangeWithoutAudit(t *testing.T) {
	f := newFixture(t)
	f.poll()
	id := f.ups("rack").ID
	svc := NewService(noAudit{f.db}, events.NewBus())
	if err := svc.RunCommand(context.Background(), admin, id, models.UPSCommandRequest{Command: "beeper.mute"}); err == nil || len(f.changes()) != 0 {
		t.Errorf("err = %v, upsd received %v", err, f.changes())
	}
}
