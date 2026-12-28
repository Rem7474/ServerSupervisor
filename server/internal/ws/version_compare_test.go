package ws

import (
	"context"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/services/dockerversions"
	"github.com/serversupervisor/server/internal/testutil"
)

func byImage(rows []models.VersionComparison) map[string]models.VersionComparison {
	out := make(map[string]models.VersionComparison, len(rows))
	for _, r := range rows {
		out[r.HostID+"|"+r.DockerImage] = r
	}
	return out
}

const vcRepo = "registry-1.docker.io/library/"

func published(image, digest, tag string) models.DockerImageVersion {
	return models.DockerImageVersion{Image: image, ImageTag: "latest", LatestDigest: digest, LatestTag: tag}
}

func running(host, image, digest string) models.DockerContainer {
	c := models.DockerContainer{HostID: host, Hostname: "srv", Image: image, ImageTag: "latest"}
	if digest != "" {
		c.ImageDigest = "sha256:" + digest
	}
	return c
}

func release(image, digest, version string) models.ImageRelease {
	built := time.Date(2026, 8, 18, 0, 0, 0, 0, time.UTC)
	return models.ImageRelease{Repository: vcRepo + image, Digest: digest, Version: version, Source: "label", BuiltAt: &built}
}

func TestComparisonRowsVerdicts(t *testing.T) {
	in := comparisonInput{
		containers: []models.DockerContainer{
			running("h1", "uptodate", "same"), running("h1", "outdated", "old"), running("h1", "rebuilt", "r0"),
			running("h1", "private", "x"), running("h1", "uncached", "y"),
		},
		published: []models.DockerImageVersion{
			published("uptodate", "same", "2.0.0"), published("outdated", "new", "latest"), published("rebuilt", "r1", "latest"),
			{Image: "private", ImageTag: "latest", UnknownReason: models.UnknownReasonPrivateRegistry, LastError: "secret detail"},
		},
		releases: dockerversions.IndexReleases([]models.ImageRelease{
			release("outdated", "old", "4.0.0"), release("outdated", "new", "4.0.1"),
			release("rebuilt", "r0", "1.0.0"), release("rebuilt", "r1", "1.0.0"),
		}),
	}
	rows := byImage(in.rows())
	if len(rows) != 5 {
		t.Fatalf("got %d rows", len(rows))
	}
	if got := rows["h1|uptodate"]; got.Status != models.VersionStatusUpToDate || got.RunningVersion != "2.0.0" || !got.IsUpToDate {
		t.Errorf("same digest = %+v", got)
	}
	// The same tag name on both sides says nothing: the digests differ.
	got := rows["h1|outdated"]
	if got.Status != models.VersionStatusUpdateAvailable || !got.UpdateConfirmed || got.RunningVersion != "4.0.0" ||
		got.LatestVersion != "4.0.1" || got.RunningBuiltAt == nil || got.LatestBuiltAt == nil || got.ImageDigest != "sha256:old" {
		t.Errorf("other digest = %+v", got)
	}
	if got := rows["h1|rebuilt"]; got.Status != models.VersionStatusRebuilt || got.IsUpToDate || got.UpdateConfirmed {
		t.Errorf("republished version = %+v", got)
	}
	if got := rows["h1|private"]; got.Status != models.VersionStatusUnknown || got.UnknownReason != models.UnknownReasonPrivateRegistry {
		t.Errorf("private = %+v", got)
	}
	if got := rows["h1|uncached"]; got.Status != models.VersionStatusUnknown || got.UnknownReason != models.UnknownReasonNotChecked {
		t.Errorf("uncached = %+v", got)
	}
}

// Two containers of one reference may run two images: each gets its verdict.
func TestComparisonRowsGroupByDigest(t *testing.T) {
	in := comparisonInput{
		containers: []models.DockerContainer{
			running("h1", "nginx", "new"), running("h1", "nginx", "old"), running("h1", "nginx", "old"), running("h2", "nginx", "new"),
		},
		published: []models.DockerImageVersion{published("nginx", "new", "latest")},
	}
	rows := in.rows()
	if len(rows) != 3 {
		t.Fatalf("got %+v", rows)
	}
	if rows[0].ImageDigest != "sha256:new" || rows[0].Status != models.VersionStatusUpToDate ||
		rows[1].ContainerCount != 2 || rows[1].Status != models.VersionStatusUpdateAvailable {
		t.Errorf("rows = %+v", rows)
	}
	// Order is stable: the snapshot is hashed to suppress unchanged pushes.
	for range 20 {
		again := in.rows()
		for j := range again {
			if again[j].HostID != rows[j].HostID || again[j].ImageDigest != rows[j].ImageDigest {
				t.Fatal("order is not deterministic")
			}
		}
	}
}

