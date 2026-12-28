package ws

import (
	"context"
	"sort"
	"strings"
	"sync"

	"github.com/serversupervisor/server/internal/imageversion"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/registry"
	"github.com/serversupervisor/server/internal/safego"
	"github.com/serversupervisor/server/internal/services/dockerversions"
)

// buildVersionComparisons produces the version-badge rows of the dashboard,
// host and docker page snapshots: one per group of containers sharing a host,
// image, tag and digest. A group followed by a release tracker is compared with
// what the tracker recorded (those rows carry the "see the tracker" and "run"
// actions), the others with the published image of their reference.
//
// The version rules are internal/imageversion; this file only gathers what is
// stored and lays out the rows.
func (h *WSHandler) buildVersionComparisons(ctx context.Context) ([]models.VersionComparison, error) {
	return h.buildVersionComparisonsInternal(ctx, "")
}

func (h *WSHandler) buildVersionComparisonsForHost(ctx context.Context, hostID string) ([]models.VersionComparison, error) {
	return h.buildVersionComparisonsInternal(ctx, hostID)
}

func (h *WSHandler) buildVersionComparisonsInternal(ctx context.Context, hostID string) ([]models.VersionComparison, error) {
	// The four reads are independent — fetch them concurrently so the slowest
	// (GetAllDockerContainers / GetDockerContainers) dominates instead of the sum.
	var (
		trackers      []models.ReleaseTracker
		trackersErr   error
		containers    []models.DockerContainer
		containersErr error
		digestTagMap  map[string]string
		imageVersions []models.DockerImageVersion
	)
	var wg sync.WaitGroup
	wg.Add(4)
	go func() {
		defer wg.Done()
		defer safego.Recover(ctx, "ws.buildVersionComparisons.trackers")
		allTrackers, err := h.db.ListReleaseTrackers(ctx)
		trackersErr = err
		if err == nil {
			if hostID == "" {
				trackers = allTrackers
			} else {
				for _, t := range allTrackers {
					if t.HostID == hostID {
						trackers = append(trackers, t)
					}
				}
			}
		}
	}()
	go func() {
		defer wg.Done()
		defer safego.Recover(ctx, "ws.buildVersionComparisons.containers")
		if hostID == "" {
			containers, containersErr = h.db.GetAllDockerContainers(ctx)
		} else {
			containers, containersErr = h.db.GetDockerContainers(ctx, hostID)
		}
	}()
	go func() {
		defer wg.Done()
		defer safego.Recover(ctx, "ws.buildVersionComparisons.digestTagMap")
		digestTagMap, _ = h.db.GetAllTrackerTagDigests(ctx)
	}()
	go func() {
		defer wg.Done()
		defer safego.Recover(ctx, "ws.buildVersionComparisons.imageVersions")
		imageVersions, _ = h.db.ListDockerImageVersions(ctx)
	}()
	wg.Wait()

	if trackersErr != nil {
		return nil, trackersErr
	}
	if containersErr != nil {
		return nil, containersErr
	}

	releases, err := h.db.ListImageReleases(ctx, namedDigests(containers, trackers, imageVersions))
	if err != nil {
		return nil, err
	}
	in := comparisonInput{
		trackers: trackers, containers: containers, published: imageVersions,
		releases: dockerversions.IndexReleases(releases), history: digestTagMap,
	}
	return in.rows(), nil
}

