package dockerversions

import (
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/registry"
)

// ReleaseIndex finds the release of an image by name and digest, however the
// name was written.
type ReleaseIndex map[string]models.ImageRelease

func IndexReleases(releases []models.ImageRelease) ReleaseIndex {
	idx := ReleaseIndex{}
	for _, r := range releases {
		idx[r.Repository+"@"+r.Digest] = r
	}
	return idx
}

func (idx ReleaseIndex) Get(image, digest string) (models.ImageRelease, bool) {
	ref, err := registry.ParseRef(image)
	if err != nil || digest == "" {
		return models.ImageRelease{}, false
	}
	r, ok := idx[ref.String()+"@"+registry.TrimDigest(digest)]
	return r, ok
}
