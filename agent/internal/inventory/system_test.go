package inventory

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

func fakeSystem(t *testing.T, files map[string]string, r runner) system {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return system{root: root, run: r, simulate: r, now: func() time.Time { return now }}
}

func output(s string) runner {
	return func(context.Context, string, ...string) (string, error) { return s, nil }
}

func missing(context.Context, string, ...string) (string, error) { return "", exec.ErrNotFound }

func isNA(err error) bool { return errors.As(err, new(notApplicable)) }

func TestOS(t *testing.T) {
	cases := map[string]struct {
		files map[string]string
		want  string
	}{
		"ubuntu point release": {map[string]string{"etc/os-release": "NAME=\"Ubuntu\"\nVERSION_ID=\"22.04\"\nVERSION=\"22.04.5 LTS (Jammy Jellyfish)\"\nID=ubuntu\n"}, "Ubuntu 22.04.5"},
		"debian point release": {map[string]string{"etc/os-release": "NAME=\"Debian GNU/Linux\"\nVERSION_ID=\"12\"\nVERSION=\"12 (bookworm)\"\nID=debian\n", "etc/debian_version": "12.8\n"}, "Debian GNU/Linux 12.8"},
		"debian testing":       {map[string]string{"etc/os-release": "NAME=\"Debian GNU/Linux\"\nID=debian\n", "etc/debian_version": "trixie/sid\n"}, "Debian GNU/Linux "},
	}
	for name, c := range cases {
		r, err := fakeSystem(t, c.files, nil).os(context.Background())
		if err != nil || r.components[0].Name+" "+r.components[0].Version != c.want {
			t.Errorf("%s: %+v %v", name, r.components, err)
		}
	}
	if _, err := fakeSystem(t, nil, nil).os(context.Background()); err == nil || isNA(err) {
		t.Errorf("missing os-release must be unknown, got %v", err)
	}
}

func TestReboot_AbsenceMeansNothingWithoutATracker(t *testing.T) {
	ctx := context.Background()
	if _, err := fakeSystem(t, nil, nil).reboot(ctx); !isNA(err) {
		t.Errorf("no tracker: %v", err)
	}
	r, err := fakeSystem(t, map[string]string{rebootHooks[0]: ""}, nil).reboot(ctx)
	if err != nil || r.details.RebootRequired == nil || *r.details.RebootRequired {
		t.Errorf("tracker, no file: %+v %v", r, err)
	}
	r, err = fakeSystem(t, map[string]string{"run/reboot-required": "", "run/reboot-required.pkgs": "linux-base\nlibc6\nlibc6\n"}, nil).reboot(ctx)
	if err != nil || !*r.details.RebootRequired || strings.Join(r.details.RebootPackages, ",") != "linux-base,libc6" {
		t.Errorf("required: %+v %v", r.details, err)
	}
}

func TestPackages(t *testing.T) {
	ctx := context.Background()
	r, err := fakeSystem(t, nil, output("ii \tnginx\tamd64\t1.24.0-2ubuntu7\nrc \told\tamd64\t1.0\nhi \theld\tall\t2:3.1~rc1+dfsg-1\n")).packages(ctx)
	if err != nil || len(r.components) != 2 || r.components[0].Version != "1.24.0-2ubuntu7" || r.components[1].Name != "held" {
		t.Errorf("got %+v %v", r.components, err)
	}
	if _, err := fakeSystem(t, nil, missing).packages(ctx); !isNA(err) {
		t.Errorf("no dpkg: %v", err)
	}
	if _, err := fakeSystem(t, nil, output("")).packages(ctx); err == nil || isNA(err) {
		t.Errorf("an empty list is a failure, not zero packages: %v", err)
	}
}

const simulated = `Reading package lists...
Inst libssl3 [3.0.2-0ubuntu1.18] (3.0.2-0ubuntu1.19 Ubuntu:22.04/jammy-updates, Ubuntu:22.04/jammy-security [amd64])
Inst vim [2:8.2-1] (2:8.2-2 Ubuntu:22.04/jammy-updates [amd64])
Inst linux-image-6 (6.1.2-1 Debian-Security:12/stable-security [amd64]) []
Conf libssl3 (3.0.2-0ubuntu1.19 Ubuntu:22.04/jammy-security [amd64])
`

