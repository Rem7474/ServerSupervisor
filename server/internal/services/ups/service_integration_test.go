package ups

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/events"
	"github.com/serversupervisor/server/internal/hostscope"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/nutclient/nuttest"
	"github.com/serversupervisor/server/internal/testutil"
)

var admin = Actor{Username: "root", ClientIP: "192.0.2.1"}

type fixture struct {
	t    *testing.T
	db   *database.DB
	svc  *Service
	upsd *nuttest.Server
	conn *models.UPSConnection
}

func (f *fixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func newFixture(t *testing.T) *fixture {
	db := testutil.NewPostgresDB(t)
	f := &fixture{t: t, db: db, upsd: nuttest.New(t), svc: NewService(db, events.NewBus())}
	f.svc.timeout = 2 * time.Second
	f.upsd.SetUPS("rack", nuttest.UPS{Description: "Main rack", Vars: map[string]nuttest.Var{
		"ups.status": {Value: "OL"}, "battery.charge": {Value: "100"}, "device.mfr": {Value: "ACME"}, "device.model": {Value: "3000"},
		"battery.charge.low": {Value: "20", Writable: true, Type: "RANGE NUMBER", Range: [][2]string{{"10", "50"}}},
		"ups.id":             {Value: "rack", Writable: true, Type: "STRING:8"},
		"input.sensitivity":  {Value: "high", Writable: true, Type: "ENUM", Enum: []string{"low", "high"}},
		"outlet.1.switch":    {Value: "on", Writable: true, Type: "ENUM", Enum: []string{"on", "off"}},
	}, Commands: []string{"beeper.mute", "test.battery.start.quick", "load.off", "shutdown.return", "outlet.1.load.off"}})
	f.upsd.SetUPS("desk", nuttest.UPS{Vars: map[string]nuttest.Var{"ups.status": {Value: "OL"}}})
	user, pass := f.upsd.Credentials()
	conn, err := f.svc.CreateConnection(context.Background(), admin, models.UPSConnectionRequest{Name: "nut", Host: f.upsd.Host, Port: f.upsd.Port, Username: user, Password: pass, Enabled: true})
	f.must(err)
	f.conn = conn
	return f
}

func (f *fixture) poll() *models.UPSConnection {
	f.t.Helper()
	c, err := f.svc.PollNow(context.Background(), f.conn.ID)
	f.must(err)
	return c
}

func (f *fixture) ups(name string) models.UPS {
	f.t.Helper()
	list, err := f.svc.List(context.Background(), hostscope.All())
	f.must(err)
	for _, u := range list {
		if u.Name == name {
			return u
		}
	}
	f.t.Fatalf("no UPS %q in %+v", name, list)
	return models.UPS{}
}

func (f *fixture) events(name string) []string {
	f.t.Helper()
	list, err := f.svc.Events(context.Background(), f.ups(name).ID, 0, 0)
	f.must(err)
	slices.Reverse(list)
	return kinds(list)
}

func code(err error) string {
	if err == nil {
		return ""
	}
	return apperr.From(err).I18nKey
}

func TestPollFollowsTheUPS(t *testing.T) {
	f := newFixture(t)
	if c := f.poll(); c.LastErrorReason != "" || c.LastSuccessAt == nil || c.UPSCount != 2 {
		t.Fatalf("connection: %+v", c)
	}
	rack := f.ups("rack")
	if rack.State != "online" || rack.Model != "3000" || rack.Description != "Main rack" || *rack.Metrics.BatteryCharge != 100 || rack.Metrics.LoadPercent != nil {
		t.Fatalf("rack: %+v", rack)
	}

	f.upsd.SetVar("rack", "ups.status", "OB")
	f.poll()
	// A new service has no memory: what follows must come from the database.
	f.svc = NewService(f.db, events.NewBus())
	f.svc.timeout = 2 * time.Second
	f.poll()
	if got := f.events("rack"); !slices.Equal(got, []string{"power_lost"}) {
		t.Fatalf("after a restart: %v", got)
	}

	// One UPS in trouble does not hide the other.
	f.upsd.SetErr("rack", "DATA-STALE")
	f.poll()
	if r, d := f.ups("rack"), f.ups("desk"); r.State != "unreachable" || r.CommState != "stale" || r.OnBatterySince == nil || r.LastOKAt == nil || d.State != "online" {
		t.Fatalf("stale: %+v / %+v", r, d)
	}
	f.upsd.SetErr("rack", "")

	// A session cut half-way says nothing reliable about the UPS it was reading.
	f.upsd.DropOn("LIST VAR rack")
	if c := f.poll(); c.LastErrorReason == "" {
		t.Fatalf("a cut session is a success: %+v", c)
	}
	f.upsd.DropOn("")
	f.upsd.SetVar("rack", "ups.status", "OL")
	f.poll()
	if got := f.events("rack"); !slices.Equal(got, []string{"power_lost", "comm_lost", "comm_restored", "power_restored"}) {
		t.Fatalf("history: %v", got)
	}

	// Removed from ups.conf: kept until an administrator forgets it.
	if err := f.svc.Delete(context.Background(), admin, f.ups("desk").ID); code(err) != apperr.CodeUPSStillDeclared {
		t.Errorf("a declared UPS can be deleted: %v", err)
	}
	f.upsd.RemoveUPS("desk")
	f.poll()
	desk := f.ups("desk")
	if desk.CommState != "missing" {
		t.Fatalf("desk: %+v", desk)
	}
	f.must(f.svc.Delete(context.Background(), admin, desk.ID))

	f.upsd.Stop()
	if c := f.poll(); c.LastErrorReason == "" || c.LastErrorAt == nil {
		t.Errorf("a stopped upsd is a success: %+v", c)
	}
	if u := f.ups("rack"); u.CommState != "unreachable" {
		t.Errorf("rack: %+v", u)
	}

	h, err := f.svc.History(context.Background(), f.ups("rack").ID, 1)
	f.must(err)
	if len(h.Points) == 0 || *h.Points[0].BatteryCharge != 100 || h.Points[0].LoadPercent != nil || h.BucketSec != 60 {
		t.Errorf("history: %+v", h)
	}

	// The curves are a hypertable: the cascade must reach them.
	f.must(f.svc.DeleteConnection(context.Background(), admin, f.conn.ID))
	var left int
	f.must(f.db.QueryRow(context.Background(), `SELECT (SELECT COUNT(*) FROM ups_samples) + (SELECT COUNT(*) FROM ups_events) + (SELECT COUNT(*) FROM ups_devices)`).Scan(&left))
	if left != 0 {
		t.Errorf("%d rows left after the connection was deleted", left)
	}
}

func TestPollDueHonoursTheInterval(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	now := time.Now()
	f.svc.now = func() time.Time { return now }
	sessions := func() (n int) {
		for _, l := range f.upsd.Lines() {
			if l == "LIST UPS" {
				n++
			}
		}
		return n
	}
	wait := func(want int) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for sessions() < want && time.Now().Before(deadline) {
			time.Sleep(20 * time.Millisecond)
		}
		poll := f.svc.pollStateOf(f.conn.ID)
		poll.mu.Lock() // the poll is over
		got := sessions()
		poll.mu.Unlock()
		if got != want {
			t.Fatalf("%d sessions, want %d", got, want)
		}
	}
	f.svc.PollDue(ctx)
	wait(1)
	now = now.Add(5 * time.Second)
	f.svc.PollDue(ctx)
	time.Sleep(200 * time.Millisecond)
	wait(1)
	now = now.Add(5 * time.Second)
	f.svc.PollDue(ctx)
	wait(2)

	_, err := f.svc.UpdateConnection(ctx, admin, f.conn.ID, models.UPSConnectionRequest{Name: "nut", Host: f.upsd.Host, Port: f.upsd.Port, Enabled: false})
	f.must(err)
	now = now.Add(time.Hour)
	f.svc.PollDue(ctx)
	time.Sleep(200 * time.Millisecond)
	wait(2)
	if u := f.ups("rack"); u.State != "paused" {
		t.Errorf("disabled connection: %s", u.State)
	}
}

