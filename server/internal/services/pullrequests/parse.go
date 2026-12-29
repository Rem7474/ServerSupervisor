package pullrequests

// What a Dependabot pull request updates, read from its branch, title, text and
// commit message. Nothing here judges whether an update is safe.

import (
	"regexp"
	"strconv"
	"strings"
)

// ecosystems names the package managers as Dependabot writes them in a branch.
var ecosystems = map[string]string{
	"npm_and_yarn": "npm", "go_modules": "go", "github_actions": "actions", "docker": "docker",
	"docker_compose": "docker", "pip": "pip", "uv": "pip", "cargo": "rust", "composer": "composer",
	"bundler": "rubygems", "maven": "maven", "gradle": "maven", "nuget": "nuget", "submodules": "submodules",
	"terraform": "terraform", "elm": "elm", "hex": "hex", "pub": "pub", "swift": "swift",
	"devcontainers": "devcontainers", "helm": "helm", "bun": "npm",
}

const (
	maxUpdates = 200
	maxPackage = 255
	maxVersion = 120
)

// Update is one package a pull request moves. An empty version is unknown.
type Update struct {
	Ecosystem, Package, From, To, Scope string
}

var (
	// "Bumps [name](url) from 1.0 to 1.1." and "Updates `name` from 1.0 to 1.1".
	movePattern = regexp.MustCompile("(?m)^(?:Bumps|Updates) (?:the requirements on )?" +
		"(?:\\[([^\\]\n]+)\\]\\([^)\n]*\\)|`([^`\n]+)`|([^\\s\\[\\]`|]+)) from (\\S+) to (\\S+)")
	// "| [name](url) | `1.0` | `1.1` |"
	tablePattern = regexp.MustCompile("(?m)^\\| (?:\\[([^\\]\n]+)\\]\\([^)\n]*\\)|`?([^|`\n]+?)`?) \\| `([^`\n]+)` \\| `([^`\n]+)` \\|")
	titlePattern = regexp.MustCompile(`(?i)\b(?:bump|update) (\S+) (?:requirement )?from (\S+) to (\S+)`)
	// "with 13 updates", of a grouped pull request.
	countPattern = regexp.MustCompile(`with (\d+) updates?\b`)
	// The metadata block of the commit message.
	metaPattern = regexp.MustCompile(`(?m)^- dependency-name: "?([^"\n]+?)"?\n((?:  [a-z-]+: .*\n?)+)`)
	metaLine    = regexp.MustCompile(`(?m)^  (dependency-type|dependency-version): "?([^"\n]+?)"?$`)
)

// IsDependabot reports whether a pull request was opened by Dependabot.
func IsDependabot(author string, bot bool) bool {
	return bot && (author == "dependabot" || author == "dependabot[bot]")
}

func ecosystemOf(branch string) string {
	rest, ok := strings.CutPrefix(branch, "dependabot")
	if !ok || len(rest) < 2 {
		return ""
	}
	// The separator is configurable: "/" by default.
	rest, sep := rest[1:], rest[:1]
	for name, eco := range ecosystems {
		if strings.HasPrefix(rest, name+sep) {
			return eco
		}
	}
	return ""
}

// withoutDetails removes the folded sections: they quote the release notes of
// the packages, which name other versions. A section cut before its end is
// removed to the end.
func withoutDetails(body string) string {
	var out strings.Builder
	depth := 0
	for body != "" {
		open, end := strings.Index(body, "<details>"), strings.Index(body, "</details>")
		switch {
		case open >= 0 && (end < 0 || open < end):
			if depth == 0 {
				out.WriteString(body[:open])
			}
			depth++
			body = body[open+len("<details>"):]
		case end >= 0:
			if depth == 0 {
				out.WriteString(body[:end])
			}
			depth = max(depth-1, 0)
			body = body[end+len("</details>"):]
		default:
			if depth == 0 {
				out.WriteString(body)
			}
			body = ""
		}
	}
	return out.String()
}

// version drops what surrounds a version in a sentence.
func version(s string) string {
	return strings.Trim(strings.TrimRight(s, ".,:;"), "`")
}

// ParseUpdates reads the packages of a Dependabot pull request. complete is
// false when some of them could not be read.
func ParseUpdates(branch, title, body, commit string) (updates []Update, complete bool) {
	eco := ecosystemOf(branch)
	seen := map[string]int{}
	add := func(name, from, to string) {
		name, from, to = strings.TrimSpace(name), version(from), version(to)
		if name == "" || to == "" || len(name) > maxPackage || len(from) > maxVersion || len(to) > maxVersion ||
			len(updates) >= maxUpdates {
			return
		}
		// The same package may move differently in two directories.
		key := name + "\x00" + from + "\x00" + to
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = len(updates)
		updates = append(updates, Update{Ecosystem: eco, Package: name, From: from, To: to, Scope: "unknown"})
	}

	text := withoutDetails(strings.ReplaceAll(body, "\r\n", "\n"))
	for _, m := range movePattern.FindAllStringSubmatch(text, -1) {
		add(m[1]+m[2]+m[3], m[4], m[5])
	}
	for _, m := range tablePattern.FindAllStringSubmatch(text, -1) {
		add(m[1]+m[2], m[3], m[4])
	}
	if len(updates) == 0 {
		if m := titlePattern.FindStringSubmatch(title); m != nil {
			add(m[1], m[2], m[3])
		}
	}

	named := map[string]bool{}
	for _, u := range updates {
		named[u.Package] = true
	}
	for _, m := range metaPattern.FindAllStringSubmatch(strings.ReplaceAll(commit, "\r\n", "\n"), -1) {
		meta := map[string]string{}
		for _, line := range metaLine.FindAllStringSubmatch(m[2], -1) {
			meta[line[1]] = line[2]
		}
		scope := scopeOf(meta["dependency-type"])
		if !named[m[1]] {
			// Only the text gives the version left behind.
			add(m[1], "", meta["dependency-version"])
			named[m[1]] = true
		}
		for i := range updates {
			if updates[i].Package == m[1] {
				updates[i].Scope = scope
			}
		}
	}

	complete = len(updates) > 0
	announced := countPattern.FindStringSubmatch(title)
	if announced == nil {
		announced = countPattern.FindStringSubmatch(text)
	}
	if announced != nil {
		if n, err := strconv.Atoi(announced[1]); err == nil && len(named) < n {
			complete = false
		}
	}
	return updates, complete
}

func scopeOf(dependencyType string) string {
	switch dependencyType {
	case "direct:production":
		return "production"
	case "direct:development":
		return "development"
	case "indirect":
		return "indirect"
	}
	return "unknown"
}
