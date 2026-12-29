// Package releasetracker is the application/service layer for release trackers
// (git + docker) and registry credentials. The HTTP use-cases sit behind a
// Repository port; the polling/dispatch/notify pipeline is background work and
// uses the concrete *database.DB + gitprovider + dispatcher + notification hub.
package releasetracker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/serversupervisor/server/internal/config"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/dispatch"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/registry"
	"github.com/serversupervisor/server/internal/services/notifychannels"
	"github.com/serversupervisor/server/internal/services/push"
	"github.com/serversupervisor/server/internal/ws"
)

// imageVersions is the port onto the ambient Docker image-version engine
// (internal/services/dockerversions). The tracker poller no longer talks to a
// registry itself: it asks this shared cache what the latest digest is and
// limits itself to "is that new, and should I dispatch/notify for it".
type imageVersions interface {
	Latest(ctx context.Context, image, tag string) (models.DockerImageVersion, error)
}

// Poller runs the background release-tracking pipeline (poll → detect → dispatch →
// notify). Background work, so it uses the concrete *database.DB.
type Poller struct {
	db         *database.DB
	cfg        *config.Config
	dispatcher *dispatch.Dispatcher
	notifHub   *ws.NotificationHub
	dispatch   *notifychannels.Dispatcher
	images     imageVersions
}

func NewPoller(db *database.DB, cfg *config.Config, dispatcher *dispatch.Dispatcher, notifHub *ws.NotificationHub, pushSvc *push.Service, images imageVersions) *Poller {
	return &Poller{
		db: db, cfg: cfg, dispatcher: dispatcher, notifHub: notifHub,
		dispatch: notifychannels.NewDispatcher(cfg, pushSvc),
		images:   images,
	}
}

// CheckAll polls every enabled tracker once.
func (s *Poller) CheckAll(ctx context.Context) {
	trackers, err := s.db.GetEnabledReleaseTrackers(ctx)
	if err != nil {
		slog.ErrorContext(ctx, fmt.Sprintf("Release tracker poller: failed to fetch trackers: %v", err))
		return
	}
	for _, t := range trackers {
		if ctx.Err() != nil {
			return
		}
		s.CheckOne(ctx, t)
	}
}

// CheckOne polls a single tracker (git or docker).
func (s *Poller) CheckOne(ctx context.Context, t models.ReleaseTracker) {
	switch t.TrackerType {
	case "docker":
		s.checkOneDocker(ctx, t)
	default: // "git"
		s.checkOneGit(ctx, t)
	}
}

