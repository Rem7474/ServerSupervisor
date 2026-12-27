package inventory

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/serversupervisor/agent/internal/apt"
)

const (
	commandTimeout = 20 * time.Second
	commandOutput  = 4 << 20 // output kept of a command run in a container

	// Past this age, "no pending update" says nothing: the lists are too old.
	maxListsAge = 7 * 24 * time.Hour
)

// reading is what a section reader returns when it could read something.
type reading struct {
	details    Details
	components []Component
}

// notApplicable says the section makes no sense on this machine.
type notApplicable string

func (e notApplicable) Error() string { return string(e) }

// runner executes one of the fixed commands of this package.
type runner = apt.Runner

// run is the runner of the inventory's quick commands; the apt simulations have
// their own, longer bound.
func run(ctx context.Context, name string, args ...string) (string, error) {
	return apt.Exec(ctx, commandTimeout, name, args...)
}

// system reads the machine under root ("/" outside tests).
type system struct {
	root     string
	run      runner
	simulate runner // apt-get simulations
	now      func() time.Time
}

func (s system) path(p string) string { return filepath.Join(s.root, p) }

func (s system) exists(p string) bool {
	_, err := os.Stat(s.path(p))
	return err == nil
}

// inContainer reports whether the kernel is shared with a host: systemd writes
// the first file in LXC, Docker and Podman create the others.
func (s system) inContainer() bool {
	return s.exists("run/systemd/container") || s.exists(".dockerenv") || s.exists("run/.containerenv")
}

var dottedVersion = regexp.MustCompile(`^[0-9]+(\.[0-9]+)*$`)

func (s system) os(context.Context) (reading, error) {
	data, err := os.ReadFile(s.path("etc/os-release"))
	if err != nil {
		return reading{}, errors.New("/etc/os-release is unreadable")
	}
	kv := map[string]string{}
	for line := range strings.Lines(string(data)) {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			kv[k] = strings.Trim(v, `"'`)
		}
	}
	name := kv["NAME"]
	if name == "" {
		return reading{}, errors.New("/etc/os-release names no distribution")
	}
	// VERSION carries the point release VERSION_ID leaves out ("22.04.5 LTS").
	version := kv["VERSION_ID"]
	if first, _, _ := strings.Cut(kv["VERSION"], " "); version != "" && strings.HasPrefix(first, version) && dottedVersion.MatchString(first) {
		version = first
	}
	if kv["ID"] == "debian" {
		if b, err := os.ReadFile(s.path("etc/debian_version")); err == nil {
			if v := strings.TrimSpace(string(b)); dottedVersion.MatchString(v) {
				version = v
			}
		}
	}
	return reading{components: []Component{known("os", name, version, "/etc/os-release gives no version")}}, nil
}

func known(kind, name, version, reason string) Component {
	c := Component{Kind: kind, Name: name, Version: version}
	if version == "" {
		c.UnknownReason = reason
	}
	return c
}

func (s system) kernel(context.Context) (reading, error) {
	b, err := os.ReadFile(s.path("proc/sys/kernel/osrelease"))
	v := strings.TrimSpace(string(b))
	if err != nil || v == "" {
		return reading{}, errors.New("the running kernel version is unreadable")
	}
	return reading{
		details:    Details{SharedKernel: s.inContainer()},
		components: []Component{{Kind: "kernel", Name: "linux", Version: v}},
	}, nil
}

// rebootHooks are the tools that create reboot-required. Without one of them,
// its absence means nothing.
var rebootHooks = []string{
	"usr/share/update-notifier/notify-reboot-required",
	"etc/kernel/postinst.d/unattended-upgrades",
}

