package aptrepo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// machine is a fake apt: its repositories are read from the source files under
// a temporary root, and "update" answers from what failing says of them.
type machine struct {
	t    *testing.T
	root string
	// failing gives the lines apt prints for a repository, by "uri suite".
	failing map[string]string
	// published gives the release file a repository serves for a suite
	// directory; a directory absent from it answers 404.
	published map[string]string
	// unreachable directories answer with a network failure.
	unreachable map[string]bool
	fetched     []string
	updates     [][]string // options of each update
	logged      []string
	// pending is what the upgrade simulation lists.
	pending func() string
	// isolated receives the temporary sources of a restricted update.
	isolated map[string]string
}

const releaseFile = "Origin: x\nArchitectures: amd64 arm64\nComponents: main stable contrib\n"

func newMachine(t *testing.T, codename string) *machine {
	t.Helper()
	m := &machine{
		t: t, root: t.TempDir(), failing: map[string]string{}, published: map[string]string{},
		unreachable: map[string]bool{}, isolated: map[string]string{},
	}
	m.write("etc/os-release", "ID=ubuntu\nVERSION_CODENAME="+codename+"\nUBUNTU_CODENAME="+codename+"\n")
	if err := os.MkdirAll(m.path("etc/apt/sources.list.d"), 0o755); err != nil {
		t.Fatal(err)
	}
	return m
}

func (m *machine) path(p string) string { return filepath.Join(m.root, p) }

func (m *machine) write(p, content string) {
	m.t.Helper()
	if err := os.MkdirAll(filepath.Dir(m.path(p)), 0o755); err != nil {
		m.t.Fatal(err)
	}
	if err := os.WriteFile(m.path(p), []byte(content), 0o644); err != nil {
		m.t.Fatal(err)
	}
}

func (m *machine) read(p string) string {
	m.t.Helper()
	b, err := os.ReadFile(m.path(p))
	if err != nil {
		m.t.Fatal(err)
	}
	return string(b)
}

func (m *machine) list(name, content string) { m.write("etc/apt/sources.list.d/"+name, content) }

// targets is what "apt-get indextargets" would print for the source files.
func (m *machine) targets() string {
	var b strings.Builder
	add := func(file string, pos int, uri, suite string, comps []string) {
		full := strings.TrimRight(uri, "/") + "/"
		base, prefix := full+"dists/"+suite+"/", "/lists/"+listName(full)+"_dists_"+suite+"_"
		if strings.HasSuffix(suite, "/") {
			base, prefix, comps = full+suite, "/lists/"+listName(full)+"_", []string{"$(COMPONENT)"}
		}
		for _, c := range comps {
			key := c + "/binary-amd64/Packages"
			if c == "$(COMPONENT)" {
				key = "Packages"
			}
			fields := []string{
				file + ":" + strconv.Itoa(pos), full, suite, base,
				m.root + prefix + strings.ReplaceAll(key, "/", "_"), key, c, "amd64",
			}
			b.WriteString(strings.Join(fields, "\t") + "\n")
		}
	}
	files, _ := filepath.Glob(m.path("etc/apt/sources.list.d/*"))
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			m.t.Fatal(err)
		}
		switch filepath.Ext(file) {
		case ".list":
			for n, line := range strings.Split(string(data), "\n") {
				line, _, _ = strings.Cut(line, "#")
				f := strings.Fields(line)
				if len(f) < 3 || !strings.HasPrefix(f[0], "deb") {
					continue
				}
				f = f[1:]
				if strings.HasPrefix(f[0], "[") {
					for !strings.HasSuffix(f[0], "]") {
						f = f[1:]
					}
					f = f[1:]
				}
				add(file, n+1, f[0], f[1], f[2:])
			}
		case ".sources":
			n := 0
			for _, paragraph := range strings.Split(string(data), "\n\n") {
				kv, last := map[string]string{}, ""
				for _, line := range strings.Split(paragraph, "\n") {
					switch {
					case line == "" || strings.HasPrefix(line, "#"):
					case line[0] == ' ':
						kv[last] += line
					default:
						k, v, _ := strings.Cut(line, ":")
						last = k
						kv[k] = v
					}
				}
				if len(kv) == 0 {
					continue
				}
				n++
				if strings.TrimSpace(kv["Enabled"]) == "no" {
					continue
				}
				for _, uri := range strings.Fields(kv["URIs"]) {
					for _, suite := range strings.Fields(kv["Suites"]) {
						add(file, n, uri, suite, strings.Fields(kv["Components"]))
					}
				}
			}
		}
	}
	return b.String()
}

func listName(uri string) string {
	_, rest, _ := strings.Cut(stripCredentials(uri), "://")
	return strings.ReplaceAll(strings.TrimRight(rest, "/"), "/", "_")
}

