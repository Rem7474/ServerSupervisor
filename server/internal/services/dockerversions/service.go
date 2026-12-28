// Package dockerversions is the single place in the server that asks the
// registries about images. For every image and tag present on the machines it
// records the published digest (docker_image_versions), and for every digest,
// published or installed, what the registry says of that image
// (image_releases). The version badges and the release trackers read these
// tables; nothing else calls a registry.
//
// The registry protocol is internal/registry, the version rules are
// internal/imageversion: this package owns when the calls happen and what is
// kept.
package dockerversions

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/serversupervisor/server/internal/config"
	"github.com/serversupervisor/server/internal/imageversion"
	"github.com/serversupervisor/server/internal/logging"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/registry"
)

const (
	retryDelay     = 24 * time.Hour
	releaseMaxAge  = 180 * 24 * time.Hour
	maxTagSearch   = 40
	maxStatedTags  = 3
	labelProject   = "com.docker.compose.project"
	labelService   = "com.docker.compose.service"
	errEmptyDigest = "digest vide retourné par le registre"
)

// Repository is the data-access port. *database.DB satisfies it structurally.
type Repository interface {
	ListInstalledImages(ctx context.Context) ([]models.InstalledImage, error)
	ListDockerTrackerImageRefs(ctx context.Context) ([]models.DockerImageRef, error)
	ListRegistryCredentials(ctx context.Context) ([]models.RegistryCredential, error)
	GetRegistryCredentialAuth(ctx context.Context, id string) (username, password string, err error)
	GetDockerImageVersion(ctx context.Context, image, tag string) (*models.DockerImageVersion, error)
	UpsertDockerImageVersion(ctx context.Context, v models.DockerImageVersion) error
	SetDockerImageVersionError(ctx context.Context, image, tag, registry, reason, errMsg string) error
	PruneDockerImageVersions(ctx context.Context, keep []models.DockerImageRef) (int64, error)
	GetImageRelease(ctx context.Context, repository, digest string) (*models.ImageRelease, error)
	UpsertImageRelease(ctx context.Context, r models.ImageRelease) error
	PruneImageReleases(ctx context.Context, before time.Time) (int64, error)
}

// RegistryClient is what the engine asks a registry; *registry.Client.
type RegistryClient interface {
	Digest(ctx context.Context, ref registry.Ref, tag string, creds registry.Credentials) (string, error)
	Image(ctx context.Context, ref registry.Ref, digest string, creds registry.Credentials) (registry.Image, error)
	Tags(ctx context.Context, ref registry.Ref, creds registry.Credentials) ([]string, error)
	HubTags(ctx context.Context, ref registry.Ref) ([]registry.HubTag, error)
}

// Service refreshes and serves the image version tables.
type Service struct {
	repo Repository
	cfg  *config.Config
	reg  RegistryClient

	// inflight serialises concurrent refreshes of the same image ref (the slow
	// background sweep vs. a tracker's on-demand read), so the engine never
	// issues two identical registry calls at once.
	mu       sync.Mutex
	inflight map[string]*sync.Mutex
}

func NewService(repo Repository, cfg *config.Config) *Service {
	return &Service{repo: repo, cfg: cfg, reg: registry.New(nil), inflight: map[string]*sync.Mutex{}}
}

// SetRegistryClient replaces the registry client, for tests.
func (s *Service) SetRegistryClient(c RegistryClient) { s.reg = c }

// RefreshInterval is the cadence of the background sweep (default 6h).
func (s *Service) RefreshInterval() time.Duration {
	if s.cfg == nil || s.cfg.DockerImagePollInterval <= 0 {
		return 6 * time.Hour
	}
	return s.cfg.DockerImagePollInterval
}

// NormalizeTag applies the Docker default so "" and "latest" share one row.
func NormalizeTag(tag string) string {
	if strings.TrimSpace(tag) == "" {
		return "latest"
	}
	return tag
}

func refKey(image, tag string) string { return image + ":" + NormalizeTag(tag) }

// isLocalImage recognises an image Compose built on the machine: it carries the
// name Compose gives it and exists on no registry.
func isLocalImage(image string, labels map[string]string) bool {
	project, service := labels[labelProject], labels[labelService]
	if project == "" || service == "" || strings.Contains(image, "/") {
		return false
	}
	return image == project+"-"+service || image == project+"_"+service
}

// pass is the state of one sweep or one on-demand read.
type pass struct {
	creds []models.RegistryCredential
	// limited holds the registries that answered "too many requests": they are
	// left alone until the next pass.
	limited map[string]bool
}

