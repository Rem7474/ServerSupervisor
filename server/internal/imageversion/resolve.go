// Package imageversion holds every rule about the version of a container image:
// which one an image states, and whether the installed image is the published
// one. Pure functions, no I/O.
package imageversion

import (
	"path"
	"regexp"
	"strings"
)

// RulesVersion changes whenever Resolve may answer differently for the same
// image: stored results of another version are computed again.
const RulesVersion = 1

// Where a version was read.
const (
	SourceVariable  = "variable"
	SourceLabel     = "label"
	SourceDigestTag = "digest_tag"
	SourceTag       = "tag"
)

// Why no version was found.
const (
	ReasonNoVersion   = "no_version_stated"
	ReasonBaseVersion = "base_image_version"
)

const (
	labelVersion = "org.opencontainers.image.version"
	labelSchema  = "org.label-schema.version"
	labelTitle   = "org.opencontainers.image.title"
	labelRefName = "org.opencontainers.image.ref.name"
	labelSource  = "org.opencontainers.image.source"
)

// Facts is what is known about one image.
type Facts struct {
	// Repository is the path of the image ("library/redis", "org/app"), with or
	// without its registry host.
	Repository string
	// Tag the container runs, or the tag followed on the registry.
	Tag         string
	Labels      map[string]string
	Annotations map[string]string
	Env         map[string]string
	// DigestTags are the tags verified to name this very image.
	DigestTags []string
}

// Result is the readable version of an image, or why there is none.
type Result struct {
	Version string
	Source  string
	Reason  string
}

func repoPath(repository string) string {
	repository, _, _ = strings.Cut(repository, "@")
	if host, rest, ok := strings.Cut(repository, "/"); ok && (strings.ContainsAny(host, ".:") || host == "localhost") {
		repository = rest
	}
	if repository != "" && !strings.Contains(repository, "/") {
		repository = "library/" + repository
	}
	return strings.ToLower(repository)
}

// Resolve gives the version of an image: the first valid answer of the
// application's own variable, the version label, a tag naming the same image,
// the full version in the tag.
func Resolve(f Facts) Result {
	repo := repoPath(f.Repository)
	if v := variableVersion(repo, f.Env); v != "" {
		return Result{Version: v, Source: SourceVariable}
	}

	inherited := false
	own := ownLabels(repo, f.Labels)
	for _, c := range labelCandidates(f) {
		if c.annotation || own || hasTag(f.DigestTags, c.version) {
			return Result{Version: c.version, Source: SourceLabel}
		}
		inherited = true
	}
	if v := BestTagVersion(f.DigestTags); v != "" {
		return Result{Version: v, Source: SourceDigestTag}
	}
	if IsFixedTag(f.Tag) {
		p, _ := parseTag(f.Tag)
		return Result{Version: p.version, Source: SourceTag}
	}
	if inherited {
		return Result{Reason: ReasonBaseVersion}
	}
	return Result{Reason: ReasonNoVersion}
}

// Candidates are the versions the image states whose tag is worth looking up on
// the registry, own statement first.
func Candidates(f Facts) []string {
	var out []string
	add := func(v string) {
		for _, known := range out {
			if known == v {
				return
			}
		}
		out = append(out, v)
	}
	if v := variableVersion(repoPath(f.Repository), f.Env); v != "" {
		add(v)
	}
	for _, c := range labelCandidates(f) {
		add(c.version)
	}
	return out
}

func hasTag(tags []string, version string) bool {
	for _, t := range tags {
		if Normalize(t) == version {
			return true
		}
	}
	return false
}

type candidate struct {
	version string
	// annotation of this image's index: unlike a label, never inherited.
	annotation bool
}

func labelCandidates(f Facts) []candidate {
	var out []candidate
	for _, c := range []struct {
		raw        string
		annotation bool
	}{{f.Labels[labelVersion], false}, {f.Annotations[labelVersion], true}, {f.Labels[labelSchema], false}} {
		if v := Normalize(c.raw); v != "" {
			out = append(out, candidate{version: v, annotation: c.annotation})
		}
	}
	return out
}

