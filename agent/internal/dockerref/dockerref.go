// Package dockerref reads the image references Docker gives.
package dockerref

import (
	"slices"
	"strings"
)

// maxDigests bounds what is reported for one image.
const maxDigests = 8

// repository removes what does not change which repository a name designates:
// "docker.io/library/redis" and "redis" are one.
func repository(name string) string {
	for _, host := range []string{"docker.io/", "index.docker.io/", "registry-1.docker.io/"} {
		if rest, ok := strings.CutPrefix(name, host); ok {
			name = rest
			break
		}
	}
	return strings.TrimPrefix(name, "library/")
}

// RepoDigests picks, among the RepoDigests of an image ("repo@sha256:…"), those
// under which image's own repository published it, sorted. An image copied to
// several repositories has one for each, and another repository's digest would
// make it look out of date. When none matches and the image has a single one,
// that one is returned.
func RepoDigests(image string, repoDigests []string) []string {
	wanted := repository(image)
	var all, matching []string
	for _, d := range repoDigests {
		repo, sum, ok := strings.Cut(d, "@")
		if !ok || !strings.HasPrefix(sum, "sha256:") {
			continue
		}
		all = append(all, sum)
		if repository(repo) == wanted {
			matching = append(matching, sum)
		}
	}
	if len(matching) == 0 {
		if slices.Sort(all); len(slices.Compact(all)) != 1 {
			return nil
		}
		matching = all[:1]
	}
	slices.Sort(matching)
	matching = slices.Compact(matching)
	return matching[:min(len(matching), maxDigests)]
}