func (s *Poller) checkOneGit(ctx context.Context, t models.ReleaseTracker) {
	providerClient := newGitClient(s.cfg, t)
	tag, releaseURL, releaseName, err := providerClient.FetchLatestRelease(t.RepoOwner, t.RepoName)
	cooldown := time.Duration(t.CooldownHours) * time.Hour
	if err != nil {
		slog.ErrorContext(ctx, fmt.Sprintf("Git tracker %s (%s/%s): fetch error: %v", t.Name, t.RepoOwner, t.RepoName, err))
		_ = s.db.UpdateReleaseTrackerError(ctx, t.ID, gitProviderPollError(err))
		return
	}
	if tag == "" {
		_ = s.db.UpdateReleaseTrackerError(ctx, t.ID, "aucune release ou tag trouvé sur ce dépôt")
		return
	}

	if t.LastReleaseTag == "" {
		slog.InfoContext(ctx, fmt.Sprintf("Git tracker %s: initial tag recorded: %s", t.Name, tag))
		_ = s.db.UpdateReleaseTrackerLastSeen(ctx, t.ID, tag, false)
		return
	}

	if tag == t.LastReleaseTag {
		_ = s.db.UpdateReleaseTrackerLastSeen(ctx, t.ID, "", false)
		if cooldown > 0 && t.HostID != "" && t.CustomTaskID != "" && t.LastReleaseDetectedAt != nil && (t.LastTriggeredAt == nil || t.LastTriggeredAt.Before(*t.LastReleaseDetectedAt)) {
			if time.Since(*t.LastReleaseDetectedAt) >= cooldown {
				slog.InfoContext(ctx, fmt.Sprintf("Git tracker %s: cooldown elapsed (%dh) for %s → dispatching", t.Name, t.CooldownHours, tag))
				s.DispatchGitRelease(ctx, t, tag, releaseURL, releaseName)
			}
		}
		return
	}

	_ = s.db.UpdateReleaseTrackerDetected(ctx, t.ID, tag)
	s.notifyDetected(ctx, t, tag, releaseURL, releaseName)
	if t.HostID == "" || t.CustomTaskID == "" {
		slog.InfoContext(ctx, fmt.Sprintf("Git tracker %s: new release %s detected (monitor-only, no task dispatched)", t.Name, tag))
		return
	}
	if cooldown > 0 {
		slog.InfoContext(ctx, fmt.Sprintf("Git tracker %s: new release %s detected (cooldown=%dh) — deployment delayed", t.Name, tag, t.CooldownHours))
		return
	}
	slog.InfoContext(ctx, fmt.Sprintf("Git tracker %s: new release %s (was %s) → dispatching task %s on host %s", t.Name, tag, t.LastReleaseTag, t.CustomTaskID, t.HostID))
	s.DispatchGitRelease(ctx, t, tag, releaseURL, releaseName)
}