func TestSecurityUpdates(t *testing.T) {
	ctx := context.Background()
	const list = "var/lib/apt/lists/security.ubuntu.com_ubuntu_dists_jammy-security_InRelease"
	const stamp = "var/lib/apt/periodic/update-success-stamp"
	aged := func(s system, age time.Duration) system {
		for _, p := range []string{stamp, "var/lib/apt/lists"} {
			if err := os.Chtimes(s.path(p), now.Add(-age), now.Add(-age)); err != nil {
				t.Fatal(err)
			}
		}
		return s
	}
	files := map[string]string{list: "", stamp: ""}

	r, err := aged(fakeSystem(t, files, output(simulated)), time.Hour).securityUpdates(ctx)
	if err != nil || len(r.components) != 2 {
		t.Fatalf("got %+v %v", r.components, err)
	}
	if c := r.components[0]; c.Name != "libssl3" || c.Version != "3.0.2-0ubuntu1.19" || c.InstalledVersion != "3.0.2-0ubuntu1.18" || c.Arch != "amd64" {
		t.Errorf("first update: %+v", c)
	}
	if !r.details.ListsUpdatedAt.Equal(now.Add(-time.Hour)) {
		t.Errorf("lists date: %v", r.details.ListsUpdatedAt)
	}

	// A fix overtaken by a newer version elsewhere is still pending.
	overtaken := func(_ context.Context, _ string, args ...string) (string, error) {
		if strings.Contains(strings.Join(args, " "), "-t /-security$/") {
			return "Inst curl [1] (2 Ubuntu:22.04/jammy-security [amd64])\n", nil
		}
		return "Inst curl [1] (3 Ubuntu:22.04/jammy-updates [amd64])\n", nil
	}
	if r, err := aged(fakeSystem(t, files, overtaken), time.Hour).securityUpdates(ctx); err != nil || len(r.components) != 1 || r.components[0].Version != "2" {
		t.Errorf("overtaken fix: %+v %v", r.components, err)
	}

	// "Nothing pending" may only be said from recent lists that cover security.
	for name, s := range map[string]system{
		"old lists":      aged(fakeSystem(t, files, output("")), 8*24*time.Hour),
		"no lists":       fakeSystem(t, map[string]string{stamp: ""}, output("")),
		"no security":    fakeSystem(t, map[string]string{"var/lib/apt/lists/archive_dists_jammy_InRelease": ""}, output("")),
		"unparsed lines": aged(fakeSystem(t, files, output("Inst broken\n")), time.Hour),
	} {
		if _, err := s.securityUpdates(ctx); err == nil || isNA(err) {
			t.Errorf("%s: must be unknown, got %v", name, err)
		}
	}
}

func TestRun_BoundsTimeAndOutput(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, err := run(ctx, "sleep", "30"); err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Errorf("sleep: %v", err)
	}
	if _, err := run(context.Background(), "head", "-c", "5000000", "/dev/zero"); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("large output: %v", err)
	}
	t.Setenv("SECRET_TOKEN", "leaked")
	if out, err := run(context.Background(), "env"); err != nil || strings.Contains(out, "leaked") {
		t.Errorf("the agent's environment reached the command: %q %v", out, err)
	}
}

func TestCollect_OneFailureLeavesTheRest(t *testing.T) {
	list := []section{
		{"os", "a", func(context.Context) (reading, error) {
			return reading{components: []Component{{Kind: "os", Name: "x", Version: "1"}, {Kind: "os", Name: "x", Version: "1"}}}, nil
		}},
		{"packages", "b", func(context.Context) (reading, error) { return reading{}, errors.New("boom\x1b[2J") }},
		{"docker", "c", func(context.Context) (reading, error) { return reading{}, notApplicable("none") }},
		{"apps", "d", func(context.Context) (reading, error) {
			return reading{components: []Component{{Kind: "app", Name: strings.Repeat("x", 300), Version: "1"}}}, nil
		}},
	}
	r := collect(context.Background(), "v", list, func() time.Time { return now })
	want := []string{statusOK, statusUnknown, statusNotApplicable, statusUnknown}
	for i, s := range r.Sections {
		if s.Status != want[i] {
			t.Errorf("%s: %s, want %s", s.Name, s.Status, want[i])
		}
	}
	if len(r.Sections[0].Components) != 1 {
		t.Error("a duplicate would make the server refuse the whole report")
	}
	if strings.Contains(r.Sections[1].Reason, "\x1b") {
		t.Error("control character kept in a reason")
	}
}