// variables names the variable carrying the application's version for the
// images whose name does not lead to it.
var variables = []struct {
	repository string // exact path, or "*/name"
	variable   string
}{
	{"jc21/nginx-proxy-manager", "NPM_BUILD_VERSION"},
	{"*/aio-nextcloud", "NEXTCLOUD_VERSION"},
	{"library/postgres", "PG_VERSION"},
	{"*/aio-postgresql", "PG_VERSION"},
	{"*/aio-redis", "REDIS_VERSION"},
	{"*/aio-apache", "HTTPD_VERSION"},
}

func variableVersion(repo string, env map[string]string) string {
	for _, v := range variables {
		if v.repository == repo || (strings.HasPrefix(v.repository, "*/") && path.Base(repo) == v.repository[2:]) {
			raw := env[v.variable]
			if v.variable == "PG_VERSION" {
				// Debian packages: "16.6-1.pgdg120+1".
				raw, _, _ = strings.Cut(raw, "-")
			}
			if out := Normalize(raw); out != "" {
				return out
			}
		}
	}

	// <NAME>_VERSION where NAME is the image or its publisher: PHP_VERSION or
	// NODE_VERSION only count for the php and node images themselves.
	namespace, name := path.Split(repo)
	for _, wanted := range []string{compact(name), compact(namespace)} {
		if wanted == "" || wanted == "library" || wanted == "app" {
			continue
		}
		for key, value := range env {
			prefix, ok := strings.CutSuffix(key, "_VERSION")
			if ok && compact(prefix) == wanted {
				if out := Normalize(value); out != "" {
					return out
				}
			}
		}
	}
	return Normalize(env["APP_VERSION"])
}

var separators = regexp.MustCompile(`[^a-z0-9]+`)

func compact(s string) string { return separators.ReplaceAllString(strings.ToLower(s), "") }

// generic words say nothing about which application an image is.
var generic = map[string]bool{
	"server": true, "app": true, "web": true, "api": true, "docker": true, "image": true, "images": true,
	"php": true, "nginx": true, "fpm": true, "apache": true, "base": true, "official": true, "linux": true,
	"unprivileged": true, "alpine": true, "debian": true, "ubuntu": true, "library": true, "container": true,
	"oci": true, "com": true, "org": true, "io": true, "net": true, "github": true, "gitlab": true,
	"ghcr": true, "quay": true, "the": true, "for": true, "with": true, "service": true, "http": true,
	"https": true, "www": true, "all": true, "one": true, "in": true,
}

// words are the significant words of a text, plus each pair of neighbours so
// that "Bar Assistant" meets "barassistant".
func words(s string) map[string]bool {
	out := map[string]bool{}
	previous := ""
	for _, w := range separators.Split(strings.ToLower(s), -1) {
		if w == "" {
			continue
		}
		if len(w) > 1 && !generic[w] {
			out[w] = true
		}
		if previous != "" {
			out[previous+w] = true
		}
		previous = w
	}
	return out
}

func repoWords(repo string) map[string]bool {
	out := map[string]bool{}
	for _, segment := range strings.Split(repo, "/") {
		if segment == "library" {
			continue
		}
		for w := range words(segment) {
			out[w] = true
		}
		if c := compact(segment); c != "" && !generic[c] {
			out[c] = true
		}
	}
	return out
}

func shares(a, b map[string]bool) bool {
	for w := range a {
		if b[w] {
			return true
		}
	}
	return false
}

// channels are reference names that say which branch was built, not what.
var channels = map[string]bool{"main": true, "master": true, "latest": true, "stable": true, "release": true, "edge": true, "dev": true, "nightly": true}

// ownLabels tells whether the labels describe this image. An image keeps the
// labels of the image it is built on: when the title names another image, the
// version label is that one's.
func ownLabels(repo string, labels map[string]string) bool {
	var names []string
	for _, key := range []string{labelTitle, labelRefName} {
		value := strings.TrimSpace(labels[key])
		if value == "" || (key == labelRefName && (channels[strings.ToLower(value)] || Normalize(value) != "")) {
			continue
		}
		names = append(names, value)
	}
	if len(names) == 0 {
		return true
	}
	mine := repoWords(repo)
	source := words(labels[labelSource])
	for _, name := range names {
		// An image whose name is made of generic words only ("library/nginx").
		if compact(name) == compact(path.Base(repo)) {
			return true
		}
		title := words(name)
		// The source address vouches for the title only when it names this
		// repository too: a base image sets both, and both are inherited.
		if shares(title, mine) || (shares(source, mine) && shares(title, source)) {
			return true
		}
	}
	return false
}