func (s *Poller) checkOneDocker(ctx context.Context, t models.ReleaseTracker) {
	if t.DockerImage == "" {
		_ = s.db.UpdateReleaseTrackerError(ctx, t.ID, "docker_image manquant")
		return
	}
	tag := t.DockerTag
	if tag == "" {
		tag = "latest"
	}
	cooldown := time.Duration(t.CooldownHours) * time.Hour

	// Single source of truth: the ambient engine owns every registry call and
	// its own credential matching, so a tracker's explicit
	// registry_credentials_id no longer drives a second, independent fetch.
	latest, err := s.images.Latest(ctx, t.DockerImage, tag)
	if err != nil {
		slog.ErrorContext(ctx, fmt.Sprintf("Docker tracker %s (%s:%s): fetch error: %v", t.Name, t.DockerImage, tag, err))
		_ = s.db.UpdateReleaseTrackerError(ctx, t.ID, err.Error())
		return
	}
	digest := latest.LatestDigest
	if digest == "" {
		errMsg := latest.LastError
		if errMsg == "" {
			errMsg = "digest vide retourné par le registre"
		}
		_ = s.db.UpdateReleaseTrackerError(ctx, t.ID, errMsg)
		return
	}

	resolvedVersion := tag
	if latest.LatestTag != "" {
		resolvedVersion = latest.LatestTag
		if resolvedVersion != tag {
			slog.InfoContext(ctx, fmt.Sprintf("Docker tracker %s: resolved mutable tag %q to %q", t.Name, tag, resolvedVersion))
		}
	}

	if t.LatestImageDigest == "" {
		slog.InfoContext(ctx, fmt.Sprintf("Docker tracker %s: initial digest recorded for %s:%s", t.Name, t.DockerImage, tag))
		_ = s.db.UpdateReleaseTrackerDigest(ctx, t.ID, digest)
		_ = s.db.UpdateReleaseTrackerLastSeen(ctx, t.ID, resolvedVersion, false)
		_ = s.db.StoreTrackerTagDigest(ctx, t.ID, resolvedVersion, digest)
		return
	}

	if registry.TrimDigest(digest) == registry.TrimDigest(t.LatestImageDigest) {
		// Same image: nothing to deploy. A better tag for it (verified on the
		// registry) replaces the recorded one, without counting as a release.
		if resolvedVersion != tag && t.LastReleaseTag != resolvedVersion {
			_ = s.db.UpdateReleaseTrackerLastSeen(ctx, t.ID, resolvedVersion, false)
			_ = s.db.StoreTrackerTagDigest(ctx, t.ID, resolvedVersion, digest)
		} else {
			_ = s.db.UpdateReleaseTrackerLastSeen(ctx, t.ID, "", false)
		}
		if cooldown > 0 && trackerHasDispatchTarget(t) && t.LastReleaseDetectedAt != nil && (t.LastTriggeredAt == nil || t.LastTriggeredAt.Before(*t.LastReleaseDetectedAt)) {
			if time.Since(*t.LastReleaseDetectedAt) >= cooldown {
				slog.InfoContext(ctx, fmt.Sprintf("Docker tracker %s: cooldown elapsed (%dh) for %s:%s → dispatching", t.Name, t.CooldownHours, t.DockerImage, tag))
				s.DispatchDockerTracker(ctx, t, tag, resolvedVersion, digest, digest)
				// Just dispatched — the agent hasn't reported back yet, so a
				// drift check this cycle would compare against stale state.
				return
			}
		}
		// Registry hasn't moved — nothing new to deploy from that angle, and we
		// didn't just dispatch a cooldown-delayed update above. For an opt-in
		// reconciling compose tracker, the actually-running container may still
		// have drifted from what we last deployed anyway (manual change, silent
		// failure, ...); GitOps-style, pull it back into line.
		s.reconcileComposeDrift(ctx, t, tag, resolvedVersion, digest)
		return
	}

	oldDigest := t.LatestImageDigest
	_ = s.db.UpdateReleaseTrackerDigest(ctx, t.ID, digest)
	_ = s.db.StoreTrackerTagDigest(ctx, t.ID, resolvedVersion, digest)
	_ = s.db.UpdateReleaseTrackerDetected(ctx, t.ID, resolvedVersion)
	s.notifyDetected(ctx, t, resolvedVersion, "", t.DockerImage+":"+tag)

	if !trackerHasDispatchTarget(t) {
		slog.InfoContext(ctx, fmt.Sprintf("Docker tracker %s: new digest for %s:%s (monitor-only, no task dispatched)", t.Name, t.DockerImage, tag))
		_ = s.db.UpdateReleaseTrackerLastSeen(ctx, t.ID, resolvedVersion, false)
		return
	}
	if cooldown > 0 {
		slog.InfoContext(ctx, fmt.Sprintf("Docker tracker %s: new digest for %s:%s detected (cooldown=%dh) — deployment delayed", t.Name, t.DockerImage, tag, t.CooldownHours))
		return
	}
	slog.InfoContext(ctx, fmt.Sprintf("Docker tracker %s: new digest for %s:%s → dispatching (%s) on host %s", t.Name, t.DockerImage, tag, t.UpdateAction, t.HostID))
	s.DispatchDockerTracker(ctx, t, tag, resolvedVersion, oldDigest, digest)
}

// reconcileComposeDrift is the GitOps-style self-healing check: called only
// when the registry digest is unchanged (checkOneDocker already handled the
// "new version" case via a normal dispatch). It re-applies the tracker's
// last-known-good digest if the actually-deployed container has drifted away
// from it — e.g. someone ran `docker compose up` with a different image, or a
// previous deployment failed after partially applying. A no-op for anything
// but an opt-in (ReconcileDrift), compose-mode tracker with a real dispatch
// target; TrackerDriftDetected is also what powers the read-only
// DriftDetected flag surfaced to the frontend when ReconcileDrift is off.
func (s *Poller) reconcileComposeDrift(ctx context.Context, t models.ReleaseTracker, tag, resolvedVersion, digest string) {
	if !t.ReconcileDrift || t.UpdateAction != "compose" || !trackerHasDispatchTarget(t) {
		return
	}
	drifted, err := s.db.TrackerDriftDetected(ctx, t)
	if err != nil || !drifted {
		return
	}
	slog.InfoContext(ctx, fmt.Sprintf("Compose tracker %s: drift detected on %s (deployed container no longer matches %s) → reconciling", t.Name, t.ComposeProject, digest))
	s.dispatchComposeUpdate(ctx, t, tag, resolvedVersion, digest, true)
}

