package collector

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/serversupervisor/agent/internal/apt"
)

// A cancelled ctx makes CollectAPT return promptly, with no status to report.
func TestCollectAPT_RespectsCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	done := make(chan struct{})
	var status *AptStatus
	var err error
	go func() {
		status, err = CollectAPT(ctx, true)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("CollectAPT did not return promptly for an already-cancelled context")
	}
	if err == nil || status != nil {
		t.Fatalf("got %+v %v, want an error and no status", status, err)
	}
}

// simulations replaces the apt simulations for one test.
func simulations(t *testing.T, r apt.Runner) {
	t.Helper()
	if _, err := exec.LookPath("apt-get"); err != nil {
		t.Skip("apt-get not available on this platform")
	}
	previous := runSimulation
	runSimulation = r
	t.Cleanup(func() { runSimulation = previous })
}

func TestCollectAPT_FailedSimulationIsNotZero(t *testing.T) {
	for name, r := range map[string]apt.Runner{
		"pending times out": func(context.Context, string, ...string) (string, error) {
			return "", apt.TimeoutError("apt-get timed out")
		},
		"security fails after pending": func(_ context.Context, _ string, args ...string) (string, error) {
			if strings.Contains(strings.Join(args, " "), "dist-upgrade") {
				return "", errors.New("apt-get failed: exit status 100")
			}
			return "Inst curl [1] (2 Ubuntu:22.04/jammy-updates [amd64])\n", nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			simulations(t, r)
			if status, err := CollectAPT(context.Background(), false); err == nil || status != nil {
				t.Errorf("CollectAPT = %+v %v", status, err)
			}
		})
	}
	simulations(t, func(context.Context, string, ...string) (string, error) { return "", errors.New("boom") })
	if status, err := CollectAPTFast(context.Background()); err == nil || status != nil {
		t.Errorf("CollectAPTFast = %+v %v", status, err)
	}
}

// Security fixes can concern packages "upgrade" leaves aside.
func TestCollectAPT_CountsPendingAndSecurityApart(t *testing.T) {
	simulations(t, func(_ context.Context, _ string, args ...string) (string, error) {
		if strings.Contains(strings.Join(args, " "), "dist-upgrade") {
			return "Inst curl [1] (2 Ubuntu:22.04/jammy-security [amd64])\n" +
				"Inst linux-image-new (6 Ubuntu:22.04/jammy-security [amd64])\n", nil
		}
		return "Inst curl [1] (2 Ubuntu:22.04/jammy-security [amd64])\nInst vim:i386 [1] (2 Ubuntu:22.04/jammy-updates [i386])\n", nil
	})
	status, err := CollectAPT(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	if status.PendingPackages != 2 || status.SecurityUpdates != 2 || status.PackageList != `["curl","vim:i386"]` {
		t.Errorf("got %+v", status)
	}
}

func TestUpdateAsksForTheUpgradableSummary(t *testing.T) {
	cmd, err := newAptGetCmd("update")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(cmd.Args, " "); got != "/usr/bin/apt-get -o APT::Cmd::Show-Update-Stats=1 update" {
		t.Errorf("got %q", got)
	}
}

// CollectAPTFast must return quickly and never populate SecurityUpdates/CVEList
// (those are the slower CollectAPT(true)'s job) — it's called synchronously on
// the command-completion hot path (handler_apt.go), so it must stay cheap.
func TestCollectAPTFast(t *testing.T) {
	done := make(chan struct{})
	var status *AptStatus
	var err error
	go func() {
		status, err = CollectAPTFast(context.Background())
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(35 * time.Second):
		t.Fatal("CollectAPTFast did not return within its bounded budget")
	}

	if err != nil {
		if strings.Contains(err.Error(), "apt-get not found in PATH") || strings.Contains(err.Error(), "executable file not found") {
			t.Skip("apt-get not found on this system")
		}
		t.Fatalf("unexpected error: %v", err)
	}
	if status == nil {
		t.Fatal("expected a non-nil status")
	}
	if status.SecurityUpdates != 0 {
		t.Errorf("expected SecurityUpdates to stay 0 (no per-package lookups), got %d", status.SecurityUpdates)
	}
	if status.CVEList != "[]" {
		t.Errorf("expected CVEList to stay empty, got %q", status.CVEList)
	}
	if status.PackageList == "" {
		t.Error("expected PackageList to always be set (even to \"[]\"), got empty string")
	}
}
