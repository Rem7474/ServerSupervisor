package dockerversions

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/config"
	"github.com/serversupervisor/server/internal/imageversion"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/registry"
)

// ===== fakes =====

type fakeRepo struct {
	installed []models.InstalledImage
	trackers  []models.DockerImageRef
	creds     []models.RegistryCredential
	auth      map[string][2]string
	rows      map[string]models.DockerImageVersion
	releases  map[string]models.ImageRelease

	upserts []models.DockerImageVersion
	errors  []string
	reasons map[string]string
	pruned  []models.DockerImageRef
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		auth: map[string][2]string{}, rows: map[string]models.DockerImageVersion{},
		releases: map[string]models.ImageRelease{}, reasons: map[string]string{},
	}
}

func (f *fakeRepo) ListInstalledImages(context.Context) ([]models.InstalledImage, error) {
	return f.installed, nil
}
func (f *fakeRepo) ListDockerTrackerImageRefs(context.Context) ([]models.DockerImageRef, error) {
	return f.trackers, nil
}
func (f *fakeRepo) ListRegistryCredentials(context.Context) ([]models.RegistryCredential, error) {
	return f.creds, nil
}
func (f *fakeRepo) GetRegistryCredentialAuth(_ context.Context, id string) (string, string, error) {
	a := f.auth[id]
	return a[0], a[1], nil
}
func (f *fakeRepo) GetDockerImageVersion(_ context.Context, image, tag string) (*models.DockerImageVersion, error) {
	if v, ok := f.rows[image+":"+tag]; ok {
		return &v, nil
	}
	return nil, nil
}
func (f *fakeRepo) UpsertDockerImageVersion(_ context.Context, v models.DockerImageVersion) error {
	f.upserts = append(f.upserts, v)
	now := time.Now()
	v.CheckedAt = &now
	f.rows[v.Image+":"+v.ImageTag] = v
	return nil
}
func (f *fakeRepo) SetDockerImageVersionError(_ context.Context, image, tag, _, reason, errMsg string) error {
	f.errors = append(f.errors, image+":"+tag+" -> "+errMsg)
	f.reasons[image+":"+tag] = reason
	now := time.Now()
	row := f.rows[image+":"+tag]
	row.Image, row.ImageTag, row.LastError, row.UnknownReason, row.CheckedAt = image, tag, errMsg, reason, &now
	f.rows[image+":"+tag] = row
	return nil
}
func (f *fakeRepo) PruneDockerImageVersions(_ context.Context, keep []models.DockerImageRef) (int64, error) {
	f.pruned = keep
	return 0, nil
}
func (f *fakeRepo) GetImageRelease(_ context.Context, repository, digest string) (*models.ImageRelease, error) {
	if r, ok := f.releases[repository+"@"+digest]; ok {
		return &r, nil
	}
	return nil, nil
}
func (f *fakeRepo) UpsertImageRelease(_ context.Context, r models.ImageRelease) error {
	f.releases[r.Repository+"@"+r.Digest] = r
	return nil
}
func (f *fakeRepo) PruneImageReleases(context.Context, time.Time) (int64, error) { return 0, nil }

// fakeRegistry holds the tags and images of some repositories, keyed by their
// canonical name, and records every call.
type fakeRegistry struct {
	tags   map[string]map[string]string // repository → tag → digest
	images map[string]registry.Image    // digest → image
	hub    map[string][]registry.HubTag
	errs   map[string]error // repository → error of every call
	calls  []string
	creds  []registry.Credentials
}

func newRegistry() *fakeRegistry {
	return &fakeRegistry{
		tags: map[string]map[string]string{}, images: map[string]registry.Image{},
		hub: map[string][]registry.HubTag{}, errs: map[string]error{},
	}
}

func dg(s string) string { return "sha256:" + s }