// ===== dispatch =====

// DispatchGitRelease dispatches a git tracker's custom task with release env vars.
func (s *Poller) DispatchGitRelease(ctx context.Context, t models.ReleaseTracker, tag, releaseURL, releaseName string) {
	if running, _ := s.db.GetRunningExecutionForReleaseTracker(ctx, t.ID); running {
		slog.InfoContext(ctx, fmt.Sprintf("Git tracker %s: skipping dispatch (already running)", t.Name))
		_ = s.db.UpdateReleaseTrackerLastSeen(ctx, t.ID, tag, false)
		return
	}
	exec, err := s.db.CreateReleaseTrackerExecution(ctx, models.ReleaseTrackerExecution{
		TrackerID: t.ID, TagName: tag, ReleaseURL: releaseURL, ReleaseName: releaseName, Status: "pending",
	})
	if err != nil {
		slog.ErrorContext(ctx, fmt.Sprintf("Git tracker %s: failed to create execution: %v", t.Name, err))
		return
	}
	envPayload, _ := json.Marshal(map[string]any{"env": map[string]string{
		"SS_REPO_NAME": t.RepoOwner + "/" + t.RepoName, "SS_TAG_NAME": tag,
		"SS_RELEASE_URL": releaseURL, "SS_RELEASE_NAME": releaseName, "SS_TRACKER_NAME": t.Name,
	}})
	username := fmt.Sprintf("tracker:%s", t.Name)
	result, err := s.dispatcher.Create(ctx, dispatch.Request{
		HostID: t.HostID, Module: "custom", Action: "run", Target: t.CustomTaskID,
		Payload: string(envPayload), TriggeredBy: username,
		Audit: &dispatch.AuditLogRequest{
			Username: username, Action: "release_trigger", HostID: t.HostID, IPAddress: "poller",
			Details: fmt.Sprintf(`{"tracker_id":%q,"repo":%q,"tag":%q}`, t.ID, t.RepoOwner+"/"+t.RepoName, tag),
		},
	})
	if err != nil {
		slog.ErrorContext(ctx, fmt.Sprintf("Git tracker %s: failed to create command: %v", t.Name, err))
		now := time.Now()
		_ = s.db.UpdateReleaseTrackerExecutionStatus(ctx, exec.ID, "failed", &now)
		return
	}
	_ = s.db.UpdateReleaseTrackerExecutionCommandID(ctx, exec.ID, result.Command.ID)
	_ = s.db.MarkReleaseTrackerTriggered(ctx, t.ID)
}

// RunDockerTracker is the manual "run now": unlike an automatic dispatch, it
// deploys even when the host already runs the published image.
func (s *Poller) RunDockerTracker(ctx context.Context, t models.ReleaseTracker, tag, version, digest string) {
	if t.UpdateAction == "compose" {
		s.dispatchComposeUpdate(ctx, t, tag, version, digest, false)
		return
	}
	s.dispatchDockerUpdate(ctx, t, tag, version, digest, digest)
}

// DispatchDockerTracker routes a docker tracker to the compose module or the
// legacy tasks.yaml command depending on its update_action.
func (s *Poller) DispatchDockerTracker(ctx context.Context, t models.ReleaseTracker, tag, resolvedVersion, oldDigest, newDigest string) {
	if t.UpdateAction == "compose" {
		s.dispatchComposeUpdate(ctx, t, tag, resolvedVersion, newDigest, true)
		return
	}
	s.dispatchDockerUpdate(ctx, t, tag, resolvedVersion, oldDigest, newDigest)
}

