package nutclient_test

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/nutclient"
	"github.com/serversupervisor/server/internal/nutclient/nuttest"
)

func office() nuttest.UPS {
	return nuttest.UPS{
		Description: `Rack "A"`,
		Vars: map[string]nuttest.Var{
			"ups.status":         {Value: "OL CHRG"},
			"battery.charge":     {Value: "87"},
			"battery.charge.low": {Value: "20", Writable: true, Type: "RANGE NUMBER", Range: [][2]string{{"10", "50"}}},
			"ups.id":             {Value: `a\b "c" #1`, Writable: true, Type: "STRING:8"},
			"input.sensitivity":  {Value: "high", Writable: true, Type: "ENUM", Enum: []string{"low", "high"}},
		},
		Commands: []string{"beeper.mute", "load.off"},
	}
}

func dial(t *testing.T, s *nuttest.Server, change func(*nutclient.Config)) *nutclient.Client {
	t.Helper()
	user, pass := s.Credentials()
	cfg := nutclient.Config{Host: s.Host, Port: s.Port, Username: user, Password: pass, Timeout: 3 * time.Second}
	if change != nil {
		change(&cfg)
	}
	c, err := nutclient.Dial(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

func TestReadsAreAnonymousAndUnquoted(t *testing.T) {
	s := nuttest.New(t)
	s.SetUPS("office", office())
	s.SetUPS("bare", nuttest.UPS{Description: "Unavailable"})
	c := dial(t, s, nil)

	list, err := c.ListUPS()
	if err != nil || len(list) != 2 || list[0].Description != `Rack "A"` || list[1].Description != "" {
		t.Fatalf("ListUPS = %+v, %v", list, err)
	}
	vars, err := c.ListVars("office")
	if err != nil || vars["ups.id"] != `a\b "c" #1` || vars["ups.status"] != "OL CHRG" {
		t.Fatalf("ListVars = %v, %v", vars, err)
	}
	rw, err := c.ListWritable("office")
	if err != nil || len(rw) != 3 {
		t.Fatalf("ListWritable = %v, %v", rw, err)
	}
	cmds, err := c.ListCommands("office")
	if err != nil || !slices.Equal(cmds, []string{"beeper.mute", "load.off"}) {
		t.Fatalf("ListCommands = %v, %v", cmds, err)
	}
	enum, err := c.ListEnum("office", "input.sensitivity")
	if err != nil || !slices.Equal(enum, []string{"low", "high"}) {
		t.Fatalf("ListEnum = %v, %v", enum, err)
	}
	ranges, err := c.ListRange("office", "battery.charge.low")
	if err != nil || len(ranges) != 1 || ranges[0] != (nutclient.Range{Min: "10", Max: "50"}) {
		t.Fatalf("ListRange = %v, %v", ranges, err)
	}
	typ, err := c.Type("office", "ups.id")
	if err != nil || !typ.Writable || typ.MaxLen != 8 || typ.Enum {
		t.Fatalf("Type = %+v, %v", typ, err)
	}
	// The password must not cross the network for a read, nor must the client
	// ever count as a machine fed by the UPS.
	for _, verb := range []string{"USERNAME", "PASSWORD", "LOGIN", "FSD"} {
		if s.Received(verb) {
			t.Errorf("%s was sent for a read", verb)
		}
	}
}

func TestReadsAuthenticateWhenTheServerAsks(t *testing.T) {
	s := nuttest.New(t)
	s.SetUPS("office", office())
	s.RequireLoginForReads()
	if _, err := dial(t, s, nil).ListVars("office"); err != nil {
		t.Fatal(err)
	}
	_, err := dial(t, s, func(c *nutclient.Config) { c.Password = "wrong" }).ListVars("office")
	if nutclient.ReasonOf(err) != nutclient.ReasonAccessDenied {
		t.Errorf("wrong password: %v", err)
	}
	_, err = dial(t, s, func(c *nutclient.Config) { c.Username = "" }).ListVars("office")
	if nutclient.ReasonOf(err) != nutclient.ReasonNoCredentials {
		t.Errorf("no user: %v", err)
	}
}

func TestChanges(t *testing.T) {
	s := nuttest.New(t)
	s.SetUPS("office", office())
	c := dial(t, s, nil)
	if err := c.InstantCommand("office", "beeper.mute"); err != nil {
		t.Fatal(err)
	}
	if err := c.SetVar("office", "ups.id", `x "y" \z`); err != nil || s.Var("office", "ups.id") != `x "y" \z` {
		t.Fatalf("SetVar: %v, stored %q", err, s.Var("office", "ups.id"))
	}
	var se *nutclient.ServerError
	if err := c.SetVar("office", "battery.charge", "1"); !errors.As(err, &se) || se.Code != "READONLY" {
		t.Errorf("read-only variable: %v", err)
	}
	err := dial(t, s, func(c *nutclient.Config) { c.Password = "wrong-pass" }).InstantCommand("office", "beeper.mute")
	if nutclient.ReasonOf(err) != nutclient.ReasonAccessDenied || strings.Contains(err.Error(), "wrong-pass") {
		t.Errorf("wrong password: %v", err)
	}
}

// A newline in an argument would start a second request on the connection.
func TestArgumentsCannotInjectARequest(t *testing.T) {
	s := nuttest.New(t)
	s.SetUPS("office", office())
	const evil = "x\nINSTCMD office load.off"
	c := dial(t, s, nil)
	for name, err := range map[string]error{
		"command":  c.InstantCommand("office", evil),
		"spaces":   c.InstantCommand("office", "beeper.mute extra"),
		"device":   c.InstantCommand(evil, "beeper.mute"),
		"variable": c.SetVar("office", evil, "1"),
		"value":    c.SetVar("office", "ups.id", evil),
		"password": dial(t, s, func(c *nutclient.Config) { c.Password = evil }).InstantCommand("office", "beeper.mute"),
	} {
		if !errors.Is(err, nutclient.ErrInvalidArgument) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if s.Received("INSTCMD") || s.Received("SET") {
		t.Errorf("something was sent: %v", s.Lines())
	}
}

// Without an answer, the UPS may have obeyed: that is not a plain failure.
func TestChangeWithoutAnswerIsUncertain(t *testing.T) {
	s := nuttest.New(t)
	s.SetUPS("office", office())
	s.HangOn("INSTCMD")
	err := dial(t, s, func(c *nutclient.Config) { c.Timeout = 200 * time.Millisecond }).InstantCommand("office", "beeper.mute")
	var ue *nutclient.UncertainError
	if !errors.As(err, &ue) || nutclient.ReasonOf(err) != nutclient.ReasonTimeout {
		t.Errorf("got %v", err)
	}
}

func TestReadFailures(t *testing.T) {
	s := nuttest.New(t)
	s.SetUPS("office", office())

	s.SetErr("office", "DATA-STALE")
	var se *nutclient.ServerError
	if _, err := dial(t, s, nil).ListVars("office"); !errors.As(err, &se) || se.Code != "DATA-STALE" {
		t.Errorf("stale: %v", err)
	}
	s.SetErr("office", "")

	s.DropOn("LIST VAR")
	if vars, err := dial(t, s, nil).ListVars("office"); err == nil {
		t.Errorf("a list cut half-way was accepted: %v", vars)
	}
	s.DropOn("")

	s.HangOn("LIST UPS")
	_, err := dial(t, s, func(c *nutclient.Config) { c.Timeout = 200 * time.Millisecond }).ListUPS()
	if nutclient.ReasonOf(err) != nutclient.ReasonTimeout {
		t.Errorf("hang: %v", err)
	}
}

// Someone may type the port of another service.
func TestOtherServices(t *testing.T) {
	for name, banner := range map[string]string{
		"ssh":     "SSH-2.0-OpenSSH_9.6\r\n",
		"endless": strings.Repeat("a", 64*1024),
		"error":   "ERR <script>\n",
	} {
		t.Run(name, func(t *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = ln.Close() }()
			go func() {
				conn, err := ln.Accept()
				if err == nil {
					_, _ = conn.Write([]byte(banner))
					time.Sleep(500 * time.Millisecond)
					_ = conn.Close()
				}
			}()
			c, err := nutclient.Dial(context.Background(), nutclient.Config{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Timeout: 2 * time.Second})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			_, err = c.ListUPS()
			if nutclient.ReasonOf(err) != nutclient.ReasonNotNUT || strings.Contains(err.Error(), "script") {
				t.Errorf("got %v", err)
			}
		})
	}
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	_, err := nutclient.Dial(context.Background(), nutclient.Config{Host: "127.0.0.1", Port: port, Timeout: 5 * time.Second})
	if r := nutclient.ReasonOf(err); r != nutclient.ReasonRefused && r != nutclient.ReasonUnreachable {
		t.Errorf("closed port: %s (%v)", r, err)
	}
}
