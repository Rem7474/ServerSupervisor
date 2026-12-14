package logdetect_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/logstore"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/services/logdetect"
	"github.com/serversupervisor/server/internal/testutil"
)

func TestMetricKey(t *testing.T) {
	for metric, want := range map[string]string{"log_detection:ssh_root_login": "ssh_root_login"} {
		if got, ok := logdetect.MetricKey(metric); !ok || got != want {
			t.Errorf("%s -> %q,%v", metric, got, ok)
		}
	}
	for _, bad := range []string{"cpu", "log_detection:", "log_detection:Bad Key", "log_detection:a;b"} {
		if _, ok := logdetect.MetricKey(bad); ok {
			t.Errorf("%q must not be a detection metric", bad)
		}
	}
}

// The built-in rules seeded by migration 108 are run against real sshd, sudo
// and systemd journal lines: each must count its positive lines and ignore the
// near-misses, per host.
func TestBuiltinRulesGoldenLines(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	vl := logstore.New(testutil.NewVictoriaLogs(t))
	ctx := context.Background()
	for _, id := range []string{"h1", "h2"} {
		if err := db.RegisterHost(ctx, &models.Host{ID: id, Name: id, Hostname: id, Status: "online"}); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC()
	line := func(host, ident, unit, msg string) string {
		return fmt.Sprintf(`{"_time":%q,"_msg":%q,"host_id":%q,"ident":%q,"unit":%q}`, now.Format(time.RFC3339), msg, host, ident, unit)
	}
	lines := []string{
		line("h1", "sshd", "ssh.service", "Accepted publickey for root from 203.0.113.9 port 51234 ssh2: ED25519 SHA256:abc"),
		line("h1", "sshd", "ssh.service", "Accepted publickey for alice from 203.0.113.9 port 51235 ssh2"),
		line("h1", "sshd", "ssh.service", "Failed password for root from 198.51.100.7 port 4000 ssh2"),
		line("h1", "sshd", "ssh.service", "Failed password for invalid user admin from 198.51.100.7 port 4001 ssh2"),
		line("h2", "sshd", "ssh.service", "Invalid user test from 198.51.100.8 port 22"),
		line("h2", "sshd", "ssh.service", "Connection closed by 198.51.100.8 port 22 [preauth]"),
		line("h1", "sudo", "sudo", "bob : 3 incorrect password attempts ; TTY=pts/0 ; PWD=/home/bob ; USER=root ; COMMAND=/bin/ls"),
		line("h1", "sudo", "sudo", "mallory : user NOT in sudoers ; TTY=pts/1 ; PWD=/tmp ; USER=root ; COMMAND=/bin/id"),
		line("h2", "sudo", "sudo", "alice : TTY=pts/0 ; PWD=/home/alice ; USER=root ; COMMAND=/usr/bin/apt update"),
		line("h2", "systemd", "serversupervisor-agent.service", "Started ServerSupervisor Agent."),
		line("h2", "systemd", "nginx.service", "Started A high performance web server."),
	}
	if err := vl.Insert(ctx, []byte(strings.Join(lines, "\n")+"\n")); err != nil {
		t.Fatal(err)
	}

	svc := logdetect.NewService(db, vl)
	want := map[string]map[string]int64{
		"ssh_root_login":    {"h1": 1},
		"ssh_failure_burst": {"h1": 2, "h2": 1},
		"sudo_denied":       {"h1": 2},
		"agent_restart":     {"h2": 1},
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		svc.EvaluateAll(ctx)
		ok := true
		for key, hosts := range want {
			for _, host := range []string{"h1", "h2"} {
				n, evaluated, err := db.LogDetectionCount(ctx, key, host)
				if err != nil || !evaluated || n != hosts[host] {
					ok = false
				}
			}
		}
		if ok {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("counts never matched %v", want)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func TestUnevaluatedRuleIsUnknown(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	if err := db.RegisterHost(context.Background(), &models.Host{ID: "h1", Name: "h1", Hostname: "h1", Status: "online"}); err != nil {
		t.Fatal(err)
	}
	if _, evaluated, err := db.LogDetectionCount(context.Background(), "ssh_root_login", "h1"); err != nil || evaluated {
		t.Fatalf("evaluated=%v err=%v: a never-run rule must not read as zero hits", evaluated, err)
	}
}

func TestCRUDRules(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	svc := logdetect.NewService(db, nil)
	ctx := context.Background()

	custom := models.LogDetectionRule{Key: "oom", Name: "OOM", Query: `"Out of memory"`, WindowSeconds: 600, Enabled: true}
	if _, err := svc.Create(ctx, custom); err != nil {
		t.Fatal(err)
	}
	var ae *apperr.Error
	if _, err := svc.Create(ctx, custom); !errors.As(err, &ae) || ae.Code != "conflict" {
		t.Fatalf("duplicate key: %v", err)
	}
	bad := custom
	bad.Key, bad.WindowSeconds = "short", 10
	if _, err := svc.Create(ctx, bad); err == nil {
		t.Fatal("a 10 s window must be rejected")
	}
	custom.Enabled = false
	if r, err := svc.Update(ctx, custom); err != nil || r.Enabled {
		t.Fatalf("update: %+v %v", r, err)
	}
	if err := svc.Delete(ctx, "ssh_root_login"); err == nil {
		t.Fatal("a built-in rule must not be deletable")
	}
	if err := svc.Delete(ctx, "oom"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, "oom"); err == nil {
		t.Fatal("deleting a missing rule must fail")
	}
}
