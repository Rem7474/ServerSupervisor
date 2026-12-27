package apt

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// recorder answers every simulation with out and keeps the arguments.
func recorder(out string, calls *[]string) Runner {
	return func(_ context.Context, name string, args ...string) (string, error) {
		*calls = append(*calls, name+" "+strings.Join(args, " "))
		return out, nil
	}
}

func rootWith(t *testing.T, lists ...string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "var/lib/apt/lists")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, l := range lists {
		if err := os.WriteFile(filepath.Join(dir, l), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestPending(t *testing.T) {
	var calls []string
	got, err := Pending(context.Background(), recorder(
		"Reading package lists...\nInst libc6:i386 [2.35-1] (2.35-2 Ubuntu:22.04/jammy-updates [i386]) []\nInst new-dep (1.0 Ubuntu:22.04/jammy [all])\nConf libc6:i386 (2.35-2)\n", &calls))
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v %v", got, err)
	}
	if p := got[0]; p.Ref != "libc6:i386" || p.Name != "libc6" || p.Installed != "2.35-1" || p.Version != "2.35-2" || p.Arch != "i386" {
		t.Errorf("first: %+v", p)
	}
	if !slices.Equal(calls, []string{"apt-get --simulate -o Debug::NoLocking=1 upgrade"}) {
		t.Errorf("calls: %q", calls)
	}
}

func TestSimulationNotUnderstoodIsAnError(t *testing.T) {
	var calls []string
	if got, err := Pending(context.Background(), recorder("Inst broken\n", &calls)); err == nil {
		t.Errorf("got %+v", got)
	}
}

func TestSecurityUpdatesPasses(t *testing.T) {
	const line = "Inst curl [1] (2 Ubuntu:22.04/jammy-security [amd64])\n"
	for name, c := range map[string]struct {
		lists []string
		want  []string
	}{
		"security suite": {
			[]string{"archive_ubuntu_dists_jammy-security_InRelease"},
			[]string{
				"apt-get --simulate -o Debug::NoLocking=1 --ignore-hold dist-upgrade",
				"apt-get --simulate -o Debug::NoLocking=1 --ignore-hold -t /-security$/ dist-upgrade",
			},
		},
		// apt refuses "-t" on a release it does not have.
		"no security suite": {
			[]string{"raspbian_dists_bookworm_InRelease"},
			[]string{"apt-get --simulate -o Debug::NoLocking=1 --ignore-hold dist-upgrade"},
		},
	} {
		var calls []string
		got, err := SecurityUpdates(context.Background(), recorder(line, &calls), rootWith(t, c.lists...))
		if err != nil || len(got) != 1 || !slices.Equal(calls, c.want) {
			t.Errorf("%s: %+v %v %q", name, got, err, calls)
		}
	}
}

func TestExecTimeoutIsRecognisable(t *testing.T) {
	_, err := Exec(context.Background(), 100*time.Millisecond, "sleep", "30")
	if !errors.Is(err, ErrTimeout) || err.Error() != "sleep timed out" {
		t.Errorf("got %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Exec(ctx, time.Minute, "sleep", "30"); err == nil || errors.Is(err, ErrTimeout) {
		t.Errorf("a cancellation is not a timeout: %v", err)
	}
}