func TestComparisonRowsOfTrackers(t *testing.T) {
	in := comparisonInput{
		trackers: []models.ReleaseTracker{
			{ID: "t1", HostID: "h1", HostName: "srv", DockerImage: "app", LastReleaseTag: "latest", LatestImageDigest: "new", CustomTaskID: "task"},
			{ID: "t2", HostID: "h1", DockerImage: "ghost", LastReleaseTag: "v9"},
			{ID: "t3", HostID: "h1", DockerImage: "nopoll"}, // never polled: no row
		},
		containers: []models.DockerContainer{running("h1", "app", "new"), running("h1", "app", "old")},
		published:  []models.DockerImageVersion{published("app", "other", "latest")},
		releases:   dockerversions.IndexReleases([]models.ImageRelease{release("app", "new", "2.0.0")}),
		history:    map[string]string{"t1|old": "1.4.0"},
	}
	rows := in.rows()
	if len(rows) != 3 {
		t.Fatalf("got %+v", rows)
	}
	if rows[0].TrackerID != "t1" || rows[0].Status != models.VersionStatusUpToDate || rows[0].RunningVersion != "2.0.0" || rows[0].CustomTaskID != "task" {
		t.Errorf("current container = %+v", rows[0])
	}
	if rows[1].Status != models.VersionStatusUpdateAvailable || rows[1].RunningVersion != "1.4.0" || rows[1].LatestVersion != "2.0.0" {
		t.Errorf("older container = %+v", rows[1])
	}
	if rows[2].TrackerID != "t2" || rows[2].ContainerCount != 0 || rows[2].LatestVersion != "v9" || rows[2].Status != models.VersionStatusUnknown {
		t.Errorf("tracker without container = %+v", rows[2])
	}
}

// A newer agent reports every digest of the repository; any of them counts.
func TestComparisonRowsWithSeveralDigests(t *testing.T) {
	several := running("h1", "nginx", "old")
	several.ImageDigests = []string{"sha256:old", "sha256:new"}
	in := comparisonInput{
		containers: []models.DockerContainer{several},
		published:  []models.DockerImageVersion{published("nginx", "new", "latest")},
	}
	if rows := in.rows(); rows[0].Status != models.VersionStatusUpToDate || rows[0].ImageDigest != "sha256:old" {
		t.Errorf("rows = %+v", rows)
	}
}

// Without a release, the version is read from the container itself, and its tag
// name alone never proves it up to date.
func TestComparisonRowsFromTheContainerAlone(t *testing.T) {
	labelled := running("h1", "org/app", "old")
	labelled.Labels = map[string]string{"org.opencontainers.image.version": "1.0.0"}
	pinned := running("h1", "pinned", "")
	pinned.ImageTag = "1.2.3"
	in := comparisonInput{
		containers: []models.DockerContainer{labelled, pinned},
		published: []models.DockerImageVersion{
			published("org/app", "new", "1.1.0"),
			{Image: "pinned", ImageTag: "1.2.3", LatestDigest: "d", LatestTag: "1.2.3"},
		},
	}
	rows := byImage(in.rows())
	if got := rows["h1|org/app"]; got.RunningVersion != "1.0.0" || got.LatestVersion != "1.1.0" || got.Status != models.VersionStatusUpdateAvailable {
		t.Errorf("labelled = %+v", got)
	}
	if got := rows["h1|pinned"]; got.Status != models.VersionStatusUnknown {
		t.Errorf("same tag name, no digest = %+v", got)
	}
}

func TestBuildVersionComparisons_Integration(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()

	h1 := &models.Host{ID: "host-vc-1", Name: "Host 1", Status: "online"}
	if err := db.RegisterHost(ctx, h1); err != nil {
		t.Fatalf("failed to create host 1: %v", err)
	}
	h2 := &models.Host{ID: "host-vc-2", Name: "Host 2", Status: "online"}
	if err := db.RegisterHost(ctx, h2); err != nil {
		t.Fatalf("failed to create host 2: %v", err)
	}

	_, err := db.CreateReleaseTracker(ctx, models.ReleaseTracker{
		Name:           "nginx",
		TrackerType:    "docker",
		HostID:         h1.ID,
		DockerImage:    "nginx",
		LastReleaseTag: "1.25",
	})
	if err != nil {
		t.Fatalf("failed to create tracker 1: %v", err)
	}

	_, err = db.CreateReleaseTracker(ctx, models.ReleaseTracker{
		Name:           "redis",
		TrackerType:    "docker",
		HostID:         h2.ID,
		DockerImage:    "redis",
		LastReleaseTag: "7.0",
	})
	if err != nil {
		t.Fatalf("failed to create tracker 2: %v", err)
	}

	err = db.UpsertDockerContainers(ctx, h1.ID, []models.DockerContainer{
		{ID: "c1", ContainerID: "cid1", HostID: h1.ID, Name: "web", Image: "nginx", ImageTag: "latest", State: "running"},
	})
	if err != nil {
		t.Fatalf("failed to upsert containers: %v", err)
	}

	h := &WSHandler{db: db}

	all, err := h.buildVersionComparisons(ctx)
	if err != nil {
		t.Fatalf("buildVersionComparisons error: %v", err)
	}
	if len(all) == 0 {
		t.Errorf("expected comparisons, got 0")
	}

	forHost, err := h.buildVersionComparisonsForHost(ctx, h1.ID)
	if err != nil {
		t.Fatalf("buildVersionComparisonsForHost error: %v", err)
	}
	if len(forHost) == 0 {
		t.Errorf("expected comparisons for host 1, got 0")
	}
}