func TestConnections(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	user, pass := f.upsd.Credentials()
	valid := models.UPSConnectionRequest{Name: "nut", Host: f.upsd.Host, Port: f.upsd.Port, Username: user, Enabled: true}
	change := func(edit func(*models.UPSConnectionRequest)) models.UPSConnectionRequest {
		r := valid
		edit(&r)
		return r
	}

	for want, r := range map[string]models.UPSConnectionRequest{
		apperr.CodeUPSNameInvalid:        change(func(r *models.UPSConnectionRequest) { r.Name = " " }),
		apperr.CodeUPSAddressInvalid:     change(func(r *models.UPSConnectionRequest) { r.Host = "http://nas" }),
		apperr.CodeUPSIntervalInvalid:    change(func(r *models.UPSConnectionRequest) { r.PollIntervalSec = 1 }),
		apperr.CodeUPSCredentialsInvalid: change(func(r *models.UPSConnectionRequest) { r.Password = "a\nFSD rack" }),
		apperr.CodeUPSUsernameRequired:   change(func(r *models.UPSConnectionRequest) { r.Username, r.Password = "", "x" }),
		apperr.CodeUPSPasswordRequired:   valid,
		apperr.CodeUPSConnectionExists:   change(func(r *models.UPSConnectionRequest) { r.Password = pass }),
	} {
		if _, err := f.svc.CreateConnection(ctx, admin, r); code(err) != want {
			t.Errorf("got %v, want %s", err, want)
		}
	}

	stored := func() string {
		c, err := f.db.GetUPSConnection(ctx, f.conn.ID)
		f.must(err)
		return c.Password
	}
	if c, err := f.svc.UpdateConnection(ctx, admin, f.conn.ID, valid); err != nil || !c.HasPassword || stored() != pass {
		t.Errorf("an empty password does not keep the stored one: %+v %v", c, err)
	}
	// Moving the connection would send the stored password to another machine.
	if _, err := f.svc.UpdateConnection(ctx, admin, f.conn.ID, change(func(r *models.UPSConnectionRequest) { r.Host = "192.0.2.66" })); code(err) != apperr.CodeUPSPasswordRequired {
		t.Errorf("moved with its password: %v", err)
	}
	if c, err := f.svc.UpdateConnection(ctx, admin, f.conn.ID, change(func(r *models.UPSConnectionRequest) { r.Username = "" })); err != nil || c.HasPassword || stored() != "" {
		t.Errorf("removing the user keeps the password: %+v %v", c, err)
	}

	res, err := f.svc.TestConnection(ctx, valid)
	if err != nil || !res.Success || len(res.UPS) != 2 || res.UPS[0].Description != "Main rack" {
		t.Errorf("test: %+v %v", res, err)
	}
	if known, err := f.svc.List(ctx, hostscope.All()); err != nil || len(known) != 0 {
		t.Errorf("a test stored something: %+v %v", known, err)
	}
	f.upsd.Stop()
	if res, err := f.svc.TestConnectionByID(ctx, f.conn.ID); err != nil || res.Success || res.Reason == "" {
		t.Errorf("test of a stopped server: %+v %v", res, err)
	}
	for _, id := range []string{"nope", "00000000-0000-0000-0000-000000000000"} {
		if _, err := f.svc.PollNow(ctx, id); code(err) != apperr.CodeUPSConnectionNotFound {
			t.Errorf("connection %s: %v", id, err)
		}
		if _, err := f.svc.Get(ctx, id, hostscope.All()); code(err) != apperr.CodeUPSNotFound {
			t.Errorf("ups %s: %v", id, err)
		}
	}
}

