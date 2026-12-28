package dockerref

import (
	"slices"
	"testing"
)

func TestRepoDigests(t *testing.T) {
	both := []string{"mirror.lan/redis@sha256:aa", "redis@sha256:cc", "redis@sha256:bb"}
	for name, c := range map[string]struct {
		image   string
		digests []string
		want    []string
	}{
		"own repository only, sorted":   {"redis", both, []string{"sha256:bb", "sha256:cc"}},
		"spelled with the Hub host":     {"docker.io/library/redis", both, []string{"sha256:bb", "sha256:cc"}},
		"the mirror":                    {"mirror.lan/redis", both, []string{"sha256:aa"}},
		"single digest of another name": {"retagged", []string{"redis@sha256:aa"}, []string{"sha256:aa"}},
		"several foreign digests":       {"retagged", both, nil},
		"built on the machine":          {"web-app", nil, nil},
	} {
		if got := RepoDigests(c.image, c.digests); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
