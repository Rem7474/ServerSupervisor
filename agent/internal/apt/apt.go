// Package apt is the agent's single reading of what apt would do: the pending
// packages and the pending security updates, both by simulation. Nothing is
// downloaded, installed or locked.
package apt

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/serversupervisor/agent/internal/boundedbuf"
)

const (
	// SimulationTimeout bounds each apt-get simulation: resolving the upgrade
	// takes long on a slow disk, the more so when a whole fleet restarts.
	SimulationTimeout = 90 * time.Second

	maxOutput = 4 << 20
)

// ErrTimeout matches, with errors.Is, a reading that ran out of time.
var ErrTimeout = errors.New("timed out")

// TimeoutError is a reading that ran out of time, under its own message.
type TimeoutError string

func (e TimeoutError) Error() string { return string(e) }

// Is makes errors.Is(err, ErrTimeout) true.
func (e TimeoutError) Is(target error) bool { return target == ErrTimeout }

// Runner executes one fixed read-only command and returns its standard output.
type Runner func(ctx context.Context, name string, args ...string) (string, error)

// Run is the Runner of the simulations.
func Run(ctx context.Context, name string, args ...string) (string, error) {
	return Exec(ctx, SimulationTimeout, name, args...)
}

// Exec runs a command for at most timeout, in the C locale with a minimal
// environment. An output past the limit is an error, never a partial answer.
func Exec(ctx context.Context, timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out := boundedbuf.New(maxOutput)
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	cmd.Stdout = out
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	base := filepath.Base(name)
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return "", TimeoutError(base + " timed out")
	case ctx.Err() != nil:
		return "", fmt.Errorf("%s interrupted: %w", base, ctx.Err())
	case errors.Is(err, exec.ErrNotFound):
		return "", err
	case err != nil:
		return "", fmt.Errorf("%s failed: %w", base, err)
	case out.Truncated():
		return "", fmt.Errorf("%s output is too large", base)
	}
	return out.String(), nil
}

// Package is one package a simulation would install or upgrade.
type Package struct {
	// Ref is the name as apt writes it, with ":arch" for a foreign one.
	Ref  string
	Name string
	Arch string
	// Version is the one it would bring; Installed is empty for a new package.
	Version   string
	Installed string
	security  bool
}

// "Inst nginx [1.18.0-6] (1.18.0-7 Ubuntu:22.04/jammy-security [amd64])"; the
// installed version is absent for a package pulled in by an update.
var instLine = regexp.MustCompile(`^Inst (\S+)(?: \[([^\]]+)\])? \((\S+) (.*) \[([^\]]+)\]\)`)

func simulate(ctx context.Context, run Runner, args ...string) ([]Package, error) {
	out, err := run(ctx, "apt-get", append([]string{"--simulate", "-o", "Debug::NoLocking=1"}, args...)...)
	if err != nil {
		return nil, err
	}
	pkgs := []Package{}
	for line := range strings.Lines(out) {
		if !strings.HasPrefix(line, "Inst ") {
			continue
		}
		m := instLine.FindStringSubmatch(line)
		if m == nil {
			return nil, errors.New("apt-get output was not understood")
		}
		name, _, _ := strings.Cut(m[1], ":") // "libc6:i386"
		pkgs = append(pkgs, Package{
			Ref: m[1], Name: name, Arch: m[5], Version: m[3], Installed: m[2],
			security: strings.Contains(strings.ToLower(m[4]), "security"),
		})
	}
	return pkgs, nil
}

// Pending returns the packages "apt-get upgrade" would install.
func Pending(ctx context.Context, run Runner) ([]Package, error) {
	return simulate(ctx, run, "upgrade")
}

// Upgradable returns everything a "dist-upgrade" would install.
func Upgradable(ctx context.Context, run Runner) ([]Package, error) {
	return simulate(ctx, run, "dist-upgrade")
}

// SecurityUpdates returns the pending updates coming from a security
// repository, which may include packages "upgrade" leaves aside. root is "/"
// outside tests.
func SecurityUpdates(ctx context.Context, run Runner, root string) ([]Package, error) {
	// The second pass looks at the security suites alone: once a newer version
	// is out elsewhere, the first one no longer says that a security fix is
	// pending. apt refuses it on a machine that has no such suite.
	passes := [][]string{{"--ignore-hold", "dist-upgrade"}}
	if hasSecuritySuite(root) {
		passes = append(passes, []string{"--ignore-hold", "-t", "/-security$/", "dist-upgrade"})
	}
	found, seen := []Package{}, map[string]bool{}
	for _, args := range passes {
		pkgs, err := simulate(ctx, run, args...)
		if err != nil {
			return nil, err
		}
		for _, p := range pkgs {
			if k := p.Name + ":" + p.Arch; p.security && !seen[k] {
				seen[k] = true
				found = append(found, p)
			}
		}
	}
	return found, nil
}

// hasSecuritySuite reports whether the downloaded lists include a suite whose
// name ends in "-security".
func hasSecuritySuite(root string) bool {
	for _, pattern := range []string{"*-security_InRelease", "*-security_Release"} {
		if m, _ := filepath.Glob(filepath.Join(root, "var/lib/apt/lists", pattern)); len(m) > 0 {
			return true
		}
	}
	return false
}
