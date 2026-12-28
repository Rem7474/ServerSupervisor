package imageversion

import (
	"strings"

	"github.com/serversupervisor/server/internal/models"
)

// Installed is the image a container runs.
type Installed struct {
	// Tag the container was started from.
	Tag string
	// Digests under which the repository published this image; an agent may
	// report several, any of them identifies it.
	Digests []string
	Version string
	Source  string
}

// Published is the image the registry currently serves under the followed tag.
type Published struct {
	Digest          string
	PlatformDigests []string
	Version         string
}

func digestKey(d string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(d)), "sha256:")
}

// SameImage tells whether one of the digests is the published image, or one of
// the platform images the published index points to.
func SameImage(installed []string, latest Published) bool {
	published := map[string]bool{digestKey(latest.Digest): true}
	for _, d := range latest.PlatformDigests {
		published[digestKey(d)] = true
	}
	delete(published, "")
	for _, d := range installed {
		if published[digestKey(d)] {
			return true
		}
	}
	return false
}

// Verdict compares the installed image with the published one. Digests decide;
// versions only tell a rebuild from an update, or stand in when the installed
// image has no digest. Identical tag names never prove anything.
func Verdict(installed Installed, latest Published) string {
	if digestKey(latest.Digest) == "" {
		return models.VersionStatusUnknown
	}
	order, comparable := Compare(installed.Version, latest.Version)

	known := false
	for _, d := range installed.Digests {
		known = known || digestKey(d) != ""
	}
	if known {
		switch {
		case SameImage(installed.Digests, latest):
			return models.VersionStatusUpToDate
		case comparable && order != 0:
			return models.VersionStatusUpdateAvailable
		case comparable || IsFixedTag(installed.Tag):
			return models.VersionStatusRebuilt
		default:
			return models.VersionStatusUpdateAvailable
		}
	}

	switch {
	case !comparable || order > 0:
		return models.VersionStatusUnknown
	case order < 0:
		return models.VersionStatusUpdateAvailable
	case installed.Source == SourceTag:
		return models.VersionStatusUnknown
	default:
		return models.VersionStatusUpToDate
	}
}