// update is what "apt-get update" would print.
func (m *machine) update(options ...string) string {
	m.updates = append(m.updates, options)
	targets := m.targets()
	restricted := false
	for _, o := range options {
		if dir, ok := strings.CutPrefix(o, "Dir::Etc::SourceParts="); ok {
			restricted = true
			files, _ := filepath.Glob(filepath.Join(dir, "*"))
			for _, f := range files {
				b, _ := os.ReadFile(f)
				m.isolated[filepath.Base(f)] = string(b)
			}
		}
	}
	out := "Hit:1 http://archive.example jammy InRelease\n"
	for key, lines := range m.failing {
		uri, suite, _ := strings.Cut(key, " ")
		if restricted && slices.Contains(options, "Acquire::AllowReleaseInfoChange::Label=true") {
			delete(m.failing, key)
			continue
		}
		if strings.Contains(targets, uri+"/\t"+suite+"\t") {
			out += lines + "\n"
		}
	}
	return out
}

func (m *machine) tracker() *Tracker {
	return &Tracker{
		root: m.root, statePath: m.path("state/apt_repositories.json"), now: time.Now,
		probes: map[string]probed{}, errors: map[string]observed{}, checkedAt: checkedAt,
		run: func(_ context.Context, _ string, args ...string) (string, error) {
			if args[0] == "indextargets" {
				return m.targets(), nil
			}
			if m.pending != nil {
				return m.pending(), nil
			}
			return "", nil
		},
		fetch: func(_ context.Context, url, dest string) (string, error) {
			m.fetched = append(m.fetched, url)
			dir := url[:strings.LastIndex(url, "/")+1]
			if m.unreachable[dir] {
				return "E: Failed to fetch " + url + "  Could not resolve host", errors.New("exit status 100")
			}
			if body, ok := m.published[dir]; ok {
				return "", os.WriteFile(dest, []byte(body), 0o600)
			}
			return "E: Failed to fetch " + url + "  404  Not Found [IP: 1.2.3.4 443]", errors.New("exit status 100")
		},
	}
}

func (m *machine) env() Env {
	return Env{Update: m.update, Log: func(l string) { m.logged = append(m.logged, l) }}
}

// downloaded dates the release file of a repository.
func (m *machine) downloaded(uri, suite string) {
	m.write("lists/"+listName(uri)+"_dists_"+suite+"_InRelease", releaseFile)
}