func (s *Service) newPass(ctx context.Context) *pass {
	creds, err := s.repo.ListRegistryCredentials(ctx)
	if err != nil {
		slog.WarnContext(ctx, "docker image versions: failed to load registry credentials", slog.Any("err", err))
	}
	return &pass{creds: creds, limited: map[string]bool{}}
}

type work struct {
	refs      []models.DockerImageRef
	installed []models.InstalledImage
	local     map[string]bool // by image name
}

// RefreshAll is the background sweep: the published digest of every image:tag
// present on a machine or followed by a tracker, then the image behind every
// digest not read yet. Sequential on purpose — registries rate-limit per source
// address, and this runs on a multi-hour cadence.
func (s *Service) RefreshAll(ctx context.Context) {
	w, err := s.workList(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "docker image versions: failed to build work list", slog.Any("err", err))
		return
	}
	p := s.newPass(ctx)

	for _, ref := range w.refs {
		if ctx.Err() != nil {
			return
		}
		if w.local[ref.Image] {
			host := ""
			if parsed, err := registry.ParseRef(ref.Image); err == nil {
				host = parsed.Registry
			}
			_ = s.repo.SetDockerImageVersionError(ctx, ref.Image, ref.ImageTag, host, models.UnknownReasonLocalImage, "")
			continue
		}
		if _, err := s.refresh(ctx, ref, p); err != nil {
			// Already recorded on the row; a single unreachable image must not
			// abort the sweep for every other image.
			slog.DebugContext(ctx, "docker image versions: check failed",
				slog.String("image", logging.Sanitize(ref.Image)), slog.String("tag", logging.Sanitize(ref.ImageTag)), slog.String("err", logging.Sanitize(err.Error())))
		}
	}

	seen := map[string]bool{}
	for _, i := range w.installed {
		if ctx.Err() != nil {
			return
		}
		if w.local[i.Image] || len(i.Digests) == 0 {
			continue
		}
		ref, err := registry.ParseRef(i.Image)
		if err != nil {
			continue
		}
		key := ref.String() + "@" + registry.TrimDigest(i.Digests[0])
		if seen[key] {
			continue
		}
		seen[key] = true
		s.release(ctx, p, ref, i.Digests[0], NormalizeTag(i.Tag), &i)
	}

	if removed, err := s.repo.PruneDockerImageVersions(ctx, w.refs); err == nil && removed > 0 {
		slog.InfoContext(ctx, "docker image versions: pruned stale cache rows", slog.Int64("removed", removed))
	}
	if removed, err := s.repo.PruneImageReleases(ctx, time.Now().Add(-releaseMaxAge)); err != nil {
		slog.WarnContext(ctx, "docker image versions: failed to prune image releases", slog.Any("err", err))
	} else if removed > 0 {
		slog.InfoContext(ctx, "docker image versions: pruned image releases", slog.Int64("removed", removed))
	}
	slog.InfoContext(ctx, "docker image versions refreshed", slog.Int("images", len(w.refs)))
}

// workList is the deduplicated union of installed images and enabled docker
// trackers' image refs.
func (s *Service) workList(ctx context.Context) (work, error) {
	installed, err := s.repo.ListInstalledImages(ctx)
	if err != nil {
		return work{}, err
	}
	tracked, err := s.repo.ListDockerTrackerImageRefs(ctx)
	if err != nil {
		return work{}, err
	}
	w := work{installed: installed, local: map[string]bool{}}
	seen := map[string]bool{}
	add := func(image, tag string) {
		// A container started from an image id has no reference to look up.
		if strings.TrimSpace(image) == "" || image == "sha256" || strings.HasPrefix(image, "sha256:") {
			return
		}
		ref := models.DockerImageRef{Image: image, ImageTag: NormalizeTag(tag)}
		if key := refKey(ref.Image, ref.ImageTag); !seen[key] {
			seen[key] = true
			w.refs = append(w.refs, ref)
		}
	}
	for _, i := range installed {
		if isLocalImage(i.Image, i.Labels) {
			w.local[i.Image] = true
		}
		add(i.Image, i.Tag)
	}
	for _, ref := range tracked {
		add(ref.Image, ref.ImageTag)
	}
	return w, nil
}