// publish adds tags naming a digest, and the image behind it.
func (r *fakeRegistry) publish(image, digest string, content registry.Image, tags ...string) {
	ref, err := registry.ParseRef(image)
	if err != nil {
		panic(err)
	}
	if r.tags[ref.String()] == nil {
		r.tags[ref.String()] = map[string]string{}
	}
	for _, t := range tags {
		r.tags[ref.String()][t] = dg(digest)
	}
	content.Digest = dg(digest)
	r.images[dg(digest)] = content
}

func (r *fakeRegistry) Digest(_ context.Context, ref registry.Ref, tag string, creds registry.Credentials) (string, error) {
	r.calls = append(r.calls, "digest "+ref.String()+":"+tag)
	r.creds = append(r.creds, creds)
	if err := r.errs[ref.String()]; err != nil {
		return "", err
	}
	if d, ok := r.tags[ref.String()][tag]; ok {
		return d, nil
	}
	return "", registry.ErrNotFound
}
func (r *fakeRegistry) Image(_ context.Context, ref registry.Ref, digest string, _ registry.Credentials) (registry.Image, error) {
	r.calls = append(r.calls, "image "+ref.String()+"@"+digest)
	if err := r.errs[ref.String()]; err != nil {
		return registry.Image{}, err
	}
	if img, ok := r.images[digest]; ok {
		return img, nil
	}
	return registry.Image{}, registry.ErrNotFound
}
func (r *fakeRegistry) Tags(_ context.Context, ref registry.Ref, _ registry.Credentials) ([]string, error) {
	r.calls = append(r.calls, "tags "+ref.String())
	var out []string
	for t := range r.tags[ref.String()] {
		out = append(out, t)
	}
	return out, nil
}
func (r *fakeRegistry) HubTags(_ context.Context, ref registry.Ref) ([]registry.HubTag, error) {
	r.calls = append(r.calls, "hubtags "+ref.String())
	return r.hub[ref.String()], nil
}