func refresh(t *testing.T, tr *Tracker) []Problem {
	t.Helper()
	r, err := tr.Refresh(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return r.Problems
}

func one(t *testing.T, problems []Problem) Problem {
	t.Helper()
	if len(problems) != 1 {
		t.Fatalf("problems: %+v", problems)
	}
	return problems[0]
}

func apply(t *testing.T, m *machine, tr *Tracker, p Problem) {
	t.Helper()
	if err := tr.Fix(context.Background(), p.ID, p.Fix, m.env()); err != nil {
		t.Fatal(err)
	}
}

const (
	docker    = "https://download.docker.com/linux/ubuntu"
	dockerDir = docker + "/dists/jammy/"
)

func TestSuites(t *testing.T) {
	for suite, wrong := range map[string]bool{
		"jammy": false, "jammy-updates": false, "jammy-security": false, "jammy-backports": false,
		"bionic": true, "impish-updates": true, "bookworm": true, "focal-security": true,
		// Nothing to say about these.
		"stable": false, "any": false, "/": false, "./": false, "nodistro": false, "jammy-pgdg": false,
		"focal-cran40": false, "cloud-sdk": false, "kubernetes-xenial": false,
	} {
		m := newMachine(t, "jammy")
		line := "deb https://r.example/x " + suite + " main\n"
		if strings.HasSuffix(suite, "/") {
			line = "deb https://r.example/x " + suite + "\n"
		}
		m.list("a.list", line)
		if got := refresh(t, m.tracker()); (len(got) == 1 && got[0].Kind == KindWrongSuite) != wrong {
			t.Errorf("%q: %+v", suite, got)
		}
	}
}

func TestMachineCodename(t *testing.T) {
	for release, want := range map[string]string{
		"VERSION_CODENAME=bookworm\n":                           "bookworm",
		"VERSION_CODENAME=vera\nUBUNTU_CODENAME=jammy\n":        "jammy",
		"VERSION_CODENAME=faye\nDEBIAN_CODENAME=\"bookworm\"\n": "bookworm",
		// An unknown release judges nothing.
		"VERSION_CODENAME=kali-rolling\n": "",
		"ID=alpine\n":                     "",
	} {
		m := newMachine(t, "jammy")
		m.write("etc/os-release", release)
		if got := machineCodename(m.root); got != want {
			t.Errorf("%q: %q", release, got)
		}
	}
}

func TestCredentialsNeverLeaveTheMachine(t *testing.T) {
	m := newMachine(t, "jammy")
	m.list("a.list", "deb https://bob:s3cret@r.example/x bionic main\n")
	m.failing["https://bob:s3cret@r.example/x bionic"] = "E: Failed to fetch https://bob:s3cret@r.example/x/dists/bionic/InRelease  401  Unauthorized"
	tr := m.tracker()
	tr.Observe(context.Background(), m.update())
	p := one(t, refresh(t, tr))
	state := m.read("state/apt_repositories.json")
	for _, s := range []string{p.Repository, p.Message, state} {
		if strings.Contains(s, "s3cret") || strings.Contains(s, "bob") {
			t.Errorf("credential in %q", s)
		}
	}
	if p.Repository != "https://r.example/x" || p.Message == "" {
		t.Errorf("%+v", p)
	}
}

func TestEachAptErrorIsClassified(t *testing.T) {
	const uri = "https://r.example/x"
	repos := []repo{{URI: uri, Suite: "jammy", base: uri + "/dists/jammy/"}}
	for name, c := range map[string]struct{ out, kind string }{
		"label changed": {"E: Repository '" + uri + " jammy InRelease' changed its 'Label' value from 'A' to 'A (deprecated)'", KindReleaseInfo},
		"no key": {"Err:1 " + uri + " jammy InRelease\n  The following signatures couldn't be verified because the public key is not available: NO_PUBKEY AA\n" +
			"W: GPG error: " + uri + " jammy InRelease: NO_PUBKEY AA\nE: The repository '" + uri + " jammy InRelease' is not signed.", KindSignature},
		"expired key": {"W: An error occurred during the signature verification. GPG error: " + uri + " jammy InRelease: The following signatures were invalid: EXPKEYSIG AA", KindSignature},
		"suite gone": {"Ign:1 " + uri + " jammy InRelease\nErr:2 " + uri + " jammy Release\n  404  Not Found [IP: 1.2.3.4 443]\n" +
			"E: The repository '" + uri + " jammy Release' does not have a Release file.", KindNotFound},
		"refused": {"Err:1 " + uri + " jammy InRelease\n  403  Forbidden [IP: 1.2.3.4 443]\nE: Failed to fetch " + uri + "/dists/jammy/InRelease  403  Forbidden\n" +
			"E: The repository '" + uri + " jammy InRelease' is not signed.", KindFailed},
		// apt ends with status 0 on these.
		"unresolved": {"Err:3 " + uri + " jammy InRelease\n  Could not resolve 'r.example'\nW: Failed to fetch " + uri + "/dists/jammy/InRelease  Could not resolve 'r.example'\n" +
			"W: Some index files failed to download. They have been ignored, or old ones used instead.", KindNetwork},
		"bad index": {"E: Failed to fetch " + uri + "/dists/jammy/main/binary-amd64/Packages  Hash Sum mismatch", KindFailed},
	} {
		got := parseUpdate("Hit:1 http://other jammy InRelease\n"+c.out+"\n", repos)
		if got[repos[0].key()].Kind != c.kind {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestMessagesAreAttributedToTheirRepository(t *testing.T) {
	repos := []repo{
		{URI: "https://r.example/x", Suite: "jammy", base: "https://r.example/x/dists/jammy/"},
		{URI: "https://r.example/x", Suite: "jammy-updates", base: "https://r.example/x/dists/jammy-updates/"},
		{URI: "http://f.example/flat", Suite: "./", base: "http://f.example/flat/./"},
	}
	got := parseUpdate("W: Failed to fetch https://r.example/x/dists/jammy-updates/InRelease  Could not resolve 'r.example'\n"+
		"W: Failed to fetch http://f.example/flat/./InRelease  Could not connect to f.example:80\n"+
		"W: Target Packages (main/binary-amd64/Packages) is configured multiple times in /etc/apt/sources.list:1\n", repos)
	if len(got) != 2 || got[repos[1].key()].Kind != KindNetwork || got[repos[2].key()].Kind != KindNetwork {
		t.Errorf("%+v", got)
	}
}

func TestAProblemDisappears(t *testing.T) {
	m := newMachine(t, "jammy")
	m.list("a.list", "deb https://r.example/x jammy main\n")
	m.failing["https://r.example/x jammy"] = "W: Failed to fetch https://r.example/x/dists/jammy/InRelease  Could not resolve 'r.example'"
	tr := m.tracker()
	ctx := context.Background()
	tr.Observe(ctx, m.update())
	one(t, refresh(t, tr))

	// An update stopped by a lock says nothing.
	tr.Observe(ctx, "E: Could not get lock /var/lib/apt/lists/lock\n")
	one(t, refresh(t, tr))

	// The errors survive a restart of the agent.
	again := m.tracker()
	again.load()
	one(t, refresh(t, again))

	// Fetched since, by someone else.
	time.Sleep(20 * time.Millisecond)
	m.downloaded("https://r.example/x", "jammy")
	if got := refresh(t, again); len(got) != 0 {
		t.Errorf("after a later download: %+v", got)
	}

	delete(m.failing, "https://r.example/x jammy")
	tr.Observe(ctx, m.update())
	if got := refresh(t, tr); len(got) != 0 {
		t.Errorf("after a good update: %+v", got)
	}
}

func TestStaleLists(t *testing.T) {
	m := newMachine(t, "jammy")
	m.list("a.list", "deb https://r.example/x jammy main\ndeb file:/srv/x jammy main\ndeb https://never.example jammy main\n")
	m.downloaded("https://r.example/x", "jammy")
	tr := m.tracker()
	if got := refresh(t, tr); len(got) != 0 {
		t.Fatalf("fresh: %+v", got)
	}
	tr.now = func() time.Time { return time.Now().Add(8 * 24 * time.Hour) }
	p := one(t, refresh(t, tr))
	if p.Kind != KindStaleLists || p.ListsUpdatedAt == nil || p.Fix != "" {
		t.Errorf("%+v", p)
	}
}

func TestWhichFixIsOffered(t *testing.T) {
	for name, c := range map[string]struct {
		setup         func(m *machine)
		fix, newSuite string
	}{
		"suite published": {func(m *machine) { m.published[dockerDir] = releaseFile }, FixReplaceSuite, "jammy"},
		"suite absent":    {func(*machine) {}, FixDisable, ""},
		"no answer":       {func(m *machine) { m.unreachable[dockerDir] = true }, "", ""},
		"missing component": {func(m *machine) {
			m.published[dockerDir] = "Architectures: amd64\nComponents: test\n"
		}, "", ""},
		"missing architecture": {func(m *machine) {
			m.published[dockerDir] = "Architectures: arm64\nComponents: stable\n"
		}, "", ""},
		"already declared": {func(m *machine) {
			m.published[dockerDir] = releaseFile
			m.list("b.list", "deb "+docker+" jammy stable\n")
		}, FixDisable, ""},
		"linked source file": {func(m *machine) {
			m.write("elsewhere.list", "deb "+docker+" bionic stable\n")
			if err := os.Remove(m.path("etc/apt/sources.list.d/docker.list")); err != nil {
				m.t.Fatal(err)
			}
			if err := os.Symlink(m.path("elsewhere.list"), m.path("etc/apt/sources.list.d/docker.list")); err != nil {
				m.t.Fatal(err)
			}
		}, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMachine(t, "jammy")
			m.list("docker.list", "deb [arch=amd64 signed-by=/k.asc] "+docker+" bionic stable\n")
			c.setup(m)
			p := one(t, refresh(t, m.tracker()))
			if p.Kind != KindWrongSuite || p.Fix != c.fix || p.NewSuite != c.newSuite {
				t.Errorf("%+v", p)
			}
		})
	}
}

// MariaDB serves main/debug without announcing it as a component.
func TestAComponentIsServedWhenItsIndexesAreListed(t *testing.T) {
	const announced = "Architectures: amd64 arm64\nComponents: main\nSHA256:\n aa 10 main/binary-amd64/Packages\n aa 10 main/binary-arm64/Packages\n"
	const both = " aa 10 main/debug/binary-amd64/Packages\n aa 10 main/debug/binary-arm64/Packages.gz\n"
	for name, c := range map[string]struct{ release, fix string }{
		"for the architecture":     {announced + both, FixReplaceSuite},
		"for another architecture": {announced + " aa 10 main/debug/binary-arm64/Packages\n", ""},
		"not at all":               {announced, ""},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMachine(t, "jammy")
			m.list("m.list", "deb "+docker+" bionic main\ndeb "+docker+" bionic main/debug\n")
			m.published[dockerDir] = c.release
			if p := one(t, refresh(t, m.tracker())); p.Fix != c.fix {
				t.Errorf("%+v", p)
			}
		})
	}
}

func TestARepositoryIsAskedOncePerProblem(t *testing.T) {
	m := newMachine(t, "jammy")
	m.list("docker.list", "deb "+docker+" bionic stable\n")
	m.published[dockerDir] = releaseFile
	tr := m.tracker()
	refresh(t, tr)
	refresh(t, tr)
	if len(m.fetched) != 1 {
		t.Errorf("fetched %q", m.fetched)
	}
}

const untouched = "# keep me\ndeb http://other.example jammy main  # trailing\n"

func TestReplaceSuite(t *testing.T) {
	m := newMachine(t, "jammy")
	m.list("docker.list", "# Docker\ndeb [arch=amd64 signed-by=/k.asc]  "+docker+" bionic-updates stable # bionic\n")
	m.list("other.list", untouched)
	m.published[docker+"/dists/jammy-updates/"] = releaseFile
	if err := os.Chmod(m.path("etc/apt/sources.list.d/docker.list"), 0o640); err != nil {
		t.Fatal(err)
	}
	m.pending = func() string {
		if strings.Contains(m.read("etc/apt/sources.list.d/docker.list"), "jammy-updates") {
			return "Inst docker-ce [5:24.0.2] (5:29.1.0 Docker:jammy [amd64])\nInst curl [7.81.0-1] (7.81.0-2 Ubuntu [amd64])\n"
		}
		return ""
	}
	tr := m.tracker()
	apply(t, m, tr, one(t, refresh(t, tr)))
	want := "# Docker\ndeb [arch=amd64 signed-by=/k.asc]  " + docker + " jammy-updates stable # bionic\n"
	if got := m.read("etc/apt/sources.list.d/docker.list"); got != want {
		t.Errorf("%q", got)
	}
	if fi, _ := os.Stat(m.path("etc/apt/sources.list.d/docker.list")); fi.Mode().Perm() != 0o640 {
		t.Errorf("mode %v", fi.Mode())
	}
	if got := m.read("etc/apt/sources.list.d/other.list"); got != untouched {
		t.Errorf("other file: %q", got)
	}
	log := strings.Join(m.logged, "\n")
	if !strings.Contains(log, "docker-ce 5:24.0.2 -> 5:29.1.0  (MAJOR VERSION CHANGE)") || strings.Contains(log, "7.81.0-2  (MAJOR") {
		t.Errorf("%s", log)
	}
	if got := refresh(t, tr); len(got) != 0 {
		t.Errorf("left: %+v", got)
	}
}

func TestDisable(t *testing.T) {
	const header = "# vendor\nTypes: deb\nURIs: https://r.example/x\n"
	const other = "Types: deb\nURIs: https://other.example\nSuites: jammy\nComponents: main\n"
	const rest = "Components: main\nSigned-By: /k.asc\n\n" + other
	for name, c := range map[string]struct{ file, before, after string }{
		"list line": {"a.list", "deb https://r.example/x bionic main\n" + untouched, "# deb https://r.example/x bionic main\n" + untouched},
		"whole stanza": {"a.sources", header + "Suites: bionic\n" + rest,
			"Enabled: no\n" + header + "Suites: bionic\n" + rest},
		"stanza already with Enabled": {"a.sources", header + "Enabled: yes\nSuites: bionic\n" + rest, header + "Enabled: no\nSuites: bionic\n" + rest},
		"one suite of several": {"a.sources", header + "Suites: jammy bionic\n" + rest,
			header + "Suites: jammy\nComponents: main\nSigned-By: /k.asc\n\nEnabled: no\nTypes: deb\nURIs: https://r.example/x\nSuites: bionic\nComponents: main\nSigned-By: /k.asc\n\n" + other},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMachine(t, "jammy")
			m.list(c.file, c.before)
			tr := m.tracker()
			p := one(t, refresh(t, tr))
			if p.Fix != FixDisable {
				t.Fatalf("%+v", p)
			}
			apply(t, m, tr, p)
			if got := m.read("etc/apt/sources.list.d/" + c.file); got != c.after {
				t.Errorf("%q", got)
			}
		})
	}
}

