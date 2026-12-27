package aptrepo

import (
	"os"
	"path/filepath"
	"strings"
)

// codenames are the release names of Ubuntu and Debian. A suite is only judged
// when it is one of them: "stable", "any", "/" or a vendor's own name say
// nothing about the machine.
var codenames = func() map[string]bool {
	m := map[string]bool{}
	for _, n := range strings.Fields(`
		warty hoary breezy dapper edgy feisty gutsy hardy intrepid jaunty karmic lucid maverick natty oneiric
		precise quantal raring saucy trusty utopic vivid wily xenial yakkety zesty artful bionic cosmic disco
		eoan focal groovy hirsute impish jammy kinetic lunar mantic noble oracular plucky questing resolute
		buzz rex bo hamm slink potato woody sarge etch lenny squeeze wheezy jessie stretch buster bullseye
		bookworm trixie forky duke`) {
		m[n] = true
	}
	return m
}()

var pockets = []string{"-updates", "-security", "-backports", "-proposed"}

// splitSuite separates a codename from its pocket ("jammy-updates").
func splitSuite(suite string) (base, pocket string) {
	for _, p := range pockets {
		if b, ok := strings.CutSuffix(suite, p); ok {
			return b, p
		}
	}
	return suite, ""
}

// machineCodename is the codename third-party repositories have to publish for
// this machine: the upstream one of a derivative, else its own. Empty when it
// is not a known one, and then no suite is judged.
func machineCodename(root string) string {
	data, err := os.ReadFile(filepath.Join(root, "etc/os-release"))
	if err != nil {
		return ""
	}
	kv := map[string]string{}
	for line := range strings.Lines(string(data)) {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			kv[k] = strings.Trim(v, `"'`)
		}
	}
	for _, key := range []string{"UBUNTU_CODENAME", "DEBIAN_CODENAME", "VERSION_CODENAME"} {
		if v := kv[key]; v != "" {
			if codenames[v] {
				return v
			}
			return ""
		}
	}
	return ""
}

// wrongSuite reports that suite names another release than expected.
func wrongSuite(suite, expected string) bool {
	base, _ := splitSuite(suite)
	return expected != "" && codenames[base] && base != expected
}
