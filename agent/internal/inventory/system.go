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

	"github.com/serversupervisor/agent/internal/boundedbuf"
)

const (
	commandTimeout = 20 * time.Second
	commandOutput  = 4 << 20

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
type runner func(ctx context.Context, name string, args ...string) (string, error)

func run(ctx context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	out := boundedbuf.New(commandOutput)
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	cmd.Stdout = out
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	switch {
	case ctx.Err() != nil:
		return "", fmt.Errorf("%s timed out", filepath.Base(name))
	case errors.Is(err, exec.ErrNotFound):
		return "", err
	case err != nil:
		return "", fmt.Errorf("%s failed: %w", filepath.Base(name), err)
	case out.Truncated():
		return "", fmt.Errorf("%s output is too large", filepath.Base(name))
	}
	return out.String(), nil
}

// system reads the machine under root ("/" outside tests).
type system struct {
	root string
	run  runner
	now  func() time.Time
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

// "Inst nginx [1.18.0-6] (1.18.0-7 Ubuntu:22.04/jammy-security [amd64])"; the
// installed version is absent for a package pulled in by an update.
var instLine = regexp.MustCompile(`^Inst (\S+)(?: \[([^\]]+)\])? \((\S+) (.*) \[([^\]]+)\]\)`)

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
	// Simulations: nothing is downloaded, installed or locked. The second one
	// looks at the security repository alone: once a newer version is out
	// elsewhere, the first one no longer says that a security fix is pending.
	comps, seen := []Component{}, map[string]bool{}
	for _, only := range [][]string{nil, {"-t", "/-security$/"}} {
		args := append([]string{"--simulate", "--ignore-hold", "-o", "Debug::NoLocking=1"}, only...)
		out, err := s.run(ctx, "apt-get", append(args, "dist-upgrade")...)
		if errors.Is(err, exec.ErrNotFound) {
			return reading{}, notApplicable("this system does not use apt")
		}
		if err != nil {
			return reading{details: d}, err
		}
		found, err := parseSecurityUpdates(out)
		if err != nil {
			return reading{details: d}, err
		}
		for _, c := range found {
			if k := c.Name + ":" + c.Arch; !seen[k] {
				seen[k] = true
				comps = append(comps, c)
			}
		}
	}
	return reading{details: d, components: comps}, nil
}

func parseSecurityUpdates(out string) ([]Component, error) {
	comps := []Component{}
	for line := range strings.Lines(out) {
		if !strings.HasPrefix(line, "Inst ") {
			continue
		}
		m := instLine.FindStringSubmatch(line)
		if m == nil {
			return nil, errors.New("apt-get output was not understood")
		}
		if !strings.Contains(strings.ToLower(m[4]), "security") {
			continue
		}
		name, _, _ := strings.Cut(m[1], ":") // "libc6:i386"
		comps = append(comps, Component{Kind: "security_update", Name: name, Arch: m[5], Version: m[3], InstalledVersion: m[2]})
	}
	return comps, nil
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