func TestReplaceOneSuiteOfADeb822Stanza(t *testing.T) {
	m := newMachine(t, "jammy")
	m.published["https://r.example/x/dists/jammy-security/"] = releaseFile
	m.list("a.sources", "Types: deb\nURIs: https://r.example/x\nSuites:\n jammy\n bionic-security\n# c\nComponents: main\n")
	tr := m.tracker()
	apply(t, m, tr, one(t, refresh(t, tr)))
	want := "Types: deb\nURIs: https://r.example/x\nSuites:\n jammy\n jammy-security\n# c\nComponents: main\n"
	if got := m.read("etc/apt/sources.list.d/a.sources"); got != want {
		t.Errorf("%q", got)
	}
}

func TestAStanzaWithSeveralAddressesIsNotChanged(t *testing.T) {
	m := newMachine(t, "jammy")
	m.list("a.sources", "Types: deb\nURIs: https://a.example https://b.example\nSuites: bionic\nComponents: main\n")
	got := refresh(t, m.tracker())
	if len(got) != 2 || got[0].Fix != "" || got[1].Fix != "" {
		t.Errorf("%+v", got)
	}
}

func TestFailedCorrectionIsRestored(t *testing.T) {
	for name, key := range map[string]string{
		"the corrected repository fails":      docker + " jammy",
		"a working repository starts failing": "http://other.example jammy",
	} {
		t.Run(name, func(t *testing.T) {
			m := newMachine(t, "jammy")
			const before = "deb " + docker + " bionic stable\n"
			m.list("docker.list", before)
			m.list("other.list", untouched)
			m.published[dockerDir] = releaseFile
			tr := m.tracker()
			p := one(t, refresh(t, tr))
			// The failure appears once the source file has been changed.
			env := m.env()
			env.Update = func(options ...string) string {
				if strings.Contains(m.read("etc/apt/sources.list.d/docker.list"), " jammy ") {
					uri, suite, _ := strings.Cut(key, " ")
					m.failing[key] = "E: Repository '" + uri + " " + suite + " InRelease' is not signed."
				} else {
					delete(m.failing, key)
				}
				return m.update(options...)
			}
			err := tr.Fix(context.Background(), p.ID, p.Fix, env)
			if err == nil || !strings.Contains(err.Error(), "restored") {
				t.Fatalf("%v", err)
			}
			if got := m.read("etc/apt/sources.list.d/docker.list"); got != before {
				t.Errorf("%q", got)
			}
			if got := m.read("etc/apt/sources.list.d/other.list"); got != untouched {
				t.Errorf("other file: %q", got)
			}
		})
	}
}