func (s *Poller) dispatchDockerUpdate(ctx context.Context, t models.ReleaseTracker, tag, resolvedVersion, oldDigest, newDigest string) {
	if running, _ := s.db.GetRunningExecutionForReleaseTracker(ctx, t.ID); running {
		slog.InfoContext(ctx, fmt.Sprintf("Docker tracker %s: skipping dispatch (already running)", t.Name))
		_ = s.db.UpdateReleaseTrackerLastSeen(ctx, t.ID, resolvedVersion, false)
		return
	}
	imageFull := t.DockerImage + ":" + tag
	exec, err := s.db.CreateReleaseTrackerExecution(ctx, models.ReleaseTrackerExecution{
		TrackerID: t.ID, TagName: resolvedVersion, ReleaseName: imageFull, Status: "pending",
	})
	if err != nil {
		slog.ErrorContext(ctx, fmt.Sprintf("Docker tracker %s: failed to create execution: %v", t.Name, err))
		return
	}
	envPayload, _ := json.Marshal(map[string]any{"env": map[string]string{
		"SS_IMAGE_NAME": imageFull, "SS_IMAGE_TAG": tag, "SS_IMAGE_VERSION": resolvedVersion,
		"SS_OLD_DIGEST": oldDigest, "SS_NEW_DIGEST": newDigest, "SS_TRACKER_NAME": t.Name,
	}})
	username := fmt.Sprintf("tracker:%s", t.Name)
	result, err := s.dispatcher.Create(ctx, dispatch.Request{
		HostID: t.HostID, Module: "custom", Action: "run", Target: t.CustomTaskID,
		Payload: string(envPayload), TriggeredBy: username,
		Audit: &dispatch.AuditLogRequest{
			Username: username, Action: "docker_tracker_trigger", HostID: t.HostID, IPAddress: "poller",
			Details: fmt.Sprintf(`{"tracker_id":%q,"image":%q,"digest":%q}`, t.ID, imageFull, newDigest),
		},
	})
	if err != nil {
		slog.ErrorContext(ctx, fmt.Sprintf("Docker tracker %s: failed to create command: %v", t.Name, err))
		now := time.Now()
		_ = s.db.UpdateReleaseTrackerExecutionStatus(ctx, exec.ID, "failed", &now)
		return
	}
	_ = s.db.UpdateReleaseTrackerExecutionCommandID(ctx, exec.ID, result.Command.ID)
	_ = s.db.MarkReleaseTrackerTriggered(ctx, t.ID)
}

