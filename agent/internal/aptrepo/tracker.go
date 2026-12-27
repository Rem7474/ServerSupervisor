package aptrepo

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/serversupervisor/agent/internal/apt"
)

const (
	// Past this age, what a repository offers is no longer what is installed
	// against: the same bound as the inventory's.
	maxListsAge = 7 * 24 * time.Hour
	// refreshAfter is how long a reading is reused between apt operations.
	refreshAfter = time.Hour
	// probeTTL is how long an answer of a repository about a suite is kept.
	probeTTL    = 24 * time.Hour
	maxProblems = 50

	defaultStatePath = "/var/lib/serversupervisor/apt_repositories.json"
)

type observed struct {
	aptError
	At time.Time `json:"at"`
}

type probed struct {
	release
	at time.Time
}

// Tracker keeps what the last "apt-get update" said of each repository and the
// last reading of them.
type Tracker struct {
	root      string // "/" outside tests
	statePath string // "" keeps nothing on disk
	run       apt.Runner
	fetch     fetcher
	now       func() time.Time
	checkedAt func(string) (time.Time, bool)

	// work serialises the readings and the corrections.
	work   sync.Mutex
	probes map[string]probed // under work

	mu       sync.Mutex
	errors   map[string]observed // by repository key
	report   *Report
	reportAt time.Time
	reading  bool
	// changes counts invalidations, so that a reading started before one is
	// not taken for up to date.
	changes int
}

// New returns the tracker of this machine.
func New() *Tracker {
	t := &Tracker{
		root: "/", statePath: defaultStatePath, run: apt.Run, fetch: aptFetch, now: time.Now,
		checkedAt: checkedAt, probes: map[string]probed{}, errors: map[string]observed{},
	}
	t.load()
	return t
}

func (t *Tracker) etcApt() string { return filepath.Join(t.root, "etc/apt") }

func (t *Tracker) load() {
	data, err := os.ReadFile(t.statePath)
	if err != nil {
		return
	}
	m := map[string]observed{}
	if json.Unmarshal(data, &m) == nil {
		t.errors = m
	}
}

// save is best effort: without it the errors are read again at the next update.
func (t *Tracker) save() {
	if t.statePath == "" {
		return
	}
	data, err := json.Marshal(t.errors)
	if err != nil {
		return
	}
	tmp := t.statePath + ".tmp"
	err = os.MkdirAll(filepath.Dir(t.statePath), 0o700)
	if err == nil {
		err = os.WriteFile(tmp, data, 0o600)
	}
	if err == nil {
		err = os.Rename(tmp, t.statePath)
	}
	if err != nil {
		slog.Debug("apt repository state not saved", "err", err)
	}
}

// Observe records what an "apt-get update" printed. The output of one that
// never reached the repositories changes nothing.
func (t *Tracker) Observe(ctx context.Context, output string) {
	if t == nil || !updateRan(output) {
		return
	}
	repos, err := t.read(ctx)
	if err != nil {
		slog.Warn("failed to read the apt repositories", "err", err)
		return
	}
	now := t.now()
	m := map[string]observed{}
	for key, e := range parseUpdate(output, repos) {
		m[key] = observed{e, now}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.errors = m
	t.invalidate()
	t.save()
}

// Invalidate makes the next Report read the machine again.
func (t *Tracker) Invalidate() {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.invalidate()
}

func (t *Tracker) invalidate() {
	t.changes++
	t.reportAt = time.Time{}
}

// Report returns the last reading, nil before the first one, and starts a new
// one in the background when it is out of date: it may ask a repository about
// a suite, which the report loop must not wait for.
func (t *Tracker) Report() *Report {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.reading && t.now().Sub(t.reportAt) > refreshAfter {
		t.reading = true
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			if _, err := t.Refresh(ctx); err != nil {
				slog.Warn("failed to read the apt repositories", "err", err)
			}
		}()
	}
	return t.report
}

// Refresh reads the machine now.
func (t *Tracker) Refresh(ctx context.Context) (*Report, error) {
	t.work.Lock()
	defer t.work.Unlock()
	t.mu.Lock()
	changes := t.changes
	t.mu.Unlock()
	report, _, err := t.detect(ctx)
	t.mu.Lock()
	defer t.mu.Unlock()
	t.reading = false
	if changes == t.changes {
		t.reportAt = t.now()
	}
	if err != nil {
		return nil, err
	}
	t.report = report
	return report, nil
}

// detect reads the repositories and their problems, by identifier. The caller
// holds work.
func (t *Tracker) detect(ctx context.Context) (*Report, map[string]repo, error) {
	repos, err := t.read(ctx)
	if err != nil {
		return nil, nil, err
	}
	errs := t.currentErrors(repos)
	expected := machineCodename(t.root)
	report := &Report{Problems: []Problem{}}
	byID := map[string]repo{}
	for _, r := range repos {
		p, ok := t.problem(ctx, r, repos, errs, expected)
		if !ok || len(report.Problems) >= maxProblems {
			continue
		}
		p.ID = identify(p, r)
		report.Problems = append(report.Problems, p)
		byID[p.ID] = r
	}
	slices.SortFunc(report.Problems, func(a, b Problem) int {
		return strings.Compare(a.Repository+" "+a.Suite, b.Repository+" "+b.Suite)
	})
	return report, byID, nil
}