func TestAnAlreadyFailingRepositoryDoesNotCancelACorrection(t *testing.T) {
	m := newMachine(t, "jammy")
	m.list("docker.list", "deb "+docker+" bionic stable\n")
	m.list("other.list", "deb http://other.example jammy main\n")
	m.failing["http://other.example jammy"] = "W: Failed to fetch http://other.example/dists/jammy/InRelease  Could not resolve 'other.example'"
	tr := m.tracker()
	tr.Observe(context.Background(), m.update())
	problems := refresh(t, tr)
	if len(problems) != 2 {
		t.Fatalf("%+v", problems)
	}
	apply(t, m, tr, problems[slices.IndexFunc(problems, func(p Problem) bool { return p.Fix == FixDisable })])
}

func TestStaleOrUnknownRequestIsRefused(t *testing.T) {
	m := newMachine(t, "jammy")
	const before = "deb " + docker + " bionic stable\n"
	m.list("docker.list", before)
	tr := m.tracker()
	p := one(t, refresh(t, tr))
	refused := func(name, id, fix string) {
		t.Helper()
		was := m.read("etc/apt/sources.list.d/docker.list")
		if err := tr.Fix(context.Background(), id, fix, m.env()); !errors.Is(err, ErrChanged) {
			t.Errorf("%s: %v", name, err)
		}
		if m.read("etc/apt/sources.list.d/docker.list") != was {
			t.Errorf("%s: modified", name)
		}
	}
	refused("unknown problem", "0000000000000000", FixDisable)
	refused("another fix", p.ID, FixReplaceSuite)
	refused("no fix", p.ID, "")
	// The repository publishes the suite meanwhile: disabling is no longer
	// what the machine would offer.
	m.published[dockerDir] = releaseFile
	refused("changed since shown", p.ID, p.Fix)
	m.published = map[string]string{}
	m.list("docker.list", "\n"+before)
	refused("entry moved", p.ID, p.Fix)
}

