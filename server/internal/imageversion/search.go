package imageversion

import (
	"sort"
	"strings"
)

// SearchOrder picks, among the tags of a repository, those worth comparing with
// the image followed as tag: the same release line and build flavour first, the
// newest first, at most limit.
func SearchOrder(tags []string, tag string, limit int) []string {
	// "16-alpine" follows the 16 line in its alpine flavour, "alpine" the alpine
	// flavour, "latest" the plain tags.
	var line []int
	flavour := ""
	if p, ok := parseTag(tag); ok {
		line = p.numbers
		t := strings.TrimLeft(tag, "vV")
		flavour = t[len(versionPattern.FindString(t)):]
	} else if !channels[strings.ToLower(tag)] {
		flavour = "-" + tag
	}

	type entry struct {
		name    string
		parsed  parsedTag
		matches bool
	}
	var entries []entry
	for _, name := range tags {
		p, ok := parseTag(name)
		if !ok || len(p.numbers) < 2 || !onLine(p.numbers, line) {
			continue
		}
		matches := p.bare
		if flavour != "" {
			matches = strings.Contains(name, flavour)
		}
		entries = append(entries, entry{name: name, parsed: p, matches: matches})
	}
	sort.Slice(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.matches != b.matches {
			return a.matches
		}
		if c := compareNumbers(a.parsed.numbers, b.parsed.numbers); c != 0 {
			return c > 0
		}
		if preferTag(a.parsed, b.parsed) != preferTag(b.parsed, a.parsed) {
			return preferTag(a.parsed, b.parsed)
		}
		return a.name < b.name
	})
	out := make([]string, 0, min(limit, len(entries)))
	for _, e := range entries {
		if len(out) == limit {
			break
		}
		out = append(out, e.name)
	}
	return out
}

func onLine(version, line []int) bool {
	if len(line) > len(version) {
		return false
	}
	for i, n := range line {
		if version[i] != n {
			return false
		}
	}
	return true
}

// TagFor returns the tag, among those naming one image, that reads as version;
// the bare one when there is one.
func TagFor(version string, tags []string) string {
	out := ""
	for _, name := range tags {
		p, ok := parseTag(name)
		if version == "" || !ok || (p.version != version && Normalize(name) != version) {
			continue
		}
		if p.bare {
			return name
		}
		if out == "" {
			out = name
		}
	}
	return out
}
