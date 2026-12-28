package aptrepo

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/serversupervisor/agent/internal/boundedbuf"
)

const (
	probeTimeout = 30 * time.Second
	maxRelease   = 4 << 20
	aptHelper    = "/usr/lib/apt/apt-helper"
)

// release is what a repository answered about one of its suites.
type release struct {
	exists bool
	absent bool // confirmed: the server said 404 to both release files
	comps  []string
	arches []string
	// binaries are the "<component>/binary-<architecture>" directories whose
	// indexes the file lists: apt reads those, announced as components or not.
	binaries map[string]bool
}

// fetcher downloads one address into dest the way apt does (proxy,
// credentials, settings) and returns what apt-helper printed.
type fetcher func(ctx context.Context, url, dest string) (string, error)

func aptFetch(ctx context.Context, url, dest string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, aptHelper,
		"-o", "Acquire::http::Timeout=15", "-o", "Acquire::https::Timeout=15", "download-file", url, dest)
	cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	out := boundedbuf.New(64 << 10)
	cmd.Stdout, cmd.Stderr = out, out
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	return out.String(), err
}

// releaseDir is the directory of a suite's release files.
func releaseDir(rawURI, suite string) string {
	base := strings.TrimRight(rawURI, "/") + "/"
	if strings.HasSuffix(suite, "/") { // flat repository
		return base + suite
	}
	return base + "dists/" + suite + "/"
}

// probeRelease asks a repository about a suite. An answer that is neither the
// file nor a 404 is an error: nothing is concluded from a network failure.
func probeRelease(ctx context.Context, fetch fetcher, dir string) (release, error) {
	tmp, err := os.MkdirTemp("", "ss-apt-probe-")
	if err != nil {
		return release{}, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	// apt-helper downloads as its sandbox user when it can write there.
	if u, err := user.Lookup("_apt"); err == nil {
		if uid, err := strconv.Atoi(u.Uid); err == nil {
			_ = os.Chown(tmp, uid, -1)
		}
	}
	missing := 0
	for _, name := range []string{"InRelease", "Release"} {
		dest := filepath.Join(tmp, name)
		out, err := fetch(ctx, dir+name, dest)
		if err != nil {
			if notFoundRe.MatchString(out) {
				missing++
				continue
			}
			return release{}, errors.New("the repository did not answer")
		}
		f, err := os.Open(dest)
		if err != nil {
			return release{}, err
		}
		data, err := io.ReadAll(io.LimitReader(f, maxRelease))
		_ = f.Close()
		if err != nil {
			return release{}, err
		}
		r := parseRelease(string(data))
		if len(r.comps) == 0 && len(r.arches) == 0 {
			return release{}, errors.New("the answer is not a release file")
		}
		return r, nil
	}
	return release{absent: missing == 2}, nil
}

func parseRelease(data string) release {
	r := release{exists: true, binaries: map[string]bool{}}
	for line := range strings.Lines(data) {
		if v, ok := strings.CutPrefix(line, "Components:"); ok {
			r.comps = strings.Fields(v)
		}
		if v, ok := strings.CutPrefix(line, "Architectures:"); ok {
			r.arches = strings.Fields(v)
		}
		// An index: " <hash> <size> main/binary-amd64/Packages".
		if f := strings.Fields(line); line[0] == ' ' && len(f) == 3 && strings.Contains(f[2], "/binary-") {
			r.binaries[path.Dir(f[2])] = true
		}
	}
	return r
}

// serves reports that the release has every component and architecture wanted.
func (r release) serves(comps, arches []string) bool {
	for _, c := range comps {
		// Some list "updates/main" for what the source file calls "main".
		if slices.ContainsFunc(r.comps, func(have string) bool { return have == c || strings.HasSuffix(have, "/"+c) }) {
			continue
		}
		// MariaDB serves "main/debug" and announces "main" only.
		if len(arches) == 0 || slices.ContainsFunc(arches, func(a string) bool { return !r.binaries[c+"/binary-"+a] }) {
			return false
		}
	}
	for _, a := range arches {
		if !slices.Contains(r.arches, a) {
			return false
		}
	}
	return true
}
