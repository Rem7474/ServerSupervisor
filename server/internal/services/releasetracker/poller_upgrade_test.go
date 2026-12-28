package releasetracker

import (
	"context"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/config"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/dispatch"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/registry"
	"github.com/serversupervisor/server/internal/services/dockerversions"
	"github.com/serversupervisor/server/internal/testutil"
)

const (
	upgradeHost   = "host-upgrade"
	upgradeImage  = "ghcr.io/org/app"
	publishedHex  = "1111111111111111111111111111111111111111111111111111111111111111"
	otherImageHex = "2222222222222222222222222222222222222222222222222222222222222222"
)

// stubRegistry publishes one image under "latest" and "1.87.0".
type stubRegistry struct{ digest string }

func (s *stubRegistry) Digest(_ context.Context, _ registry.Ref, tag string, _ registry.Credentials) (string, error) {
	if tag == "latest" || tag == "1.87.0" {
		return "sha256:" + s.digest, nil
	}
	return "", registry.ErrNotFound
}
func (s *stubRegistry) Image(_ context.Context, _ registry.Ref, digest string, _ registry.Credentials) (registry.Image, error) {
	return registry.Image{Digest: digest, Labels: map[string]string{"org.opencontainers.image.version": "1.87.0"}}, nil
}
func (s *stubRegistry) Tags(context.Context, registry.Ref, registry.Credentials) ([]string, error) {
	return nil, nil
}
func (s *stubRegistry) HubTags(context.Context, registry.Ref) ([]registry.HubTag, error) {
	return nil, nil
}

// upgradeSetup stores a compose and a task tracker exactly as the previous
// version left them: digest without prefix, "1" recorded as the version, a
// stale published row, and an agent reporting "sha256:…".
func upgradeSetup(t *testing.T, deployed string) (*database.DB, *Poller, *stubRegistry, []string) {
	t.Helper()
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()
	if err := db.RegisterHost(ctx, &models.Host{ID: upgradeHost, Name: "up", Hostname: "up.local", Status: "online"}); err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertDockerContainers(ctx, upgradeHost, []models.DockerContainer{{
		ID: "up-1", ContainerID: "c1", Name: "app", Image: upgradeImage, ImageTag: "latest", ImageDigest: "sha256:" + deployed,
	}}); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, tracker := range []models.ReleaseTracker{
		{Name: "compose", UpdateAction: "compose", ComposeProject: "web", ReconcileDrift: true},
		{Name: "task", UpdateAction: "custom", CustomTaskID: "deploy"},
	} {
		tracker.TrackerType, tracker.DockerImage, tracker.DockerTag = "docker", upgradeImage, "latest"
		tracker.HostID, tracker.Enabled, tracker.NotifyChannels = upgradeHost, true, []string{}
		created, err := db.CreateReleaseTracker(ctx, tracker)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.UpdateReleaseTrackerDigest(ctx, created.ID, publishedHex); err != nil {
			t.Fatal(err)
		}
		if err := db.UpdateReleaseTrackerDetected(ctx, created.ID, "1"); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, created.ID)
	}
	if err := db.UpsertDockerImageVersion(ctx, models.DockerImageVersion{
		Image: upgradeImage, ImageTag: "latest", LatestDigest: publishedHex, LatestTag: "1",
	}); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{DockerImagePollInterval: time.Nanosecond}
	reg := &stubRegistry{digest: publishedHex}
	images := dockerversions.NewService(db, cfg)
	images.SetRegistryClient(reg)
	return db, NewPoller(db, cfg, dispatch.New(db), nil, nil, images), reg, ids
}

func executions(t *testing.T, db *database.DB, id string) []models.ReleaseTrackerExecution {
	t.Helper()
	list, err := db.ListReleaseTrackerExecutions(context.Background(), id, 10)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func pollAll(t *testing.T, poller *Poller) {
	t.Helper()
	poller.CheckAll(context.Background())
	poller.CheckAll(context.Background())
}

func TestUpgradeDeploysNothingWhenTheDigestDidNotChange(t *testing.T) {
	db, poller, _, ids := upgradeSetup(t, publishedHex)
	pollAll(t, poller)
	for _, id := range ids {
		if list := executions(t, db, id); len(list) != 0 {
			t.Fatalf("an upgrade dispatched %+v", list)
		}
		tracker, err := db.GetReleaseTrackerByID(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		// The wrong "1" becomes the real tag of the same image.
		if tracker.LastReleaseTag != "1.87.0" || tracker.LatestImageDigest != publishedHex || tracker.DriftDetected {
			t.Errorf("%s: %+v", tracker.Name, tracker)
		}
	}
}

func TestANewDigestStillDeploysWithARealTag(t *testing.T) {
	db, poller, reg, ids := upgradeSetup(t, publishedHex)
	reg.digest = otherImageHex
	poller.CheckAll(context.Background())
	for _, id := range ids {
		list := executions(t, db, id)
		if len(list) != 1 || list[0].TagName != "1.87.0" {
			t.Errorf("executions = %+v", list)
		}
	}
}

func TestDriftStillReconciles(t *testing.T) {
	db, poller, _, ids := upgradeSetup(t, otherImageHex)
	poller.CheckAll(context.Background())
	if list := executions(t, db, ids[0]); len(list) != 1 {
		t.Errorf("compose tracker executions = %+v, want one reconciliation", list)
	}
	if list := executions(t, db, ids[1]); len(list) != 0 {
		t.Errorf("task tracker executions = %+v", list)
	}
}

func TestManualRunDeploysAnAlreadyCurrentHost(t *testing.T) {
	db, poller, _, ids := upgradeSetup(t, publishedHex)
	ctx := context.Background()
	tracker, err := db.GetReleaseTrackerByID(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	poller.DispatchDockerTracker(ctx, *tracker, "latest", "1.87.0", publishedHex, publishedHex)
	if list := executions(t, db, ids[0]); len(list) != 0 {
		t.Fatalf("automatic dispatch on a current host: %+v", list)
	}
	poller.RunDockerTracker(ctx, *tracker, "latest", "1.87.0", publishedHex)
	if list := executions(t, db, ids[0]); len(list) != 1 {
		t.Errorf("manual run: %+v", list)
	}
}