// Latest returns the cached published state of image:tag, refreshing it on
// demand when there is none or it is older than one refresh interval. This is
// what makes a tracker's manual check immediate.
func (s *Service) Latest(ctx context.Context, image, tag string) (models.DockerImageVersion, error) {
	tag = NormalizeTag(tag)
	cached, err := s.repo.GetDockerImageVersion(ctx, image, tag)
	if err != nil {
		return models.DockerImageVersion{}, err
	}
	if cached != nil && !s.isStale(*cached) {
		return *cached, nil
	}

	refreshed, err := s.refresh(ctx, models.DockerImageRef{Image: image, ImageTag: tag}, s.newPass(ctx))
	if err != nil {
		// Fall back to the stale-but-known row rather than reporting nothing:
		// a transient registry outage shouldn't erase a digest we already have.
		if cached != nil {
			cached.LastError = err.Error()
			return *cached, nil
		}
		return models.DockerImageVersion{Image: image, ImageTag: tag, LastError: err.Error()}, err
	}
	return refreshed, nil
}

func (s *Service) isStale(v models.DockerImageVersion) bool {
	if v.CheckedAt == nil {
		return true
	}
	return time.Since(*v.CheckedAt) >= s.RefreshInterval()
}

// refresh reads the digest published under one reference, and the image behind
// it when it is new.
func (s *Service) refresh(ctx context.Context, ref models.DockerImageRef, p *pass) (models.DockerImageVersion, error) {
	ref.ImageTag = NormalizeTag(ref.ImageTag)
	unlock := s.lockRef(ref)
	defer unlock()

	parsed, err := registry.ParseRef(ref.Image)
	if err != nil {
		_ = s.repo.SetDockerImageVersionError(ctx, ref.Image, ref.ImageTag, "", models.UnknownReasonNotChecked, err.Error())
		return models.DockerImageVersion{}, err
	}
	credID, creds := s.credentialsFor(ctx, parsed.Registry, p.creds)

	var digest string
	if p.limited[parsed.Registry] {
		err = registry.ErrRateLimited
	} else {
		digest, err = s.reg.Digest(ctx, parsed, ref.ImageTag, creds)
		if err == nil && digest == "" {
			err = fmt.Errorf("%w: %s", registry.ErrUnavailable, errEmptyDigest)
		}
	}
	if err != nil {
		if errors.Is(err, registry.ErrRateLimited) {
			p.limited[parsed.Registry] = true
		}
		msg := friendlyRegistryError(err, ref.ImageTag, credID != "")
		_ = s.repo.SetDockerImageVersionError(ctx, ref.Image, ref.ImageTag, parsed.Registry, unknownReason(err), msg)
		return models.DockerImageVersion{}, errors.New(msg)
	}

	// LatestTag is handed to deployments: a tag of the registry that names this
	// digest, or else the followed tag itself.
	latestTag := ref.ImageTag
	if rel := s.publishedRelease(ctx, p, parsed, digest, ref.ImageTag); rel != nil &&
		rel.RegistryTag != "" && !imageversion.IsFixedTag(ref.ImageTag) {
		latestTag = rel.RegistryTag
	}

	out := models.DockerImageVersion{
		Image: ref.Image, ImageTag: ref.ImageTag, Registry: parsed.Registry,
		LatestDigest: registry.TrimDigest(digest), LatestTag: latestTag, RegistryCredentialsID: credID,
	}
	if err := s.repo.UpsertDockerImageVersion(ctx, out); err != nil {
		return models.DockerImageVersion{}, err
	}
	now := time.Now()
	out.CheckedAt = &now
	return out, nil
}

// publishedRelease is release for a digest just read under tag. A version tag is
// often pushed after the moving one: while none is known it is looked for again,
// once a day.
func (s *Service) publishedRelease(ctx context.Context, p *pass, ref registry.Ref, digest, tag string) *models.ImageRelease {
	rel := s.release(ctx, p, ref, digest, tag, nil)
	if rel == nil || rel.Version == "" || rel.RegistryTag != "" || time.Since(rel.ResolvedAt) < retryDelay || p.limited[ref.Registry] {
		return rel
	}
	_, creds := s.credentialsFor(ctx, ref.Registry, p.creds)
	names, err := s.statedTags(ctx, ref, creds, registry.NormalizeDigest(digest), []string{rel.Version})
	if err != nil {
		if errors.Is(err, registry.ErrRateLimited) {
			p.limited[ref.Registry] = true
		}
		return rel
	}
	rel.RegistryTag = imageversion.TagFor(rel.Version, names)
	rel.ResolvedAt = time.Now()
	if err := s.repo.UpsertImageRelease(ctx, *rel); err != nil {
		slog.WarnContext(ctx, "docker image versions: failed to store an image", slog.Any("err", err))
	}
	return rel
}

