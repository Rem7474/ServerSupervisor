package aptrepo

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	aptGet      = "/usr/bin/apt-get"
	readTimeout = 30 * time.Second
	maxRepos    = 200
)

// entry is one declaration of a repository in a source file.
type entry struct {
	File string
	// Pos is what apt calls the entry: a line number in a .list file, a
	// stanza number in a .sources one.
	Pos int
}

// repo is one (URI, suite) pair apt downloads from, however many entries
// declare it.
type repo struct {
	URI     string // without credentials nor trailing slash
	rawURI  string // as apt uses it
	Suite   string
	base    string // ".../dists/<suite>/", without credentials
	lists   string // path prefix of its release file under the lists directory
	Entries []entry
	Comps   []string
	Arches  []string
}

func (r repo) key() string { return r.URI + " " + r.Suite }

func (r repo) files() []string {
	var out []string
	for _, e := range r.Entries {
		if !slices.Contains(out, e.File) {
			out = append(out, e.File)
		}
	}
	slices.Sort(out)
	return out
}

var targetFormat = strings.Join([]string{
	"$(SOURCESENTRY)", "$(REPO_URI)", "$(RELEASE)", "$(BASE_URI)", "$(FILENAME)", "$(METAKEY)", "$(COMPONENT)", "$(ARCHITECTURE)",
}, "\t")

// read returns the repositories apt itself reads from its configuration,
// whether or not they were ever downloaded. No network, no lock.
func (t *Tracker) read(ctx context.Context) ([]repo, error) {
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	out, err := t.run(ctx, aptGet, "indextargets", "--no-release-info", "--format", targetFormat)
	if err != nil {
		return nil, err
	}
	return parseTargets(out)
}

func parseTargets(out string) ([]repo, error) {
	byKey := map[string]int{}
	var repos []repo
	for line := range strings.Lines(out) {
		f := strings.Split(strings.TrimRight(line, "\n"), "\t")
		if len(f) != 8 {
			return nil, errors.New("apt-get indextargets output was not understood")
		}
		colon := strings.LastIndex(f[0], ":")
		if colon < 0 {
			return nil, errors.New("apt-get indextargets gave no source entry")
		}
		pos, err := strconv.Atoi(f[0][colon+1:])
		if err != nil {
			return nil, errors.New("apt-get indextargets gave no source entry")
		}
		r := repo{
			URI:    strings.TrimRight(stripCredentials(f[1]), "/"),
			rawURI: f[1], Suite: f[2], base: stripCredentials(f[3]),
		}
		i, seen := byKey[r.key()]
		if !seen {
			if len(repos) >= maxRepos {
				return nil, errors.New("too many apt repositories")
			}
			i = len(repos)
			byKey[r.key()] = i
			repos = append(repos, r)
		}
		p := &repos[i]
		e := entry{File: f[0][:colon], Pos: pos}
		if !slices.Contains(p.Entries, e) {
			p.Entries = append(p.Entries, e)
		}
		// The index file is named after the release directory and its key.
		key := strings.ReplaceAll(strings.ReplaceAll(f[5], "_", "%5f"), "/", "_")
		if prefix, ok := strings.CutSuffix(f[4], key); ok && p.lists == "" {
			p.lists = prefix
		}
		// An unexpanded variable ("$(COMPONENT)") means the target has none.
		if c := f[6]; c != "" && !strings.HasPrefix(c, "$(") && !slices.Contains(p.Comps, c) {
			p.Comps = append(p.Comps, c)
		}
		if a := f[7]; a != "" && a != "all" && !strings.HasPrefix(a, "$(") && !slices.Contains(p.Arches, a) {
			p.Arches = append(p.Arches, a)
		}
	}
	return repos, nil
}
