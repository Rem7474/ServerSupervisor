// Package registry is a read-only OCI distribution client. It knows how to talk
// to a registry and nothing about versions: which tag or label says what is
// decided by package imageversion.
package registry

import (
	"fmt"
	"regexp"
	"strings"
)

// DockerHub is the API host every spelling of Docker Hub resolves to.
const DockerHub = "registry-1.docker.io"

// Ref names a repository: the API host and the path under /v2/.
type Ref struct {
	Registry   string
	Repository string
}

// String is the canonical form, the one stored and compared.
func (r Ref) String() string { return r.Registry + "/" + r.Repository }

var (
	hostPattern = regexp.MustCompile(`^(\[[0-9a-fA-F:]+\]|[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?)(:[0-9]{1,5})?$`)
	// Repository and tag come from the machines and end up in a URL: nothing
	// that could change the path or add a query may pass.
	repoPattern   = regexp.MustCompile(`^[a-z0-9]+([._-]+[a-z0-9]+)*(/[a-z0-9]+([._-]+[a-z0-9]+)*)*$`)
	tagPattern    = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,127}$`)
	digestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// HostAlias maps the spellings of Docker Hub onto its API host and lowercases
// the rest.
func HostAlias(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	switch host {
	case "docker.io", "index.docker.io", "registry.docker.io", "registry.hub.docker.com", "hub.docker.com":
		return DockerHub
	}
	return host
}

// ParseRef reads an image name without tag or digest: "redis",
// "docker.io/library/redis" and "index.docker.io/redis" are one repository.
func ParseRef(image string) (Ref, error) {
	image = strings.TrimSpace(image)
	name, digest, pinned := strings.Cut(image, "@")
	if pinned && !digestPattern.MatchString(digest) {
		return Ref{}, fmt.Errorf("invalid image reference %q", image)
	}
	if i := strings.LastIndex(name, ":"); i > strings.LastIndex(name, "/") {
		name = name[:i]
	}
	host, repo, found := strings.Cut(name, "/")
	if !found || (!strings.ContainsAny(host, ".:") && host != "localhost") {
		host, repo = DockerHub, name
	}
	host = HostAlias(host)
	if host == DockerHub && repo != "" && !strings.Contains(repo, "/") {
		repo = "library/" + repo
	}
	if !hostPattern.MatchString(host) || !repoPattern.MatchString(repo) {
		return Ref{}, fmt.Errorf("invalid image reference %q", image)
	}
	return Ref{Registry: host, Repository: repo}, nil
}

// NormalizeDigest returns a digest with its algorithm prefix, whether it was
// written with or without it.
func NormalizeDigest(digest string) string {
	digest = strings.ToLower(strings.TrimSpace(digest))
	if digest == "" || strings.Contains(digest, ":") {
		return digest
	}
	return "sha256:" + digest
}

// TrimDigest is the stored form of a digest: without the algorithm prefix.
func TrimDigest(digest string) string {
	return strings.TrimPrefix(NormalizeDigest(digest), "sha256:")
}

func validReference(reference string) bool {
	return tagPattern.MatchString(reference) || digestPattern.MatchString(reference)
}