// release returns what is known of the image behind a digest, reading it when
// it is not. installed describes a container running that digest: its own labels
// and variables stand in when the registry no longer holds the image.
func (s *Service) release(ctx context.Context, p *pass, ref registry.Ref, digest, tag string, installed *models.InstalledImage) *models.ImageRelease {
	stored, err := s.repo.GetImageRelease(ctx, ref.String(), registry.TrimDigest(digest))
	if err != nil {
		slog.WarnContext(ctx, "docker image versions: failed to read an image", slog.Any("err", err))
		return nil
	}
	if stored != nil && stored.RulesVersion == imageversion.RulesVersion &&
		(stored.RetryAfter == nil || time.Now().Before(*stored.RetryAfter)) {
		return stored
	}
	if p.limited[ref.Registry] {
		return stored
	}

	_, creds := s.credentialsFor(ctx, ref.Registry, p.creds)
	rel := models.ImageRelease{
		Repository: ref.String(), Digest: registry.TrimDigest(digest), RulesVersion: imageversion.RulesVersion,
	}
	retry := false

	img, err := s.reg.Image(ctx, ref, registry.NormalizeDigest(digest), creds)
	switch {
	case errors.Is(err, registry.ErrRateLimited):
		p.limited[ref.Registry] = true
		return stored
	case errors.Is(err, registry.ErrNotFound) && installed != nil:
		found := imageversion.Resolve(imageversion.Facts{Repository: ref.String(), Tag: tag, Labels: installed.Labels, Env: installed.Env})
		rel.Version, rel.Source, retry = found.Version, found.Source, true
		if rel.Version == "" {
			// The registry never stated anything about this image.
			rel.Reason = unknownReason(err)
		}
	case err != nil:
		slog.DebugContext(ctx, "docker image versions: image unreadable",
			slog.String("image", logging.Sanitize(ref.String())), slog.String("err", logging.Sanitize(err.Error())))
		if stored != nil {
			rel = *stored
			rel.RulesVersion = imageversion.RulesVersion
		} else {
			rel.Reason = unknownReason(err)
		}
		retry = true
	default:
		facts := imageversion.Facts{
			Repository: ref.String(), Tag: tag, Labels: img.Labels, Annotations: img.Annotations, Env: img.Env,
		}
		names, searchErr := s.namingTags(ctx, ref, creds, img.Digest, facts)
		facts.DigestTags = names
		found := imageversion.Resolve(facts)
		if searchErr != nil {
			if errors.Is(searchErr, registry.ErrRateLimited) {
				p.limited[ref.Registry] = true
				if found.Version == "" {
					return stored
				}
			}
			retry = true
		}
		rel.Version, rel.Source, rel.Reason = found.Version, found.Source, found.Reason
		rel.RegistryTag = imageversion.TagFor(found.Version, names)
		// A version tag may be published later.
		retry = retry || found.Version == ""
		if !img.Created.IsZero() {
			rel.BuiltAt = &img.Created
		}
		for _, d := range img.PlatformDigests {
			rel.PlatformDigests = append(rel.PlatformDigests, registry.TrimDigest(d))
		}
	}

	rel.RetryAfter = nil
	if retry {
		at := time.Now().Add(retryDelay)
		rel.RetryAfter = &at
	}
	rel.ResolvedAt = time.Now()
	if err := s.repo.UpsertImageRelease(ctx, rel); err != nil {
		slog.WarnContext(ctx, "docker image versions: failed to store an image", slog.Any("err", err))
	}
	return &rel
}

// namingTags returns tags verified to name the image: those of the versions the
// image states, and, when that leaves the version unknown, one found among the
// repository's tags.
func (s *Service) namingTags(ctx context.Context, ref registry.Ref, creds registry.Credentials, digest string, facts imageversion.Facts) ([]string, error) {
	stated := imageversion.Candidates(facts)
	if len(stated) > maxStatedTags {
		stated = stated[:maxStatedTags]
	}
	names, err := s.statedTags(ctx, ref, creds, digest, stated)
	if err != nil {
		return names, err
	}
	facts.DigestTags = names
	if found := imageversion.Resolve(facts); found.Version != "" && found.Source != imageversion.SourceTag {
		return names, nil
	}
	if imageversion.IsFixedTag(facts.Tag) {
		return names, nil
	}
	found, err := s.searchTags(ctx, ref, creds, digest, facts.Tag)
	return append(names, found...), err
}