func (r *fakeRegistry) count(prefix string) int {
	n := 0
	for _, c := range r.calls {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

func newSvc(repo Repository, reg RegistryClient) *Service {
	s := NewService(repo, &config.Config{DockerImagePollInterval: time.Hour, GitHubToken: "pat"})
	s.SetRegistryClient(reg)
	return s
}

func container(image, tag, digest string) models.InstalledImage {
	i := models.InstalledImage{Image: image, Tag: tag}
	if digest != "" {
		i.Digests = []string{dg(digest)}
	}
	return i
}

func withVersion(version string) registry.Image {
	return registry.Image{Labels: map[string]string{"org.opencontainers.image.version": version}}
}

const app = "ghcr.io/org/app"

// ===== tests =====

func TestRefreshAllChecksInstalledAndTrackedImagesOnce(t *testing.T) {
	repo, reg := newFakeRepo(), newRegistry()
	repo.installed = []models.InstalledImage{
		container("nginx", "latest", "n1"),
		container("nginx", "", "n1"), // same ref once normalized, same image
		container(app, "v1.2.3", "a1"),
	}
	// A tracker whose image isn't running right now must still be refreshed.
	repo.trackers = []models.DockerImageRef{{Image: "redis", ImageTag: "7"}}
	reg.publish("nginx", "n1", withVersion("1.30.9"), "latest", "1.30.9")
	reg.publish(app, "a1", registry.Image{}, "v1.2.3")
	reg.publish("redis", "r1", registry.Image{Env: map[string]string{"REDIS_VERSION": "7.2.4"}}, "7", "7.2.4")

	newSvc(repo, reg).RefreshAll(context.Background())

	if len(repo.upserts) != 3 || len(repo.pruned) != 3 {
		t.Fatalf("got %d cache writes and %d kept refs, want 3", len(repo.upserts), len(repo.pruned))
	}
	if got := repo.rows["redis:7"]; got.LatestDigest != "r1" || got.LatestTag != "7.2.4" {
		t.Errorf("redis = %+v, want digest r1 and the verified tag 7.2.4", got)
	}
	// An already fixed tag stays itself.
	if got := repo.rows[app+":v1.2.3"].LatestTag; got != "v1.2.3" {
		t.Errorf("fixed tag latest_tag = %q", got)
	}
	if got := reg.count("image "); got != 3 {
		t.Errorf("images read %d times, want once per digest", got)
	}
}

func TestAResolvedDigestIsNotReadAgain(t *testing.T) {
	repo, reg := newFakeRepo(), newRegistry()
	repo.installed = []models.InstalledImage{container(app, "latest", "a0")}
	reg.publish(app, "a1", withVersion("2.0.0"), "latest", "2.0.0")
	reg.publish(app, "a0", withVersion("1.0.0"), "1.0.0")
	svc := newSvc(repo, reg)

	svc.RefreshAll(context.Background())
	svc.RefreshAll(context.Background())
	if got := reg.count("image "); got != 2 {
		t.Fatalf("images read %d times over two passes, want 2", got)
	}
	if got := repo.releases[app+"@a0"].Version; got != "1.0.0" {
		t.Errorf("installed version = %q", got)
	}

	// Results of older rules are computed again.
	for k, r := range repo.releases {
		r.RulesVersion = imageversion.RulesVersion - 1
		repo.releases[k] = r
	}
	svc.RefreshAll(context.Background())
	if got := reg.count("image "); got != 4 {
		t.Errorf("images read %d times after a rules change, want 4", got)
	}
}

func TestAFailureIsRetriedAfterADayOnly(t *testing.T) {
	repo, reg := newFakeRepo(), newRegistry()
	repo.installed = []models.InstalledImage{container(app, "latest", "a1")}
	reg.publish(app, "a1", registry.Image{}, "latest")
	svc := newSvc(repo, reg)

	svc.RefreshAll(context.Background())
	rel := repo.releases[app+"@a1"]
	if rel.Version != "" || rel.RetryAfter == nil || time.Until(*rel.RetryAfter) < 23*time.Hour {
		t.Fatalf("unknown version not scheduled for a retry: %+v", rel)
	}
	svc.RefreshAll(context.Background())
	if reg.count("image ") != 1 {
		t.Fatalf("read again before the retry time: %v", reg.calls)
	}
	past := time.Now().Add(-time.Minute)
	rel.RetryAfter = &past
	repo.releases[app+"@a1"] = rel
	svc.RefreshAll(context.Background())
	if reg.count("image ") != 2 {
		t.Errorf("not read again after the retry time: %v", reg.calls)
	}
}

func TestTheLatestTagIsAlwaysATagOfTheRegistry(t *testing.T) {
	repo, reg := newFakeRepo(), newRegistry()
	repo.trackers = []models.DockerImageRef{{Image: "jc21/nginx-proxy-manager", ImageTag: "latest"}}
	// The version comes from a variable and no tag of that name exists.
	reg.publish("jc21/nginx-proxy-manager", "d1", registry.Image{Env: map[string]string{"NPM_BUILD_VERSION": "2.17.1"}}, "latest")

	newSvc(repo, reg).RefreshAll(context.Background())

	if got := repo.rows["jc21/nginx-proxy-manager:latest"].LatestTag; got != "latest" {
		t.Errorf("latest_tag = %q, want the followed tag", got)
	}
	rel := repo.releases[registry.DockerHub+"/jc21/nginx-proxy-manager@d1"]
	if rel.Version != "2.17.1" || rel.RegistryTag != "" {
		t.Errorf("release = %+v", rel)
	}
}

func TestAVersionTagPushedLaterIsFound(t *testing.T) {
	repo, reg := newFakeRepo(), newRegistry()
	repo.trackers = []models.DockerImageRef{{Image: app, ImageTag: "latest"}}
	reg.publish(app, "a1", withVersion("2.0.0"), "latest")
	svc := newSvc(repo, reg)
	svc.RefreshAll(context.Background())
	if got := repo.rows[app+":latest"].LatestTag; got != "latest" {
		t.Fatalf("latest_tag = %q", got)
	}

	reg.publish(app, "a1", withVersion("2.0.0"), "v2.0.0")
	rel := repo.releases[app+"@a1"]
	rel.ResolvedAt = time.Now().Add(-25 * time.Hour)
	repo.releases[app+"@a1"] = rel
	svc.RefreshAll(context.Background())

	if got := repo.rows[app+":latest"].LatestTag; got != "v2.0.0" {
		t.Errorf("latest_tag = %q, want v2.0.0", got)
	}
	if reg.count("image ") != 1 {
		t.Errorf("the image was read again")
	}
}

func TestTagSearch(t *testing.T) {
	repo, reg := newFakeRepo(), newRegistry()
	repo.trackers = []models.DockerImageRef{{Image: "ghcr.io/org/app", ImageTag: "latest"}, {Image: "barassistant/salt-rim", ImageTag: "v5"}}
	reg.publish(app, "a1", registry.Image{}, "latest", "1.87.0", "1")
	for i := range 60 {
		reg.publish(app, fmt.Sprintf("old%d", i), registry.Image{}, fmt.Sprintf("1.%d.0", i))
	}
	reg.publish("barassistant/salt-rim", "s1", registry.Image{
		Labels: map[string]string{"org.opencontainers.image.title": "docker-nginx-unprivileged", "org.opencontainers.image.version": "1.30.9"},
	}, "v5")
	reg.hub[registry.DockerHub+"/barassistant/salt-rim"] = []registry.HubTag{{Name: "v5", Digest: dg("s1")}, {Name: "5.15.1", Digest: dg("s1")}, {Name: "5.15.0", Digest: dg("s0")}}

	newSvc(repo, reg).RefreshAll(context.Background())

	if got := repo.releases[app+"@a1"]; got.Version != "1.87.0" || got.RegistryTag != "1.87.0" {
		t.Errorf("app release = %+v", got)
	}
	if got := repo.rows["barassistant/salt-rim:v5"].LatestTag; got != "5.15.1" {
		t.Errorf("salt-rim latest_tag = %q, want 5.15.1", got)
	}
}

func TestTagSearchIsBounded(t *testing.T) {
	repo, reg := newFakeRepo(), newRegistry()
	repo.trackers = []models.DockerImageRef{{Image: app, ImageTag: "latest"}}
	reg.publish(app, "a1", registry.Image{}, "latest")
	for i := range 60 {
		reg.publish(app, fmt.Sprintf("old%d", i), registry.Image{}, fmt.Sprintf("1.%d.0", i))
	}
	newSvc(repo, reg).RefreshAll(context.Background())
	// The followed tag itself, then the search.
	if got := reg.count("digest "); got != 1+maxTagSearch {
		t.Errorf("%d digest requests, want %d", got, 1+maxTagSearch)
	}
}

func TestAnImageGoneFromTheRegistryIsReadFromTheContainer(t *testing.T) {
	repo, reg := newFakeRepo(), newRegistry()
	gone := container(app, "latest", "gone")
	gone.Labels = map[string]string{"org.opencontainers.image.version": "12.4.0"}
	repo.installed = []models.InstalledImage{gone}
	reg.publish(app, "a1", withVersion("12.5.0"), "latest")

	newSvc(repo, reg).RefreshAll(context.Background())

	rel := repo.releases[app+"@gone"]
	if rel.Version != "12.4.0" || rel.RetryAfter == nil {
		t.Errorf("release = %+v", rel)
	}
}

func TestAnUnreachableRegistryDoesNotEraseWhatIsKnown(t *testing.T) {
	repo, reg := newFakeRepo(), newRegistry()
	repo.installed = []models.InstalledImage{container(app, "latest", "a1")}
	repo.releases[app+"@a1"] = models.ImageRelease{Repository: app, Digest: "a1", Version: "1.0.0", RulesVersion: imageversion.RulesVersion - 1}
	reg.errs[app] = registry.ErrUnavailable

	newSvc(repo, reg).RefreshAll(context.Background())

	rel := repo.releases[app+"@a1"]
	if rel.Version != "1.0.0" || rel.RetryAfter == nil {
		t.Errorf("release = %+v", rel)
	}
	if got := repo.reasons[app+":latest"]; got != models.UnknownReasonRegistryUnreachable {
		t.Errorf("reason = %q", got)
	}
}

func TestRateLimitStopsTheRegistryForThePass(t *testing.T) {
	repo, reg := newFakeRepo(), newRegistry()
	repo.installed = []models.InstalledImage{container("ghcr.io/org/a", "latest", "x"), container("ghcr.io/org/b", "latest", "y"), container("nginx", "latest", "n1")}
	reg.errs["ghcr.io/org/a"] = registry.ErrRateLimited
	reg.publish("nginx", "n1", withVersion("1.30.9"), "latest")
	svc := newSvc(repo, reg)

	svc.RefreshAll(context.Background())

	if reg.count("digest ghcr.io/org/b") != 0 || reg.count("image ghcr.io/") != 0 {
		t.Errorf("the limited registry was asked again: %v", reg.calls)
	}
	if repo.reasons["ghcr.io/org/b:latest"] != models.UnknownReasonRateLimited {
		t.Errorf("reasons = %v", repo.reasons)
	}
	if repo.rows["nginx:latest"].LatestDigest != "n1" {
		t.Errorf("another registry was not checked")
	}
	if len(repo.releases) != 1 {
		t.Errorf("a rate limit was stored as a result: %v", repo.releases)
	}
}

func TestImagesBuiltOnTheMachineAreNotLookedUp(t *testing.T) {
	repo, reg := newFakeRepo(), newRegistry()
	built := container("annecypark-annecy-park", "latest", "")
	built.Labels = map[string]string{labelProject: "annecypark", labelService: "annecy-park"}
	// The inventory of the same machine lists it without labels.
	repo.installed = []models.InstalledImage{container("annecypark-annecy-park", "latest", "b1"), built}

	newSvc(repo, reg).RefreshAll(context.Background())

	if len(reg.calls) != 0 {
		t.Errorf("a locally built image was looked up: %v", reg.calls)
	}
	if got := repo.reasons["annecypark-annecy-park:latest"]; got != models.UnknownReasonLocalImage {
		t.Errorf("reason = %q", got)
	}
	// The name alone is not enough, and a namespaced image is never local.
	if isLocalImage("nginx", map[string]string{labelProject: "web", labelService: "proxy"}) ||
		isLocalImage("org/web-proxy", map[string]string{labelProject: "org/web", labelService: "proxy"}) ||
		!isLocalImage("web_proxy", map[string]string{labelProject: "web", labelService: "proxy"}) {
		t.Error("local image detection")
	}
}

func TestCredentialsOnlyGoToTheirRegistry(t *testing.T) {
	repo, reg := newFakeRepo(), newRegistry()
	repo.installed = []models.InstalledImage{container(app, "latest", ""), container("registry.internal/app", "latest", "")}
	repo.creds = []models.RegistryCredential{{ID: "hub", RegistryHost: "docker.io"}, {ID: "ghcr", RegistryHost: "https://ghcr.io/"}}
	repo.auth["ghcr"] = [2]string{"user", "secret"}
	repo.auth["hub"] = [2]string{"hubuser", "hubsecret"}
	reg.publish(app, "a1", withVersion("1.0.0"), "latest")
	reg.errs["registry.internal/app"] = registry.ErrUnauthorized

	newSvc(repo, reg).RefreshAll(context.Background())

	for i, call := range reg.calls {
		if !strings.HasPrefix(call, "digest ") {
			continue
		}
		creds := reg.creds[0]
		reg.creds = reg.creds[1:]
		if strings.Contains(call, "ghcr.io") != (creds.Username == "user") || creds.Username == "hubuser" {
			t.Errorf("call %d %q used %q", i, call, creds.Username)
		}
	}
	if repo.rows[app+":latest"].RegistryCredentialsID != "ghcr" {
		t.Errorf("credential id not recorded: %+v", repo.rows)
	}
	if repo.reasons["registry.internal/app:latest"] != models.UnknownReasonPrivateRegistry {
		t.Errorf("reasons = %v", repo.reasons)
	}
	if !strings.Contains(repo.rows["registry.internal/app:latest"].LastError, "identifiant") {
		t.Errorf("error = %q", repo.rows["registry.internal/app:latest"].LastError)
	}
}

func TestLatestUsesTheCacheThenRefreshes(t *testing.T) {
	repo, reg := newFakeRepo(), newRegistry()
	fresh := time.Now()
	repo.rows["nginx:latest"] = models.DockerImageVersion{Image: "nginx", ImageTag: "latest", LatestDigest: "cached", CheckedAt: &fresh}
	reg.publish("nginx", "refreshed", withVersion("1.0.0"), "latest")
	svc := newSvc(repo, reg)

	got, err := svc.Latest(context.Background(), "nginx", "")
	if err != nil || got.LatestDigest != "cached" || len(reg.calls) != 0 {
		t.Fatalf("a fresh row must be served without a registry call: %+v %v %v", got, err, reg.calls)
	}

	stale := time.Now().Add(-2 * time.Hour)
	repo.rows["nginx:latest"] = models.DockerImageVersion{Image: "nginx", ImageTag: "latest", LatestDigest: "cached", CheckedAt: &stale}
	got, err = svc.Latest(context.Background(), "nginx", "latest")
	if err != nil || got.LatestDigest != "refreshed" {
		t.Fatalf("a stale row must be refreshed: %+v %v", got, err)
	}

	// A registry outage must not blank out a digest we already know.
	repo.rows["nginx:latest"] = models.DockerImageVersion{Image: "nginx", ImageTag: "latest", LatestDigest: "known", CheckedAt: &stale}
	reg.errs[registry.DockerHub+"/library/nginx"] = registry.ErrUnavailable
	got, err = svc.Latest(context.Background(), "nginx", "latest")
	if err != nil || got.LatestDigest != "known" || got.LastError == "" {
		t.Fatalf("fallback = %+v, %v", got, err)
	}
}

func TestFriendlyRegistryError(t *testing.T) {
	for _, tc := range []struct {
		err      error
		tag      string
		hadCreds bool
		want     string
	}{
		{registry.ErrNotFound, "latest", false, "tag latest introuvable"},
		{registry.ErrNotFound, "v1", false, "not found"},
		{registry.ErrUnauthorized, "v1", false, "identifiant"},
		{registry.ErrUnauthorized, "v1", true, "refused"},
		{errors.New("boom"), "v1", false, "boom"},
	} {
		if got := friendlyRegistryError(tc.err, tc.tag, tc.hadCreds); !strings.Contains(got, tc.want) {
			t.Errorf("friendlyRegistryError(%v) = %q, want %q", tc.err, got, tc.want)
		}
	}
}

func TestSameRegistryHost(t *testing.T) {
	for _, tc := range []struct {
		configured, parsed string
		want               bool
	}{
		{"ghcr.io", "ghcr.io", true},
		{"https://ghcr.io/", "ghcr.io", true},
		{"GHCR.IO", "ghcr.io", true},
		{"docker.io", "registry-1.docker.io", true},
		{"index.docker.io", "registry-1.docker.io", true},
		{"ghcr.io", "registry-1.docker.io", false},
		{"", "ghcr.io", false},
	} {
		if got := sameRegistryHost(tc.configured, tc.parsed); got != tc.want {
			t.Errorf("sameRegistryHost(%q, %q) = %v, want %v", tc.configured, tc.parsed, got, tc.want)
		}
	}
}