func TestAcceptReleaseInfo(t *testing.T) {
	const ppa = "https://ppa.example/php"
	m := newMachine(t, "jammy")
	m.list("php.list", "deb [signed-by=/k.asc] "+ppa+" jammy main\n")
	m.list("other.list", untouched)
	m.failing[ppa+" jammy"] = "E: Repository '" + ppa + " jammy InRelease' changed its 'Label' value from 'PPA for PHP' to 'PPA for PHP (deprecated)'"
	tr := m.tracker()
	tr.Observe(context.Background(), m.update())
	p := one(t, refresh(t, tr))
	want := FieldChange{"Label", "PPA for PHP", "PPA for PHP (deprecated)"}
	if p.Fix != FixAcceptReleaseInfo || len(p.Changes) != 1 || p.Changes[0] != want {
		t.Fatalf("%+v", p)
	}
	m.updates = nil
	apply(t, m, tr, p)
	var allowed, options []string
	for _, o := range slices.Concat(m.updates...) {
		options = append(options, o)
		if strings.Contains(o, "AllowReleaseInfoChange") {
			allowed = append(allowed, o)
		}
	}
	if !slices.Equal(allowed, []string{"Acquire::AllowReleaseInfoChange::Label=true"}) || !slices.Contains(options, "APT::Get::List-Cleanup=0") {
		t.Errorf("options %q", options)
	}
	if len(m.isolated) != 1 || m.isolated["only-0.list"] != "deb [signed-by=/k.asc] "+ppa+" jammy main\n" {
		t.Errorf("isolated sources: %q", m.isolated)
	}
	if got := refresh(t, tr); len(got) != 0 {
		t.Errorf("left: %+v", got)
	}
}

func TestOtherReleaseInfoChangesAreNotOffered(t *testing.T) {
	if acceptable([]FieldChange{{Field: "Label"}, {Field: "Trusted"}}) || acceptable(nil) {
		t.Error("accepted")
	}
}

func TestNotFoundIsDisabledOnlyWhenConfirmed(t *testing.T) {
	const uri = "https://gone.example/x"
	m := newMachine(t, "jammy")
	m.list("a.list", "deb "+uri+" jammy main\n")
	m.failing[uri+" jammy"] = "Err:2 " + uri + " jammy Release\n  404  Not Found [IP: 1.2.3.4 443]"
	tr := m.tracker()
	tr.Observe(context.Background(), m.update())
	if p := one(t, refresh(t, tr)); p.Kind != KindNotFound || p.Fix != FixDisable {
		t.Errorf("%+v", p)
	}
	clear(tr.probes)
	m.unreachable[uri+"/dists/jammy/"] = true
	if p := one(t, refresh(t, tr)); p.Fix != "" {
		t.Errorf("unconfirmed: %+v", p)
	}
}