// namedDigests are the digests whose releases the rows need.
func namedDigests(containers []models.DockerContainer, trackers []models.ReleaseTracker, published []models.DockerImageVersion) []string {
	seen := map[string]bool{}
	var out []string
	add := func(d string) {
		if d = registry.TrimDigest(d); d != "" && !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	for _, c := range containers {
		for _, d := range containerDigests(c) {
			add(d)
		}
	}
	for _, t := range trackers {
		add(t.LatestImageDigest)
	}
	for _, v := range published {
		add(v.LatestDigest)
	}
	return out
}

func containerDigests(c models.DockerContainer) []string {
	if c.ImageDigest == "" {
		return c.ImageDigests
	}
	return append([]string{c.ImageDigest}, c.ImageDigests...)
}

func normalizeTagForCompare(tag string) string {
	if tag == "" {
		return "latest"
	}
	return tag
}

// containerGroup is the containers one row describes.
type containerGroup struct {
	container models.DockerContainer // representative
	count     int
}

// containerGroups groups containers by (host, image, tag, digest), ordered: the
// WS layer hashes the snapshot to suppress unchanged pushes.
func containerGroups(containers []models.DockerContainer) []containerGroup {
	groups := map[string]*containerGroup{}
	var order []string
	for _, c := range containers {
		if c.Image == "" {
			continue
		}
		key := strings.Join([]string{c.HostID, c.Image, normalizeTagForCompare(c.ImageTag), c.ImageDigest}, "|")
		if g, ok := groups[key]; ok {
			g.count++
			continue
		}
		groups[key] = &containerGroup{container: c, count: 1}
		order = append(order, key)
	}
	sort.Strings(order)
	out := make([]containerGroup, 0, len(order))
	for _, key := range order {
		out = append(out, *groups[key])
	}
	return out
}

type comparisonInput struct {
	trackers   []models.ReleaseTracker
	containers []models.DockerContainer
	published  []models.DockerImageVersion
	releases   dockerversions.ReleaseIndex
	// history maps "tracker|digest" to the version a tracker recorded for it.
	history map[string]string
}

// target is the published image a group is compared with.
type target struct {
	digest string
	// tag is the registry tag recorded with the digest.
	tag string
}

func (in comparisonInput) rows() []models.VersionComparison {
	groups := containerGroups(in.containers)
	covered := make([]bool, len(groups))
	var out []models.VersionComparison

	for _, tracker := range in.trackers {
		if tracker.DockerImage == "" || tracker.LastReleaseTag == "" {
			continue
		}
		releaseURL := ""
		if tracker.LastExecution != nil {
			releaseURL = tracker.LastExecution.ReleaseURL
		}
		decorate := func(row models.VersionComparison) models.VersionComparison {
			row.TrackerID, row.CustomTaskID, row.ReleaseURL = tracker.ID, tracker.CustomTaskID, releaseURL
			row.RepoOwner, row.RepoName = tracker.RepoOwner, tracker.RepoName
			row.HostID, row.Hostname = tracker.HostID, tracker.HostName
			// The recorded tag stands in for a version nothing states: a manual
			// run needs to know what it would deploy.
			if row.LatestVersion == "" {
				row.LatestVersion = tracker.LastReleaseTag
			}
			return row
		}

		matched := false
		for i, g := range groups {
			c := g.container
			if c.HostID != tracker.HostID || (c.Image != tracker.DockerImage && c.Image+":"+c.ImageTag != tracker.DockerImage) {
				continue
			}
			matched, covered[i] = true, true
			history := in.history[tracker.ID+"|"+registry.TrimDigest(c.ImageDigest)]
			out = append(out, decorate(in.compare(g, target{digest: tracker.LatestImageDigest, tag: tracker.LastReleaseTag}, history)))
		}
		if !matched {
			latest, built := in.latest(tracker.DockerImage, target{digest: tracker.LatestImageDigest, tag: tracker.LastReleaseTag})
			out = append(out, decorate(models.VersionComparison{
				DockerImage: tracker.DockerImage, LatestVersion: latest.Version,
				Status: models.VersionStatusUnknown, LatestBuiltAt: built.BuiltAt,
			}))
		}
	}

	published := map[string]models.DockerImageVersion{}
	for _, v := range in.published {
		published[v.Image+"|"+normalizeTagForCompare(v.ImageTag)] = v
	}
	for i, g := range groups {
		if covered[i] {
			continue
		}
		c := g.container
		v, checked := published[c.Image+"|"+normalizeTagForCompare(c.ImageTag)]
		row := in.compare(g, target{digest: v.LatestDigest, tag: v.LatestTag}, "")
		row.HostID, row.Hostname = c.HostID, c.Hostname
		if row.Status == models.VersionStatusUnknown {
			row.UnknownReason = v.UnknownReason
			if !checked {
				row.UnknownReason = models.UnknownReasonNotChecked
			}
		}
		out = append(out, row)
	}
	return out
}

// latest describes the published image: its version is the one read from the
// image, or else the registry tag when that names one.
func (in comparisonInput) latest(image string, t target) (imageversion.Published, models.ImageRelease) {
	rel, _ := in.releases.Get(image, t.digest)
	version := rel.Version
	if version == "" {
		version = imageversion.BestTagVersion([]string{t.tag})
	}
	return imageversion.Published{Digest: t.digest, PlatformDigests: rel.PlatformDigests, Version: version}, rel
}

// installed describes the image a container runs. Its version comes from the
// image behind its digest, else from the published one when it is the same,
// else from what a tracker recorded, else from the container itself.
func (in comparisonInput) installed(c models.DockerContainer, latest imageversion.Published, latestRel models.ImageRelease, history string) (imageversion.Installed, models.ImageRelease) {
	out := imageversion.Installed{Tag: normalizeTagForCompare(c.ImageTag), Digests: containerDigests(c)}
	for _, d := range out.Digests {
		if rel, ok := in.releases.Get(c.Image, d); ok && rel.Version != "" {
			out.Version, out.Source = rel.Version, rel.Source
			return out, rel
		}
	}
	var rel models.ImageRelease
	if imageversion.SameImage(out.Digests, latest) {
		rel = latestRel
		if latest.Version != "" {
			out.Version, out.Source = latest.Version, imageversion.SourceDigestTag
			return out, rel
		}
	}
	if v := imageversion.BestTagVersion([]string{history}); v != "" {
		out.Version, out.Source = v, imageversion.SourceDigestTag
		return out, rel
	}
	repository := c.Image
	if ref, err := registry.ParseRef(c.Image); err == nil {
		repository = ref.String()
	}
	found := imageversion.Resolve(imageversion.Facts{Repository: repository, Tag: out.Tag, Labels: c.Labels, Env: c.EnvVars})
	out.Version, out.Source = found.Version, found.Source
	return out, rel
}

func (in comparisonInput) compare(g containerGroup, t target, history string) models.VersionComparison {
	c := g.container
	latest, latestRel := in.latest(c.Image, t)
	installed, installedRel := in.installed(c, latest, latestRel, history)
	status := imageversion.Verdict(installed, latest)
	return models.VersionComparison{
		DockerImage:     c.Image,
		ImageTag:        installed.Tag,
		ImageDigest:     c.ImageDigest,
		ContainerCount:  g.count,
		RunningVersion:  installed.Version,
		LatestVersion:   latest.Version,
		Status:          status,
		IsUpToDate:      status == models.VersionStatusUpToDate,
		UpdateConfirmed: status == models.VersionStatusUpdateAvailable && c.ImageDigest != "" && t.digest != "",
		RunningBuiltAt:  installedRel.BuiltAt,
		LatestBuiltAt:   latestRel.BuiltAt,
	}
}