func (s system) reboot(context.Context) (reading, error) {
	required := s.exists("run/reboot-required") || s.exists("var/run/reboot-required")
	if !required {
		tracked := false
		for _, h := range rebootHooks {
			tracked = tracked || s.exists(h)
		}
		if !tracked {
			return reading{}, notApplicable("this system does not record pending restarts")
		}
	}
	d := Details{RebootRequired: &required}
	if required {
		b, err := os.ReadFile(s.path("run/reboot-required.pkgs"))
		if err != nil {
			b, _ = os.ReadFile(s.path("var/run/reboot-required.pkgs"))
		}
		seen := map[string]bool{}
		for _, p := range strings.Fields(string(b)) {
			if !seen[p] && len(p) <= maxValue && len(d.RebootPackages) < 200 {
				seen[p] = true
				d.RebootPackages = append(d.RebootPackages, p)
			}
		}
	}
	return reading{details: d}, nil
}

func (s system) packages(ctx context.Context) (reading, error) {
	out, err := s.run(ctx, "dpkg-query", "-W", "-f", `${db:Status-Abbrev}\t${Package}\t${Architecture}\t${Version}\n`)
	if errors.Is(err, exec.ErrNotFound) {
		return reading{}, notApplicable("this system does not use dpkg")
	}
	if err != nil {
		return reading{}, err
	}
	var comps []Component
	for line := range strings.Lines(out) {
		f := strings.Split(strings.TrimRight(line, "\n"), "\t")
		if len(f) != 4 {
			return reading{}, errors.New("dpkg-query output was not understood")
		}
		// Second letter: installed, as opposed to removed with its
		// configuration left ("c") or half installed.
		if len(f[0]) < 2 || f[0][1] != 'i' {
			continue
		}
		comps = append(comps, Component{Kind: "package", Name: f[1], Arch: f[2], Version: f[3]})
	}
	if len(comps) == 0 {
		return reading{}, errors.New("dpkg-query listed no package")
	}
	return reading{components: comps}, nil
}

// listsUpdatedAt returns when the package lists were last refreshed. The date of
// the list files themselves is the repository's, so it is of no use here.
func (s system) listsUpdatedAt() (time.Time, error) {
	files, _ := filepath.Glob(s.path("var/lib/apt/lists/*Release"))
	if len(files) == 0 {
		return time.Time{}, errors.New("the package lists were never downloaded")
	}
	security := false
	for _, f := range files {
		security = security || strings.Contains(strings.ToLower(filepath.Base(f)), "security")
	}
	if !security {
		return time.Time{}, errors.New("no security repository is configured")
	}
	var at time.Time
	for _, p := range []string{"var/lib/apt/periodic/update-success-stamp", "var/lib/apt/lists"} {
		if fi, err := os.Stat(s.path(p)); err == nil && fi.ModTime().After(at) {
			at = fi.ModTime()
		}
	}
	return at, nil
}

func (s system) securityUpdates(ctx context.Context) (reading, error) {
	if !s.exists("var/lib/apt") {
		return reading{}, notApplicable("this system does not use apt")
	}
	at, err := s.listsUpdatedAt()
	if err != nil {
		return reading{}, err
	}
	at = at.UTC().Truncate(time.Second)
	d := Details{ListsUpdatedAt: &at}
	if s.now().Sub(at) > maxListsAge {
		return reading{details: d}, fmt.Errorf("the package lists date from %s", at.Format(time.DateOnly))
	}
	found, err := apt.SecurityUpdates(ctx, s.simulate, s.root)
	if errors.Is(err, exec.ErrNotFound) {
		return reading{}, notApplicable("this system does not use apt")
	}
	if err != nil {
		return reading{details: d}, err
	}
	comps := make([]Component, 0, len(found))
	for _, p := range found {
		comps = append(comps, Component{Kind: "security_update", Name: p.Name, Arch: p.Arch, Version: p.Version, InstalledVersion: p.Installed})
	}
	return reading{details: d, components: comps}, nil
}

// reasonOf makes an error fit to be sent: one line, bounded, no control
// character.
func reasonOf(err error) string { return clean(err.Error(), maxValue) }

func clean(s string, limit int) string {
	b := []rune(string(bytes.ToValidUTF8([]byte(s), []byte("?"))))
	for i, r := range b {
		if r < 0x20 || (r >= 0x7f && r < 0xa0) {
			b[i] = ' '
		}
	}
	if len(b) > limit {
		b = b[:limit]
	}
	return strings.TrimSpace(string(b))
}