// statedTags checks which of "<version>" and "v<version>" name the digest.
func (s *Service) statedTags(ctx context.Context, ref registry.Ref, creds registry.Credentials, digest string, versions []string) ([]string, error) {
	var names []string
	for _, version := range versions {
		for _, name := range []string{version, "v" + version} {
			got, err := s.reg.Digest(ctx, ref, name, creds)
			if errors.Is(err, registry.ErrNotFound) {
				continue
			}
			if err != nil {
				return names, err
			}
			if got == digest {
				names = append(names, name)
				break
			}
		}
	}
	return names, nil
}

// searchTags looks for version tags naming the digest. Docker Hub lists its
// recent tags with their digests; elsewhere each tag costs one request.
func (s *Service) searchTags(ctx context.Context, ref registry.Ref, creds registry.Credentials, digest, tag string) ([]string, error) {
	if ref.Registry == registry.DockerHub {
		listed, err := s.reg.HubTags(ctx, ref)
		var names []string
		for _, t := range listed {
			if t.Digest == digest {
				names = append(names, t.Name)
			}
		}
		if imageversion.BestTagVersion(names) != "" {
			return names, nil
		}
		if errors.Is(err, registry.ErrRateLimited) {
			// The Hub API has its own quota: the registry may still answer.
			slog.DebugContext(ctx, "docker image versions: Docker Hub API rate limited")
		}
	}

	all, err := s.reg.Tags(ctx, ref, creds)
	if err != nil {
		return nil, err
	}
	for _, name := range imageversion.SearchOrder(all, tag, maxTagSearch) {
		got, err := s.reg.Digest(ctx, ref, name, creds)
		if errors.Is(err, registry.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if got == digest {
			return []string{name}, nil
		}
	}
	return nil, nil
}

// lockRef serialises concurrent refreshes of the same image ref.
func (s *Service) lockRef(ref models.DockerImageRef) func() {
	key := refKey(ref.Image, ref.ImageTag)
	s.mu.Lock()
	m, ok := s.inflight[key]
	if !ok {
		m = &sync.Mutex{}
		s.inflight[key] = m
	}
	s.mu.Unlock()
	m.Lock()
	return m.Unlock
}

// credentialsFor matches a stored RegistryCredential to a registry host. No
// match is not an error: the check is attempted anonymously, which succeeds for
// public images. The credentials of one registry are never used on another.
func (s *Service) credentialsFor(ctx context.Context, host string, stored []models.RegistryCredential) (string, registry.Credentials) {
	out := registry.Credentials{}
	if s.cfg != nil {
		out.Token = s.cfg.GitHubToken
	}
	for _, c := range stored {
		if !sameRegistryHost(c.RegistryHost, host) {
			continue
		}
		u, p, err := s.repo.GetRegistryCredentialAuth(ctx, c.ID)
		if err != nil || u == "" {
			return "", out
		}
		out.Username, out.Password = u, p
		return c.ID, out
	}
	return "", out
}

// sameRegistryHost compares a user-entered registry_host ("ghcr.io",
// "https://ghcr.io/", "docker.io") with the host parsed out of an image ref.
func sameRegistryHost(configured, parsed string) bool {
	norm := func(h string) string {
		h = strings.ToLower(strings.TrimSpace(h))
		h = strings.TrimPrefix(strings.TrimPrefix(h, "https://"), "http://")
		return registry.HostAlias(strings.Trim(h, "/"))
	}
	c, p := norm(configured), norm(parsed)
	return c != "" && c == p
}

func unknownReason(err error) string {
	switch {
	case errors.Is(err, registry.ErrUnauthorized):
		return models.UnknownReasonPrivateRegistry
	case errors.Is(err, registry.ErrNotFound):
		return models.UnknownReasonTagMissing
	case errors.Is(err, registry.ErrRateLimited):
		return models.UnknownReasonRateLimited
	}
	return models.UnknownReasonRegistryUnreachable
}

// friendlyRegistryError turns a registry failure into something an operator can
// act on; it is what a tracker shows.
func friendlyRegistryError(err error, tag string, hadCreds bool) string {
	if tag == "latest" && errors.Is(err, registry.ErrNotFound) {
		return "tag latest introuvable pour cette image; utilisez un tag versionne (ex: v4, v4.4, v4.4.1)"
	}
	if !hadCreds && errors.Is(err, registry.ErrUnauthorized) {
		return "registre privé : aucun identifiant enregistré ne correspond à cet hôte de registre"
	}
	return err.Error()
}
