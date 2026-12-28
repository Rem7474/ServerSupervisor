package database_test

import (
	"context"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/testutil"
)

func TestImageReleases(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()
	if err := db.RegisterHost(ctx, &models.Host{ID: "host-releases", Name: "rel", Hostname: "rel.local", Status: "online"}); err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertDockerContainers(ctx, "host-releases", []models.DockerContainer{{
		ID: "rel-1", ContainerID: "c1", Name: "web", Image: "nginx", ImageTag: "latest", ImageDigest: "sha256:used",
		Labels: map[string]string{"a": "b"}, EnvVars: map[string]string{"NGINX_VERSION": "1.30.9"},
	}}); err != nil {
		t.Fatal(err)
	}
	installed, err := db.ListInstalledImages(ctx)
	if err != nil || len(installed) != 1 || installed[0].Digests[0] != "sha256:used" ||
		installed[0].Labels["a"] != "b" || installed[0].Env["NGINX_VERSION"] != "1.30.9" {
		t.Fatalf("installed = %+v, %v", installed, err)
	}

	built := time.Date(2026, 8, 18, 0, 0, 0, 0, time.UTC)
	retry := time.Now().Add(time.Hour)
	for _, digest := range []string{"used", "orphan"} {
		if err := db.UpsertImageRelease(ctx, models.ImageRelease{
			Repository: "r/a", Digest: digest, Version: "1.0.0", Source: "label", RegistryTag: "v1.0.0",
			BuiltAt: &built, PlatformDigests: []string{"p1"}, RulesVersion: 1, RetryAfter: &retry,
		}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := db.GetImageRelease(ctx, "r/a", "used")
	if err != nil || got == nil || got.Version != "1.0.0" || got.RegistryTag != "v1.0.0" || !got.BuiltAt.Equal(built) ||
		got.PlatformDigests[0] != "p1" || got.RetryAfter == nil || got.ResolvedAt.IsZero() {
		t.Fatalf("release = %+v, %v", got, err)
	}
	if missing, err := db.GetImageRelease(ctx, "r/a", "nope"); err != nil || missing != nil {
		t.Fatalf("missing = %+v, %v", missing, err)
	}
	if list, err := db.ListImageReleases(ctx, []string{"used", "orphan", "nope"}); err != nil || len(list) != 2 {
		t.Fatalf("list = %+v, %v", list, err)
	}

	// Young rows stay; old ones only while something names them.
	if n, err := db.PruneImageReleases(ctx, time.Now().Add(-time.Hour)); err != nil || n != 0 {
		t.Fatalf("pruned young rows: %d, %v", n, err)
	}
	if n, err := db.PruneImageReleases(ctx, time.Now().Add(time.Hour)); err != nil || n != 1 {
		t.Fatalf("pruned %d, %v; want the orphan only", n, err)
	}
	if left, _ := db.GetImageRelease(ctx, "r/a", "used"); left == nil {
		t.Error("the release of a running container was pruned")
	}
}