func TestEditableStaysUnderEtcApt(t *testing.T) {
	m := newMachine(t, "jammy")
	m.list("a.list", "x")
	m.list("a.conf", "x")
	m.write("etc/apt/nested/a.list", "x")
	m.write("outside/a.list", "x")
	if err := os.Symlink(m.path("outside/a.list"), m.path("etc/apt/sources.list.d/link.list")); err != nil {
		t.Fatal(err)
	}
	etc := m.path("etc/apt")
	for file, want := range map[string]bool{
		etc + "/sources.list.d/a.list":           true,
		etc + "/sources.list.d/a.conf":           false,
		etc + "/sources.list.d/link.list":        false,
		etc + "/sources.list.d/../nested/a.list": false,
		etc + "/nested/a.list":                   false,
		m.path("outside/a.list"):                 false,
		etc + "/sources.list.d/absent.list":      false,
	} {
		if editable(etc, file) != want {
			t.Errorf("%s: %v", file, !want)
		}
	}
	// A parts directory that is itself a link elsewhere.
	if err := os.RemoveAll(m.path("etc/apt/sources.list.d")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(m.path("outside"), m.path("etc/apt/sources.list.d")); err != nil {
		t.Fatal(err)
	}
	if editable(etc, etc+"/sources.list.d/a.list") {
		t.Error("followed a linked directory")
	}
}

func TestProbeRefusesWhatIsNotAReleaseFile(t *testing.T) {
	fetch := func(_ context.Context, _, dest string) (string, error) {
		return "", os.WriteFile(dest, []byte("<html>captive portal</html>"), 0o600)
	}
	if r, err := probeRelease(context.Background(), fetch, "http://x/dists/jammy/"); err == nil {
		t.Errorf("%+v", r)
	}
}

func TestNotFoundWhateverTheReasonPhrase(t *testing.T) {
	for _, line := range []string{"404  Not Found [IP: 1.2.3.4 443]", "404  File not found [IP: 1.2.3.4 80]", "404  ",
		"Failed to fetch http://a.invalid/dists/x/InRelease  404  Unknown [IP: 1.2.3.4 80]"} {
		if kind := classify(line); kind != KindNotFound {
			t.Errorf("classify(%q) = %q", line, kind)
		}
	}
	for _, line := range []string{"403  Forbidden [IP: 1.2.3.4 443]", "Could not connect to 10.0.0.404:80"} {
		if kind := classify(line); kind == KindNotFound {
			t.Errorf("classify(%q) = %q", line, kind)
		}
	}
	// A repository that only has a Release file, behind a server with its own
	// wording for the missing InRelease.
	fetch := func(_ context.Context, url, dest string) (string, error) {
		if strings.HasSuffix(url, "/InRelease") {
			return "  404  File not found [IP: 1.2.3.4 80]", errors.New("exit status 100")
		}
		return "", os.WriteFile(dest, []byte("Components: main\nArchitectures: amd64\n"), 0o600)
	}
	res, err := probeRelease(t.Context(), fetch, "http://a.invalid/dists/noble/")
	if err != nil || !res.serves([]string{"main"}, []string{"amd64"}) {
		t.Fatalf("release = %+v, err = %v", res, err)
	}
}

func TestARepositoryCannotSpeakForAnother(t *testing.T) {
	repos := []repo{
		{URI: "http://a.invalid/x", Suite: "jammy", base: "http://a.invalid/x/dists/jammy/"},
		{URI: "http://a-much-longer-name.invalid/x", Suite: "jammy", base: "http://a-much-longer-name.invalid/x/dists/jammy/"},
	}
	out := "Hit:1 http://a.invalid/x jammy InRelease\nE: Repository 'http://a.invalid/x jammy InRelease' changed its 'Label' value from 'x' to 'http://a-much-longer-name.invalid/x jammy '\n"
	got := parseUpdate(out, repos)
	if _, ok := got[repos[0].key()]; !ok || len(got) != 1 {
		t.Fatalf("errors = %+v", got)
	}
}

func TestAnAddressWithAPasswordIsNeverAsked(t *testing.T) {
	tracker := &Tracker{now: time.Now, probes: map[string]probed{}, fetch: func(context.Context, string, string) (string, error) {
		t.Fatal("the address was put on a command line")
		return "", nil
	}}
	if _, ok := tracker.probeSuite(t.Context(), repo{URI: "https://a.invalid", rawURI: "https://user:secret@a.invalid/", Suite: "jammy"}, "jammy"); ok {
		t.Fatal("concluded something without asking")
	}
}

// Whatever keeps a correction from being checked or undone leaves the file as
// it was.
func TestACorrectionThatCannotBeSecuredChangesNothing(t *testing.T) {
	const file = "etc/apt/sources.list.d/docker.list"
	const before = "deb " + docker + " bionic stable\n"
	changed := func(m *machine) bool { return m.read(file) != before }
	for name, breakIt := range map[string]func(m *machine, tr *Tracker, env *Env){
		"apt-get update cannot run": func(_ *machine, _ *Tracker, env *Env) {
			env.Update = func(...string) string { return "" }
		},
		"no copy can be kept": func(m *machine, tr *Tracker, _ *Env) {
			m.write("blocked", "")
			tr.statePath = m.path("blocked/state.json")
		},
		"the change cannot be checked": func(m *machine, _ *Tracker, env *Env) {
			env.Update = func(options ...string) string {
				if changed(m) {
					return ""
				}
				return m.update(options...)
			}
		},
		"apt stops reading its sources": func(m *machine, tr *Tracker, _ *Env) {
			run := tr.run
			tr.run = func(ctx context.Context, name string, args ...string) (string, error) {
				if args[0] == "indextargets" && changed(m) {
					return "", errors.New("exit status 100")
				}
				return run(ctx, name, args...)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMachine(t, "jammy")
			m.list("docker.list", before)
			m.published[dockerDir] = releaseFile
			tr := m.tracker()
			p := one(t, refresh(t, tr))
			env := m.env()
			breakIt(m, tr, &env)
			if err := tr.Fix(context.Background(), p.ID, p.Fix, env); err == nil {
				t.Fatal("no error")
			}
			if changed(m) {
				t.Errorf("modified: %q", m.read(file))
			}
		})
	}
}

// An acceptance that apt does not honour is reported as a failure.
func TestARefusedReleaseInfoAcceptanceIsAFailure(t *testing.T) {
	const ppa = "https://ppa.example/php"
	const refusal = "E: Repository '" + ppa + " jammy InRelease' changed its 'Label' value from 'a' to 'b'"
	for name, c := range map[string]struct {
		refuses func(options []string) bool
		want    string
	}{
		"for this repository alone": {func(o []string) bool { return len(o) > 0 }, "not accepted"},
		"at the next full update":   {func(o []string) bool { return len(o) == 0 }, "still fails"},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMachine(t, "jammy")
			m.list("php.list", "deb "+ppa+" jammy main\n")
			m.failing[ppa+" jammy"] = refusal
			tr := m.tracker()
			tr.Observe(context.Background(), m.update())
			p := one(t, refresh(t, tr))
			accepted := false
			env := m.env()
			env.Update = func(options ...string) string {
				accepted = accepted || len(options) > 0
				if accepted && !c.refuses(options) {
					return "Hit:1 " + ppa + " jammy InRelease\n"
				}
				return "Hit:1 http://archive.example jammy InRelease\n" + refusal + "\n"
			}
			err := tr.Fix(context.Background(), p.ID, p.Fix, env)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%v", err)
			}
		})
	}
}

