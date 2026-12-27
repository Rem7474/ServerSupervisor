package aptrepo

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const maxSourceFile = 1 << 20

var errNotEditable = errors.New("the source file cannot be changed automatically")

// editable reports that file is a source list apt reads under etcApt: a
// regular file, not a link, whose directory does not lead anywhere else.
func editable(etcApt, file string) bool {
	if file != filepath.Clean(file) {
		return false
	}
	dir, name := filepath.Dir(file), filepath.Base(file)
	parts := filepath.Join(etcApt, "sources.list.d")
	want := ""
	switch {
	case dir == etcApt && name == "sources.list":
	case dir == parts && (filepath.Ext(name) == ".list" || filepath.Ext(name) == ".sources"):
		want = "sources.list.d"
	default:
		return false
	}
	real, err := filepath.EvalSymlinks(etcApt)
	if err != nil {
		return false
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil || realDir != filepath.Join(real, want) {
		return false
	}
	fi, err := os.Lstat(file)
	return err == nil && fi.Mode().IsRegular() && fi.Size() <= maxSourceFile
}

// --- .list ------------------------------------------------------------------

var listLine = regexp.MustCompile(`^[ \t]*(deb|deb-src)[ \t]+(?:\[[^\]]*\][ \t]*)?([^ \t#\["']+)[ \t]+([^ \t#\r\n"']+)`)

// listEntry checks that line n declares the repository and returns the byte
// range of its suite.
func listEntry(lines []string, n int, r repo) (from, to int, err error) {
	if n < 1 || n > len(lines) {
		return 0, 0, errNotEditable
	}
	m := listLine.FindStringSubmatchIndex(lines[n-1])
	if m == nil {
		return 0, 0, errNotEditable
	}
	uri, suite := lines[n-1][m[4]:m[5]], lines[n-1][m[6]:m[7]]
	if !sameURI(uri, r.URI) || suite != r.Suite {
		return 0, 0, errNotEditable
	}
	return m[6], m[7], nil
}

func sameURI(written, uri string) bool {
	return strings.TrimRight(stripCredentials(written), "/") == uri
}

// --- deb822 -----------------------------------------------------------------

// stanza is a paragraph of a .sources file: lines[from:to].
type stanza struct{ from, to int }

// stanzas counts paragraphs as apt does: one holding only comments is none.
func stanzas(lines []string) []stanza {
	var out []stanza
	start, fields := -1, false
	for i := 0; i <= len(lines); i++ {
		if i == len(lines) || strings.TrimSpace(lines[i]) == "" {
			if fields {
				out = append(out, stanza{start, i})
			}
			start, fields = -1, false
			continue
		}
		if start < 0 {
			start = i
		}
		fields = fields || !strings.HasPrefix(lines[i], "#")
	}
	return out
}

// field is one "Name: value" with its continuation lines.
type field struct {
	name  string
	lines []int
}

func fields(lines []string, s stanza) []field {
	var out []field
	for i := s.from; i < s.to; i++ {
		switch l := lines[i]; {
		case strings.HasPrefix(l, "#"):
		case strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t"):
			if len(out) > 0 {
				out[len(out)-1].lines = append(out[len(out)-1].lines, i)
			}
		default:
			name, _, _ := strings.Cut(l, ":")
			out = append(out, field{name: strings.ToLower(strings.TrimSpace(name)), lines: []int{i}})
		}
	}
	return out
}

func values(lines []string, f field) []string {
	var out []string
	for n, i := range f.lines {
		l := lines[i]
		if n == 0 {
			_, l, _ = strings.Cut(l, ":")
		}
		out = append(out, strings.Fields(l)...)
	}
	return out
}

func lookup(list []field, name string) (field, bool) {
	i := slices.IndexFunc(list, func(f field) bool { return f.name == name })
	if i < 0 {
		return field{}, false
	}
	return list[i], true
}

// deb822Entry checks that stanza n declares the repository, alone on its
// address: changing the suites of a stanza with several would change the
// others too.
func deb822Entry(lines []string, n int, r repo) (s stanza, list []field, suites field, err error) {
	all := stanzas(lines)
	if n < 1 || n > len(all) {
		return s, nil, suites, errNotEditable
	}
	s = all[n-1]
	list = fields(lines, s)
	uris, okU := lookup(list, "uris")
	suites, okS := lookup(list, "suites")
	if !okU || !okS {
		return s, nil, suites, errNotEditable
	}
	u := values(lines, uris)
	if len(u) != 1 || !sameURI(u[0], r.URI) || !slices.Contains(values(lines, suites), r.Suite) {
		return s, nil, suites, errNotEditable
	}
	return s, list, suites, nil
}

// withSuites rewrites the lines of a Suites field, token by token: replacement
// "" removes the suite. A continuation line left empty is dropped, since it
// would end the stanza.
func withSuites(lines []string, f field, old, replacement string) []string {
	var out []string
	for n, i := range f.lines {
		head, rest := "", lines[i]
		if n == 0 {
			name, value, _ := strings.Cut(rest, ":")
			head, rest = name+":", value
		}
		tokens := strings.Fields(rest)
		if !slices.Contains(tokens, old) {
			out = append(out, lines[i])
			continue
		}
		kept := []string{}
		for _, t := range tokens {
			if t == old {
				t = replacement
			}
			if t != "" {
				kept = append(kept, t)
			}
		}
		if n > 0 && len(kept) == 0 {
			continue
		}
		out = append(out, head+" "+strings.Join(kept, " "))
	}
	return out
}

// --- Both -------------------------------------------------------------------

func isDeb822(file string) bool { return filepath.Ext(file) == ".sources" }

// checkEntries reports whether every declaration of the repository in content
// can be changed on its own.
func checkEntries(file, content string, positions []int, r repo) error {
	lines := strings.Split(content, "\n")
	for _, n := range positions {
		var err error
		if isDeb822(file) {
			_, _, _, err = deb822Entry(lines, n, r)
		} else {
			_, _, err = listEntry(lines, n, r)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// rewrite returns content with the entries of the repository at positions
// given newSuite, or disabled when newSuite is empty. Every other byte is kept.
func rewrite(file, content string, positions []int, r repo, newSuite string) (string, error) {
	lines := strings.Split(content, "\n")
	// From the end, so that an insertion does not move what is left to change.
	positions = slices.Clone(positions)
	slices.Sort(positions)
	slices.Reverse(positions)
	for _, n := range positions {
		if !isDeb822(file) {
			from, to, err := listEntry(lines, n, r)
			if err != nil {
				return "", err
			}
			if newSuite != "" {
				lines[n-1] = lines[n-1][:from] + newSuite + lines[n-1][to:]
			} else {
				lines[n-1] = "# " + lines[n-1]
			}
			continue
		}
		s, list, suites, err := deb822Entry(lines, n, r)
		if err != nil {
			return "", err
		}
		first, last := suites.lines[0], suites.lines[len(suites.lines)-1]+1
		enabled, hasEnabled := lookup(list, "enabled")
		var block []string
		switch {
		case newSuite != "":
			block = slices.Concat(lines[s.from:first], withSuites(lines, suites, r.Suite, newSuite), lines[last:s.to])
		case len(values(lines, suites)) == 1 && hasEnabled:
			block = slices.Clone(lines[s.from:s.to])
			block[enabled.lines[0]-s.from] = "Enabled: no"
		case len(values(lines, suites)) == 1:
			block = append([]string{"Enabled: no"}, lines[s.from:s.to]...)
		default:
			// The other suites stay as they are; this one gets a disabled copy
			// of the stanza.
			block = slices.Concat(lines[s.from:first], withSuites(lines, suites, r.Suite, ""), lines[last:s.to])
			block = append(block, "", "Enabled: no")
			block = append(block, only(lines, list, "suites", r.Suite)...)
		}
		lines = slices.Concat(lines[:s.from], block, lines[s.to:])
	}
	return strings.Join(lines, "\n"), nil
}

// only is the stanza reduced to one value of a field, without Enabled.
func only(lines []string, list []field, name, value string) []string {
	var out []string
	for _, f := range list {
		switch f.name {
		case "enabled":
		case name:
			head, _, _ := strings.Cut(lines[f.lines[0]], ":")
			out = append(out, head+": "+value)
		default:
			for _, i := range f.lines {
				out = append(out, lines[i])
			}
		}
	}
	return out
}

// isolate returns a source file declaring the repository alone, as written.
func isolate(file, content string, positions []int, r repo) (string, error) {
	lines := strings.Split(content, "\n")
	var out []string
	for _, n := range positions {
		if !isDeb822(file) {
			if _, _, err := listEntry(lines, n, r); err != nil {
				return "", err
			}
			out = append(out, lines[n-1])
			continue
		}
		_, list, _, err := deb822Entry(lines, n, r)
		if err != nil {
			return "", err
		}
		out = append(out, only(lines, list, "suites", r.Suite)...)
		out = append(out, "")
	}
	return strings.Join(out, "\n") + "\n", nil
}