func TestSetHosts(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.poll()
	for _, id := range []string{"h1", "h2"} {
		f.must(f.db.RegisterHost(ctx, &models.Host{ID: id, Name: "name-" + id, Hostname: id, IPAddress: "10.0.0.1", APIKey: id, Status: "online"}))
	}
	rack, desk := f.ups("rack").ID, f.ups("desk").ID
	f.must(f.svc.SetHosts(ctx, admin, rack, []string{"h1", "h2", "h1"}))
	f.must(f.svc.SetHosts(ctx, admin, desk, []string{"h1"})) // two power supplies
	if err := f.svc.SetHosts(ctx, admin, rack, []string{"h1", "ghost"}); code(err) != apperr.CodeUPSUnknownHost {
		t.Errorf("unknown host: %v", err)
	}
	if got := f.ups("rack").Hosts; len(got) != 2 || got[0].Name != "name-h1" || got[0].Status != "online" {
		t.Errorf("a refused change was applied, or the hosts are wrong: %+v", got)
	}
	if list, err := f.svc.ListByHost(ctx, "h1", hostscope.All()); err != nil || len(list) != 2 {
		t.Errorf("by host: %+v %v", list, err)
	}
	f.must(f.svc.SetHosts(ctx, admin, rack, nil))
	if got := f.ups("rack").Hosts; len(got) != 0 {
		t.Errorf("not cleared: %+v", got)
	}
}

// The password must appear in no answer, log line, stored error or audit row.
func TestPasswordNeverLeaks(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })

	f := newFixture(t)
	ctx := context.Background()
	const secret = "hunter2-wrong"
	user, _ := f.upsd.Credentials()
	f.upsd.RequireLoginForReads() // so that the password is really used, and refused
	r := models.UPSConnectionRequest{Name: "nut", Host: f.upsd.Host, Port: f.upsd.Port, Username: user, Password: secret, Enabled: true}
	conn, err := f.svc.UpdateConnection(ctx, admin, f.conn.ID, r)
	f.must(err)
	polled := f.poll()
	if polled.LastErrorReason != "access_denied" {
		t.Fatalf("the password was not used: %+v", polled)
	}
	list, err := f.svc.ListConnections(ctx)
	f.must(err)
	full, err := f.db.GetUPSConnection(ctx, f.conn.ID)
	f.must(err)
	tested, err := f.svc.TestConnection(ctx, r)
	f.must(err)
	var audit string
	f.must(f.db.QueryRow(ctx, `SELECT string_agg(a::text, ' ') FROM audit_logs a`).Scan(&audit))
	if !strings.Contains(audit, "ups_connection_update") {
		t.Fatalf("no audit: %s", audit)
	}
	for name, v := range map[string]any{"update": conn, "poll": polled, "list": list, "full record": full, "test": tested, "audit": audit, "logs": logs.String()} {
		raw, err := json.Marshal(v)
		f.must(err)
		if bytes.Contains(raw, []byte(secret)) {
			t.Errorf("%s shows the password: %s", name, raw)
		}
	}
}