// What apt says of a repository it used without trouble.
func harmlessWarnings(suite string) []string {
	const key = "0123456789ABCDEF0123456789ABCDEF01234567"
	release := "W: " + docker + "/dists/" + suite + "/InRelease: "
	return []string{
		release + "Key is stored in legacy trusted.gpg keyring (/etc/apt/trusted.gpg), see the DEPRECATION section in apt-key(8) for details.",
		release + "Signature by key " + key + " uses weak algorithm (rsa1024)",
	}
}

func missingComponent(suite, component string) string {
	return "W: Skipping acquire of configured file '" + component + "/binary-amd64/Packages' as repository '" + docker + " " + suite +
		" InRelease' doesn't have the component '" + component + "' (component misspelt in sources.list?)"
}

func TestAWarningThatStatesNoFailureIsNotAProblem(t *testing.T) {
	m := newMachine(t, "jammy")
	m.list("docker.list", "deb "+docker+" jammy stable\n")
	m.downloaded(docker, "jammy")
	for _, warning := range harmlessWarnings("jammy") {
		tr := m.tracker()
		hit := "Hit:1 " + docker + " jammy InRelease\n"
		tr.Observe(context.Background(), hit+warning+"\n")
		if problems := refresh(t, tr); len(problems) != 0 {
			t.Errorf("%s: %+v", warning, problems)
		}
		const failure = "W: Failed to fetch " + docker + "/dists/jammy/InRelease  Could not resolve 'download.docker.com'"
		tr.Observe(context.Background(), hit+warning+"\n"+failure+"\n")
		if p := one(t, refresh(t, tr)); p.Kind != KindNetwork || !strings.Contains(p.Message, "Could not resolve") {
			t.Errorf("%s: %+v", warning, p)
		}
	}
}

// The check after a correction sees the same warnings as any update: they do
// not cancel it. A component the repository lacked before does not either, and
// stays reported.
func TestWarningsDoNotCancelACorrection(t *testing.T) {
	const file = "etc/apt/sources.list.d/docker.list"
	legacy := harmlessWarnings("jammy")
	for name, c := range map[string]struct {
		before, after []string
		kept          bool
	}{
		"legacy key and weak algorithm": {harmlessWarnings("bionic"), legacy, true},
		"component already missing":     {[]string{missingComponent("bionic", "nothere")}, []string{missingComponent("jammy", "nothere")}, true},
		"component the change loses":    {nil, []string{missingComponent("jammy", "stable")}, false},
		"real failure beside a warning": {nil, append(legacy[:1:1], "E: Repository '"+docker+" jammy InRelease' is not signed."), false},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMachine(t, "jammy")
			const before = "deb " + docker + " bionic stable nothere\n"
			m.list("docker.list", before)
			m.published[dockerDir] = "Origin: x\nArchitectures: amd64 arm64\nComponents: main stable contrib nothere\n"
			tr := m.tracker()
			env := m.env()
			env.Update = func(...string) string {
				suite, lines := "bionic", c.before
				if m.read(file) != before {
					suite, lines = "jammy", c.after
				}
				return "Hit:1 " + docker + " " + suite + " InRelease\n" + strings.Join(lines, "\n") + "\n"
			}
			tr.Observe(context.Background(), env.Update())
			p := one(t, refresh(t, tr))
			if p.Fix != FixReplaceSuite {
				t.Fatalf("%+v", p)
			}
			err := tr.Fix(context.Background(), p.ID, p.Fix, env)
			if c.kept != (err == nil) || c.kept == (m.read(file) == before) {
				t.Errorf("%v %q", err, m.read(file))
			}
		})
	}
}