// currentErrors drops the errors of repositories no longer configured, and of
// those apt has fetched since: someone else updated them.
func (t *Tracker) currentErrors(repos []repo) map[string]aptError {
	t.mu.Lock()
	defer t.mu.Unlock()
	out, kept := map[string]aptError{}, map[string]observed{}
	for _, r := range repos {
		e, ok := t.errors[r.key()]
		if !ok {
			continue
		}
		if at, ok := t.releaseCheckedAt(r); ok && at.After(e.At) {
			continue
		}
		kept[r.key()], out[r.key()] = e, e.aptError
	}
	if len(kept) != len(t.errors) {
		t.errors = kept
		t.save()
	}
	return out
}

func (t *Tracker) releaseCheckedAt(r repo) (time.Time, bool) {
	if r.lists == "" {
		return time.Time{}, false
	}
	for _, name := range []string{"InRelease", "Release"} {
		if at, ok := t.checkedAt(r.lists + name); ok {
			return at, true
		}
	}
	return time.Time{}, false
}

func (t *Tracker) problem(ctx context.Context, r repo, all []repo, errs map[string]aptError, expected string) (Problem, bool) {
	p := Problem{
		Repository: sanitize(r.URI, maxField), Suite: sanitize(r.Suite, maxField), Files: r.files(),
	}
	at, fetched := t.releaseCheckedAt(r)
	if fetched {
		at = at.UTC().Truncate(time.Second)
		p.ListsUpdatedAt = &at
	}
	e, failed := errs[r.key()]
	p.Message = e.Message
	switch {
	case wrongSuite(r.Suite, expected):
		p.Kind, p.Expected = KindWrongSuite, expected
		t.suiteFix(ctx, &p, r, all, expected)
	case failed:
		p.Kind, p.Changes = e.Kind, e.Changes
		switch e.Kind {
		case KindReleaseInfo:
			if acceptable(e.Changes) {
				p.Fix = FixAcceptReleaseInfo
			}
		case KindNotFound:
			if res, ok := t.probeSuite(ctx, r, r.Suite); ok && res.absent {
				p.Fix = FixDisable
			}
		}
	case fetched && remote(r.URI) && t.now().Sub(at) > maxListsAge:
		p.Kind = KindStaleLists
	default:
		return p, false
	}
	if p.Fix != "" && !t.canEdit(r) {
		p.Fix, p.NewSuite = "", ""
	}
	return p, true
}

// suiteFix offers to move a repository to the machine's suite when it
// publishes it with the same components and architectures, and to disable it
// when it confirms it does not.
func (t *Tracker) suiteFix(ctx context.Context, p *Problem, r repo, all []repo, expected string) {
	_, pocket := splitSuite(r.Suite)
	suite := expected + pocket
	res, ok := t.probeSuite(ctx, r, suite)
	switch {
	case !ok:
	case res.absent:
		p.Fix = FixDisable
	case res.exists && res.serves(r.Comps, r.Arches):
		// Already declared for that suite: a second declaration would conflict.
		if slices.ContainsFunc(all, func(o repo) bool {
			return o.URI == r.URI && o.Suite == suite && slices.ContainsFunc(r.Comps, func(c string) bool { return slices.Contains(o.Comps, c) })
		}) {
			p.Fix = FixDisable
			return
		}
		p.Fix, p.NewSuite = FixReplaceSuite, suite
	}
}

// probeSuite asks once, then remembers; false when nothing could be concluded.
func (t *Tracker) probeSuite(ctx context.Context, r repo, suite string) (release, bool) {
	// A password written in the address would be readable in the process list
	// of the machine: such a repository is not asked, so nothing is offered.
	if stripCredentials(r.rawURI) != r.rawURI {
		return release{}, false
	}
	dir := releaseDir(r.rawURI, suite)
	if c, ok := t.probes[dir]; ok && t.now().Sub(c.at) < probeTTL {
		return c.release, true
	}
	res, err := probeRelease(ctx, t.fetch, dir)
	if err != nil {
		slog.Debug("apt repository not probed", "repository", r.URI, "suite", suite, "err", err)
		return release{}, false
	}
	t.probes[dir] = probed{res, t.now()}
	return res, true
}

var acceptedFields = []string{"Origin", "Label", "Version", "Codename", "Suite"}

func acceptable(changes []FieldChange) bool {
	for _, c := range changes {
		if !slices.Contains(acceptedFields, c.Field) {
			return false
		}
	}
	return len(changes) > 0
}

func remote(uri string) bool {
	scheme, _, _ := strings.Cut(uri, ":")
	return !slices.Contains([]string{"file", "cdrom", "copy"}, scheme)
}

// positions are the declarations of r in one file.
func positions(r repo, file string) []int {
	var out []int
	for _, e := range r.Entries {
		if e.File == file {
			out = append(out, e.Pos)
		}
	}
	return out
}

func (t *Tracker) canEdit(r repo) bool {
	for _, file := range r.files() {
		if !editable(t.etcApt(), file) {
			return false
		}
		content, err := os.ReadFile(file)
		if err != nil || checkEntries(file, string(content), positions(r, file), r) != nil {
			return false
		}
	}
	return len(r.Entries) > 0
}

// identify covers what a correction would change, so that a request made for
// an earlier state is refused.
func identify(p Problem, r repo) string {
	data, _ := json.Marshal([]any{p.Kind, r.URI, r.Suite, p.NewSuite, p.Fix, p.Changes, r.Entries})
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}