func (s *Poller) dispatchComposeUpdate(ctx context.Context, t models.ReleaseTracker, tag, resolvedVersion, newDigest string, skipCurrent bool) {
	if running, _ := s.db.GetRunningExecutionForReleaseTracker(ctx, t.ID); running {
		slog.InfoContext(ctx, fmt.Sprintf("Compose tracker %s: skipping dispatch (already running)", t.Name))
		_ = s.db.UpdateReleaseTrackerLastSeen(ctx, t.ID, resolvedVersion, false)
		return
	}
	if newDigest != "" && skipCurrent {
		if _, current, _ := s.db.DeployedImageState(ctx, t.HostID, t.DockerImage, t.DockerTag, newDigest); current {
			slog.InfoContext(ctx, fmt.Sprintf("Compose tracker %s: deployed digest already current, skipping update", t.Name))
			_ = s.db.UpdateReleaseTrackerLastSeen(ctx, t.ID, resolvedVersion, false)
			return
		}
	}
	imageFull := t.DockerImage + ":" + tag
	exec, err := s.db.CreateReleaseTrackerExecution(ctx, models.ReleaseTrackerExecution{
		TrackerID: t.ID, TagName: resolvedVersion, ReleaseName: imageFull, Status: "pending",
	})
	if err != nil {
		slog.ErrorContext(ctx, fmt.Sprintf("Compose tracker %s: failed to create execution: %v", t.Name, err))
		return
	}
	payload := map[string]any{
		"service": t.ComposeService, "pre_task_id": t.PreUpdateTaskID, "post_task_id": t.PostUpdateTaskID,
		"cleanup": t.CleanupAfterUpdate, "healthcheck_timeout_sec": t.HealthcheckTimeoutSec, "rollback": t.RollbackOnFailure,
		"env": map[string]string{
			"SS_IMAGE_NAME": imageFull, "SS_IMAGE_TAG": tag, "SS_IMAGE_VERSION": resolvedVersion,
			"SS_NEW_DIGEST": newDigest, "SS_TRACKER_NAME": t.Name,
		},
	}
	envPayload, _ := json.Marshal(payload)
	username := fmt.Sprintf("tracker:%s", t.Name)
	result, err := s.dispatcher.Create(ctx, dispatch.Request{
		HostID: t.HostID, Module: "compose", Action: "update", Target: t.ComposeProject,
		Payload: string(envPayload), TriggeredBy: username,
		Audit: &dispatch.AuditLogRequest{
			Username: username, Action: "compose_tracker_trigger", HostID: t.HostID, IPAddress: "poller",
			Details: fmt.Sprintf(`{"tracker_id":%q,"project":%q,"image":%q,"digest":%q}`, t.ID, t.ComposeProject, imageFull, newDigest),
		},
	})
	if err != nil {
		slog.ErrorContext(ctx, fmt.Sprintf("Compose tracker %s: failed to create command: %v", t.Name, err))
		now := time.Now()
		_ = s.db.UpdateReleaseTrackerExecutionStatus(ctx, exec.ID, "failed", &now)
		return
	}
	_ = s.db.UpdateReleaseTrackerExecutionCommandID(ctx, exec.ID, result.Command.ID)
	_ = s.db.MarkReleaseTrackerTriggered(ctx, t.ID)
}

// notifyDetected pushes a "release detected" browser notification. Detection
// only ever supports the "browser" channel (unlike execution completion,
// which also supports smtp/ntfy) — that's an intentional, pre-existing
// restriction, preserved here by never forwarding anything but "browser" to
// the shared dispatcher even if other channels are present in NotifyChannels.
func (s *Poller) notifyDetected(ctx context.Context, t models.ReleaseTracker, version, releaseURL, releaseName string) {
	hasBrowser := false
	for _, ch := range t.NotifyChannels {
		if ch == "browser" {
			hasBrowser = true
			break
		}
	}
	if !hasBrowser {
		return
	}
	label := "Git"
	if t.TrackerType == "docker" {
		label = "Docker"
	}
	versionLabel := version
	if versionLabel == "" {
		versionLabel = "inconnue"
	}

	s.dispatch.Send(ctx, notifychannels.Event{
		LogID:    "tracker:" + t.ID,
		Channels: []string{"browser"},
		OnBrowser: func() {
			if s.notifHub == nil {
				return
			}
			s.notifHub.Broadcast(models.WSReleaseTrackerMessage{
				Type: "release_tracker_detected",
				Notification: models.WSReleaseTrackerNotification{
					TrackerID: t.ID, TrackerName: t.Name, TrackerType: t.TrackerType,
					Version: version, ReleaseURL: releaseURL, ReleaseName: releaseName,
					Status: "detected", Label: label, TriggeredAt: time.Now().UTC(),
				},
			})
		},
		Push: &push.Payload{
			Title:  fmt.Sprintf("%s tracker : %s", label, t.Name),
			Body:   fmt.Sprintf("Nouvelle version détectée : %s", versionLabel),
			Tag:    fmt.Sprintf("tracker-detected-%s-%s", t.ID, versionLabel),
			URL:    fmt.Sprintf("/release-trackers/%s", t.ID),
			Status: "detected",
		},
	})
}

// ===== pure helpers =====

// trackerHasDispatchTarget reports whether a tracker is configured to deploy.
func trackerHasDispatchTarget(t models.ReleaseTracker) bool {
	if t.UpdateAction == "compose" {
		return t.HostID != "" && t.ComposeProject != ""
	}
	return t.HostID != "" && t.CustomTaskID != ""
}
