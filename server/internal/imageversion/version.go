package imageversion

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	versionPattern = regexp.MustCompile(`^[0-9]+(\.[0-9]+)*`)
	shaPattern     = regexp.MustCompile(`^[0-9a-f]{7,64}$`)
	// A suffix naming a pre-release is part of the version; a suffix naming a
	// base system or a build flavour is not.
	preRelease = regexp.MustCompile(`(?i)^[-._+]?(rc|beta|alpha|pre|preview|dev|nightly|snapshot)([0-9.+_-]|$)`)
	variant    = regexp.MustCompile(`(?i)^[-_](alpine|bookworm|trixie|bullseye|buster|forky|sid|jammy|noble|focal|debian|ubuntu|slim|fpm|apache|openssl|management|distroless|scratch|ubi|linux)`)
)

const maxVersionLength = 64

// Normalize reads a version an image states. It returns "" for what is not one:
// a branch name, "latest", a commit hash.
func Normalize(raw string) string {
	v := strings.TrimSpace(raw)
	v = strings.TrimPrefix(v, "refs/tags/")
	if len(v) > 1 && (v[0] == 'v' || v[0] == 'V') && isDigit(v[1]) {
		v = v[1:]
	}
	if v == "" || len(v) > maxVersionLength || !isDigit(v[0]) || strings.ContainsAny(v, " \t\n/:@") {
		return ""
	}
	if shaPattern.MatchString(v) && strings.ContainsAny(v, "abcdef") {
		return ""
	}
	core := versionPattern.FindString(v)
	if loc := variant.FindStringIndex(v[len(core):]); loc != nil {
		return core
	}
	return v
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

type parsedTag struct {
	version string
	numbers []int
	// bare is a tag that is the version and nothing else.
	bare bool
}

// parseTag reads a tag naming a version ("v5.4.1", "16.16-alpine").
func parseTag(tag string) (parsedTag, bool) {
	t := tag
	if len(t) > 1 && (t[0] == 'v' || t[0] == 'V') {
		t = t[1:]
	}
	core := versionPattern.FindString(t)
	if core == "" {
		return parsedTag{}, false
	}
	suffix := t[len(core):]
	// "4cf8e1" starts with a digit and is a commit hash.
	if suffix != "" && !strings.ContainsRune("-._+", rune(suffix[0])) {
		return parsedTag{}, false
	}
	p := parsedTag{version: core, numbers: numbers(core), bare: suffix == ""}
	if preRelease.MatchString(suffix) {
		p.version = t
	}
	return p, true
}

func numbers(core string) []int {
	var out []int
	for _, part := range strings.Split(core, ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			return out
		}
		out = append(out, n)
	}
	return out
}

// IsFixedTag reports whether a tag names one release (x.y.z) and is not
// expected to move.
func IsFixedTag(tag string) bool {
	p, ok := parseTag(tag)
	return ok && len(p.numbers) >= 3
}

// Compare orders two versions by their numbers. ok is false when they cannot be
// ordered: one is not a version, or they only differ by their suffix.
func Compare(a, b string) (result int, ok bool) {
	a, b = Normalize(a), Normalize(b)
	if a == "" || b == "" {
		return 0, false
	}
	coreA, coreB := versionPattern.FindString(a), versionPattern.FindString(b)
	if c := compareNumbers(numbers(coreA), numbers(coreB)); c != 0 {
		return c, true
	}
	return 0, strings.EqualFold(a[len(coreA):], b[len(coreB):])
}

// compareNumbers treats a missing number as zero: 1.2 equals 1.2.0.
func compareNumbers(a, b []int) int {
	for i := 0; i < max(len(a), len(b)); i++ {
		var x, y int
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			if x > y {
				return 1
			}
			return -1
		}
	}
	return 0
}

// preferTag orders two tags naming the same image: the more precise one, then
// the one without suffix, then the highest.
func preferTag(a, b parsedTag) bool {
	if len(a.numbers) != len(b.numbers) {
		return len(a.numbers) > len(b.numbers)
	}
	if a.bare != b.bare {
		return a.bare
	}
	if c := compareNumbers(a.numbers, b.numbers); c != 0 {
		return c > 0
	}
	return a.version < b.version
}

// BestTagVersion is the most precise version among the tags of one image. A tag
// of a single number ("1") is a channel, never a version.
func BestTagVersion(tags []string) string {
	var best parsedTag
	found := false
	for _, tag := range tags {
		p, ok := parseTag(tag)
		if !ok || len(p.numbers) < 2 {
			continue
		}
		if !found || preferTag(p, best) {
			best, found = p, true
		}
	}
	return best.version
}
