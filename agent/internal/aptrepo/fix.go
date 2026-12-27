package aptrepo

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/serversupervisor/agent/internal/apt"
)

// Env is what a correction needs from its caller.
type Env struct {
	// Update runs "apt-get <options> update", streams it and returns what it
	// printed, whatever its exit code.
	Update func(options ...string) string
	// Log adds a line to the output of the command.
	Log func(string)
}

// ErrChanged refuses a request that no longer matches what is on the machine.
var ErrChanged = errors.New("the repository problem has changed since it was shown; nothing was modified")

// Fix applies the correction fix to the problem id. The request names both and
// nothing else: the problem is detected again here and everything written
// comes from that detection. Nothing is installed, upgraded or removed. The
// caller holds the apt lock.
func (t *Tracker) Fix(ctx context.Context, id, fix string, env Env) error {
	t.work.Lock()
	defer t.work.Unlock()
	defer t.Invalidate()

	output := env.Update()
	if !updateRan(output) {
		return errors.New("apt-get update could not run; nothing was modified")
	}
	t.Observe(ctx, output)
	clear(t.probes)
	report, repos, err := t.detect(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(report.Problems, func(p Problem) bool { return p.ID == id && p.Fix == fix && fix != "" })
	if i < 0 {
		return ErrChanged
	}
	p, r := report.Problems[i], repos[id]

	before, beforeErr := apt.Upgradable(ctx, t.run)
	switch fix {
	case FixAcceptReleaseInfo:
		err = t.acceptReleaseInfo(ctx, p, r, env)
	case FixReplaceSuite:
		err = t.editSources(ctx, r, p.NewSuite, env)
	case FixDisable:
		err = t.editSources(ctx, r, "", env)
	default:
		err = ErrChanged
	}
	if err != nil {
		return err
	}
	after, afterErr := apt.Upgradable(ctx, t.run)
	if beforeErr != nil || afterErr != nil {
		env.Log("The list of available updates could not be read.")
		return nil
	}
	env.Log(newUpdates(before, after))
	return nil
}

// acceptReleaseInfo updates this repository alone, from a temporary source
// directory, allowing the fields that were shown and no other.
func (t *Tracker) acceptReleaseInfo(ctx context.Context, p Problem, r repo, env Env) error {
	dir, err := os.MkdirTemp("", "ss-apt-source-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	for i, file := range r.files() {
		content, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		one, err := isolate(file, string(content), positions(r, file), r)
		if err != nil {
			return err
		}
		name := fmt.Sprintf("only-%d%s", i, filepath.Ext(file))
		if filepath.Ext(name) != ".sources" {
			name = fmt.Sprintf("only-%d.list", i)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(one), 0o600); err != nil {
			return err
		}
	}
	options := []string{
		"-o", "Dir::Etc::SourceList=/dev/null", "-o", "Dir::Etc::SourceParts=" + dir,
		// Keep the lists and caches of every other repository.
		"-o", "APT::Get::List-Cleanup=0", "-o", "Dir::Cache::pkgcache=", "-o", "Dir::Cache::srcpkgcache=",
	}
	for _, c := range p.Changes {
		options = append(options, "-o", "Acquire::AllowReleaseInfoChange::"+c.Field+"=true")
	}
	out := env.Update(options...)
	if e, failed := parseUpdate(out, []repo{r})[r.key()]; failed && !e.ComponentOnly || !updateRan(out) {
		return fmt.Errorf("the change was not accepted: %s", e.Message)
	}
	full := env.Update()
	t.Observe(ctx, full)
	if e, failed := parseUpdate(full, []repo{r})[r.key()]; failed && !e.ComponentOnly {
		return fmt.Errorf("the repository still fails: %s", e.Message)
	}
	return nil
}

type change struct {
	file     string
	old, new []byte
	info     os.FileInfo
}

// editSources rewrites the declarations of r, checks the result with apt and
// puts the files back if the repository still fails or another one started to.
// A component the repository already lacked is not a failure of the change.
func (t *Tracker) editSources(ctx context.Context, r repo, newSuite string, env Env) error {
	failing := map[string]bool{}
	t.mu.Lock()
	for key := range t.errors {
		failing[key] = true
	}
	lacked := t.errors[r.key()].Missing
	t.mu.Unlock()

	var changes []change
	for _, file := range r.files() {
		if !editable(t.etcApt(), file) {
			return errNotEditable
		}
		info, err := os.Lstat(file)
		if err != nil {
			return err
		}
		old, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		updated, err := rewrite(file, string(old), positions(r, file), r, newSuite)
		if err != nil {
			return err
		}
		changes = append(changes, change{file, old, []byte(updated), info})
	}
	for _, c := range changes {
		if err := t.backup(c); err != nil {
			return fmt.Errorf("no copy of %s could be kept, nothing was modified: %w", c.file, err)
		}
	}

	restore := func(written []change, cause error) error {
		for _, c := range written {
			if err := writeAtomic(c.file, c.old, c.info); err != nil {
				return fmt.Errorf("%w; %s could not be restored: %v", cause, c.file, err)
			}
		}
		t.Observe(ctx, env.Update())
		return fmt.Errorf("%w; the previous configuration is restored", cause)
	}
	for i, c := range changes {
		if err := writeAtomic(c.file, c.new, c.info); err != nil {
			return restore(changes[:i], err)
		}
		env.Log("Updated " + c.file)
	}

	repos, err := t.read(ctx)
	if err != nil {
		return restore(changes, errors.New("apt no longer reads its sources"))
	}
	output := env.Update()
	if !updateRan(output) {
		return restore(changes, errors.New("apt-get update could not check the change"))
	}
	now := parseUpdate(output, repos)
	for key, e := range now {
		corrected := newSuite != "" && key == r.URI+" "+newSuite
		if corrected && e.ComponentOnly &&
			!slices.ContainsFunc(e.Missing, func(c string) bool { return !slices.Contains(lacked, c) }) {
			continue
		}
		if corrected || !failing[key] {
			return restore(changes, fmt.Errorf("apt reports: %s", e.Message))
		}
	}
	t.Observe(ctx, output)
	return nil
}

// backup keeps a copy of a source file beside the agent's state, out of the
// directories apt reads.
func (t *Tracker) backup(c change) error {
	if t.statePath == "" {
		return nil
	}
	dir := filepath.Join(filepath.Dir(t.statePath), "apt-backup")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	name := strings.ReplaceAll(strings.TrimPrefix(c.file, "/"), "/", "_")
	return os.WriteFile(filepath.Join(dir, name), c.old, 0o600)
}

// writeAtomic replaces file, keeping its mode and owner. The temporary name
// has no extension apt reads.
func writeAtomic(file string, content []byte, info os.FileInfo) (err error) {
	f, err := os.CreateTemp(filepath.Dir(file), ".ss-*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		_ = f.Close()
		if err != nil {
			_ = os.Remove(f.Name())
		}
	}()
	if _, err = f.Write(content); err != nil {
		return err
	}
	if err = f.Chmod(info.Mode().Perm()); err != nil {
		return err
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		if err = f.Chown(int(st.Uid), int(st.Gid)); err != nil {
			return err
		}
	}
	if err = f.Sync(); err != nil {
		return err
	}
	// Renaming over a link replaces the link, never what it points to.
	return os.Rename(f.Name(), file)
}

// newUpdates lists what became available, and says which of it changes major
// version.
func newUpdates(before, after []apt.Package) string {
	known := map[string]bool{}
	for _, p := range before {
		known[p.Ref+" "+p.Version] = true
	}
	var lines []string
	for _, p := range after {
		if known[p.Ref+" "+p.Version] {
			continue
		}
		line := "  " + p.Ref + " " + p.Version
		if p.Installed != "" {
			line = "  " + p.Ref + " " + p.Installed + " -> " + p.Version
			if major(p.Installed) != major(p.Version) {
				line += "  (MAJOR VERSION CHANGE)"
			}
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return "No new update is available. Nothing was installed."
	}
	return "Updates now available (nothing was installed):\n" + strings.Join(lines, "\n")
}

// major is the epoch and first number of a Debian version.
func major(version string) string {
	epoch, rest, ok := strings.Cut(version, ":")
	if !ok {
		epoch, rest = "0", version
	}
	end := strings.IndexFunc(rest, func(c rune) bool { return c < '0' || c > '9' })
	if end >= 0 {
		rest = rest[:end]
	}
	return epoch + ":" + rest
}
