package database

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/lib/pq"
	"github.com/serversupervisor/server/internal/imageversion"
	"github.com/serversupervisor/server/internal/models"
)

// ========== Release Trackers ==========

// nullStrTracker maps "" to SQL NULL for nullable text/uuid columns.
func nullStrTracker(s string) sql.NullString {
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}

// applyComposeFields copies scanned compose-update columns onto a tracker.
// Column order matches composeSelectCols.
func applyComposeFields(t *models.ReleaseTracker,
	updateAction string,
	composeProject, composeService, preTask, postTask, regCredID sql.NullString,
	cleanup, rollback, reconcileDrift bool, healthTimeout int) {
	t.UpdateAction = updateAction
	t.ComposeProject = composeProject.String
	t.ComposeService = composeService.String
	t.PreUpdateTaskID = preTask.String
	t.PostUpdateTaskID = postTask.String
	t.RegistryCredentialsID = regCredID.String
	t.CleanupAfterUpdate = cleanup
	t.RollbackOnFailure = rollback
	t.HealthcheckTimeoutSec = healthTimeout
	t.ReconcileDrift = reconcileDrift
}

func (db *DB) CreateReleaseTracker(ctx context.Context, t models.ReleaseTracker) (*models.ReleaseTracker, error) {
	channels := t.NotifyChannels
	if channels == nil {
		channels = []string{}
	}
	if t.TrackerType == "" {
		t.TrackerType = "git"
	}
	if t.UpdateAction == "" {
		t.UpdateAction = "custom"
	}
	var result models.ReleaseTracker
	var hostID sql.NullString
	if t.HostID != "" {
		hostID = sql.NullString{String: t.HostID, Valid: true}
	}
	var scannedHostID sql.NullString
	err := db.conn.QueryRowContext(ctx,
		`INSERT INTO release_trackers
		 (name, tracker_type, provider, repo_owner, repo_name, docker_image, docker_tag, host_id, custom_task_id,
		  notify_channels, notify_on_release, enabled, cooldown_hours,
		  update_action, compose_project, compose_service, pre_update_task_id, post_update_task_id,
		  cleanup_after_update, healthcheck_timeout_sec, rollback_on_failure, registry_credentials_id, reconcile_drift,
		  git_base_url, git_token)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25)
		 RETURNING id, name, tracker_type, provider, repo_owner, repo_name, docker_image, docker_tag,
		           host_id, custom_task_id, last_release_tag, cooldown_hours, last_release_detected_at, last_checked_at, last_triggered_at,
		           notify_channels, notify_on_release, enabled, created_at`,
		t.Name, t.TrackerType, t.Provider, t.RepoOwner, t.RepoName, t.DockerImage, t.DockerTag,
		hostID, t.CustomTaskID, pq.Array(channels), t.NotifyOnRelease, t.Enabled, t.CooldownHours,
		t.UpdateAction, nullStrTracker(t.ComposeProject), nullStrTracker(t.ComposeService),
		nullStrTracker(t.PreUpdateTaskID), nullStrTracker(t.PostUpdateTaskID),
		t.CleanupAfterUpdate, t.HealthcheckTimeoutSec, t.RollbackOnFailure, nullStrTracker(t.RegistryCredentialsID), t.ReconcileDrift,
		t.GitBaseURL, t.GitToken,
	).Scan(
		&result.ID, &result.Name, &result.TrackerType, &result.Provider, &result.RepoOwner, &result.RepoName,
		&result.DockerImage, &result.DockerTag, &scannedHostID, &result.CustomTaskID, &result.LastReleaseTag,
		&result.CooldownHours, &result.LastReleaseDetectedAt,
		&result.LastCheckedAt, &result.LastTriggeredAt,
		pq.Array(&result.NotifyChannels), &result.NotifyOnRelease,
		&result.Enabled, &result.CreatedAt,
	)
	result.HostID = scannedHostID.String
	if err != nil {
		return nil, err
	}
	if result.NotifyChannels == nil {
		result.NotifyChannels = []string{}
	}
	// Compose fields are echoed from the input since they were just persisted.
	result.UpdateAction = t.UpdateAction
	result.ComposeProject = t.ComposeProject
	result.ComposeService = t.ComposeService
	result.PreUpdateTaskID = t.PreUpdateTaskID
	result.PostUpdateTaskID = t.PostUpdateTaskID
	result.CleanupAfterUpdate = t.CleanupAfterUpdate
	result.HealthcheckTimeoutSec = t.HealthcheckTimeoutSec
	result.RollbackOnFailure = t.RollbackOnFailure
	result.RegistryCredentialsID = t.RegistryCredentialsID
	result.ReconcileDrift = t.ReconcileDrift
	result.GitBaseURL = t.GitBaseURL
	result.HasGitToken = t.GitToken != ""
	return &result, nil
}

func (db *DB) ListReleaseTrackers(ctx context.Context) ([]models.ReleaseTracker, error) {
	rows, err := db.conn.QueryContext(ctx,
		`SELECT t.id, t.name, t.tracker_type, t.provider, t.repo_owner, t.repo_name,
		        t.docker_image, t.docker_tag,
		        t.host_id, t.custom_task_id, t.last_release_tag, t.latest_image_digest, t.cooldown_hours, t.last_release_detected_at,
		        t.last_checked_at, t.last_triggered_at, t.last_error,
		        t.notify_channels, t.notify_on_release, t.enabled, t.created_at,
		        COALESCE(h.name, '') AS host_name,
		        t.update_action, t.compose_project, t.compose_service, t.pre_update_task_id, t.post_update_task_id,
		        t.cleanup_after_update, t.healthcheck_timeout_sec, t.rollback_on_failure, t.registry_credentials_id, t.reconcile_drift,
		        t.git_base_url, (t.git_token <> ''),
		        le.id, le.command_id, le.tag_name, le.release_url, le.release_name,
		        le.status, le.triggered_at, le.completed_at
		 FROM release_trackers t
		 LEFT JOIN hosts h ON h.id = t.host_id
		 LEFT JOIN LATERAL (
		   SELECT id, command_id, tag_name, release_url, release_name, status, triggered_at, completed_at
		   FROM release_tracker_executions
		   WHERE tracker_id = t.id
		   ORDER BY triggered_at DESC LIMIT 1
		 ) le ON TRUE
		 ORDER BY t.created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []models.ReleaseTracker
	for rows.Next() {
		var t models.ReleaseTracker
		var hostID sql.NullString
		var updateAction string
		var composeProject, composeService, preTask, postTask, regCredID sql.NullString
		var cleanup, rollback, reconcileDrift bool
		var healthTimeout int
		var leID, leTag, leURL, leName, leStatus sql.NullString
		var leCommandID sql.NullString
		var leTriggered sql.NullTime
		var leCompleted sql.NullTime
		if err := rows.Scan(
			&t.ID, &t.Name, &t.TrackerType, &t.Provider, &t.RepoOwner, &t.RepoName,
			&t.DockerImage, &t.DockerTag,
			&hostID, &t.CustomTaskID, &t.LastReleaseTag, &t.LatestImageDigest, &t.CooldownHours, &t.LastReleaseDetectedAt,
			&t.LastCheckedAt, &t.LastTriggeredAt, &t.LastError,
			pq.Array(&t.NotifyChannels), &t.NotifyOnRelease, &t.Enabled, &t.CreatedAt,
			&t.HostName,
			&updateAction, &composeProject, &composeService, &preTask, &postTask,
			&cleanup, &healthTimeout, &rollback, &regCredID, &reconcileDrift,
			&t.GitBaseURL, &t.HasGitToken,
			&leID, &leCommandID, &leTag, &leURL, &leName, &leStatus, &leTriggered, &leCompleted,
		); err != nil {
			return nil, err
		}
		t.HostID = hostID.String
		applyComposeFields(&t, updateAction, composeProject, composeService, preTask, postTask, regCredID, cleanup, rollback, reconcileDrift, healthTimeout)
		if t.NotifyChannels == nil {
			t.NotifyChannels = []string{}
		}
		if leID.Valid {
			exec := &models.ReleaseTrackerExecution{
				ID:          leID.String,
				TrackerID:   t.ID,
				TagName:     leTag.String,
				ReleaseURL:  leURL.String,
				ReleaseName: leName.String,
				Status:      leStatus.String,
				TriggeredAt: leTriggered.Time,
			}
			if leCommandID.Valid {
				exec.CommandID = &leCommandID.String
			}
			if leCompleted.Valid {
				exec.CompletedAt = &leCompleted.Time
			}
			t.LastExecution = exec
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (db *DB) GetReleaseTrackerByID(ctx context.Context, id string) (*models.ReleaseTracker, error) {
	var t models.ReleaseTracker
	var hostID sql.NullString
	var updateAction string
	var composeProject, composeService, preTask, postTask, regCredID sql.NullString
	var cleanup, rollback, reconcileDrift bool
	var healthTimeout int
	err := db.conn.QueryRowContext(ctx,
		`SELECT t.id, t.name, t.tracker_type, t.provider, t.repo_owner, t.repo_name,
		        t.docker_image, t.docker_tag,
		        t.host_id, t.custom_task_id, t.last_release_tag, t.latest_image_digest, t.cooldown_hours, t.last_release_detected_at,
		        t.last_checked_at, t.last_triggered_at, t.last_error,
		        t.notify_channels, t.notify_on_release, t.enabled, t.created_at,
		        COALESCE(h.name, '') AS host_name,
		        t.update_action, t.compose_project, t.compose_service, t.pre_update_task_id, t.post_update_task_id,
		        t.cleanup_after_update, t.healthcheck_timeout_sec, t.rollback_on_failure, t.registry_credentials_id, t.reconcile_drift,
		        t.git_base_url, t.git_token
		 FROM release_trackers t
		 LEFT JOIN hosts h ON h.id = t.host_id
		 WHERE t.id = $1`, id,
	).Scan(
		&t.ID, &t.Name, &t.TrackerType, &t.Provider, &t.RepoOwner, &t.RepoName,
		&t.DockerImage, &t.DockerTag,
		&hostID, &t.CustomTaskID, &t.LastReleaseTag, &t.LatestImageDigest, &t.CooldownHours, &t.LastReleaseDetectedAt,
		&t.LastCheckedAt, &t.LastTriggeredAt, &t.LastError,
		pq.Array(&t.NotifyChannels), &t.NotifyOnRelease, &t.Enabled, &t.CreatedAt,
		&t.HostName,
		&updateAction, &composeProject, &composeService, &preTask, &postTask,
		&cleanup, &healthTimeout, &rollback, &regCredID, &reconcileDrift,
		&t.GitBaseURL, &t.GitToken,
	)
	t.HasGitToken = t.GitToken != ""
	t.HostID = hostID.String
	if err != nil {
		return nil, err
	}
	applyComposeFields(&t, updateAction, composeProject, composeService, preTask, postTask, regCredID, cleanup, rollback, reconcileDrift, healthTimeout)
	if t.NotifyChannels == nil {
		t.NotifyChannels = []string{}
	}
	return &t, nil
}

func (db *DB) UpdateReleaseTracker(ctx context.Context, id string, t models.ReleaseTracker) error {
	channels := t.NotifyChannels
	if channels == nil {
		channels = []string{}
	}
	if t.TrackerType == "" {
		t.TrackerType = "git"
	}
	if t.UpdateAction == "" {
		t.UpdateAction = "custom"
	}
	var hostID sql.NullString
	if t.HostID != "" {
		hostID = sql.NullString{String: t.HostID, Valid: true}
	}
	_, err := db.conn.ExecContext(ctx,
		`UPDATE release_trackers SET
		   name=$1, tracker_type=$2, provider=$3, repo_owner=$4, repo_name=$5,
		   docker_image=$6, docker_tag=$7,
		   host_id=$8, custom_task_id=$9,
		   notify_channels=$10, notify_on_release=$11, enabled=$12, cooldown_hours=$13,
		   update_action=$15, compose_project=$16, compose_service=$17,
		   pre_update_task_id=$18, post_update_task_id=$19,
		   cleanup_after_update=$20, healthcheck_timeout_sec=$21, rollback_on_failure=$22,
		   registry_credentials_id=$23, reconcile_drift=$24,
		   git_base_url=$25,
		   git_token=CASE WHEN $27 THEN '' WHEN $26 <> '' THEN $26 ELSE git_token END
		 WHERE id=$14`,
		t.Name, t.TrackerType, t.Provider, t.RepoOwner, t.RepoName,
		t.DockerImage, t.DockerTag,
		hostID, t.CustomTaskID,
		pq.Array(channels), t.NotifyOnRelease, t.Enabled, t.CooldownHours,
		id,
		t.UpdateAction, nullStrTracker(t.ComposeProject), nullStrTracker(t.ComposeService),
		nullStrTracker(t.PreUpdateTaskID), nullStrTracker(t.PostUpdateTaskID),
		t.CleanupAfterUpdate, t.HealthcheckTimeoutSec, t.RollbackOnFailure, nullStrTracker(t.RegistryCredentialsID), t.ReconcileDrift,
		t.GitBaseURL, t.GitToken, t.ClearGitToken,
	)
	return err
}

func (db *DB) DeleteReleaseTracker(ctx context.Context, id string) error {
	_, err := db.conn.ExecContext(ctx, `DELETE FROM release_trackers WHERE id=$1`, id)
	return err
}

// ListTrackableContainers returns compose-managed containers (across hosts) that
// do not yet have a docker release tracker, for the auto-discovery UI. Results
// are deduplicated by (host, image, tag, project, service).
func (db *DB) ListTrackableContainers(ctx context.Context) ([]models.TrackableContainer, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT DISTINCT
		    dc.host_id,
		    COALESCE(h.name, '') AS host_name,
		    dc.image,
		    dc.image_tag,
		    COALESCE(dc.labels->>'com.docker.compose.project', '') AS compose_project,
		    COALESCE(dc.labels->>'com.docker.compose.service', '') AS compose_service
		FROM docker_containers dc
		JOIN hosts h ON h.id = dc.host_id
		WHERE dc.image <> ''
		  AND COALESCE(dc.labels->>'com.docker.compose.project', '') <> ''
		  AND NOT EXISTS (
		    SELECT 1 FROM release_trackers rt
		    WHERE rt.tracker_type = 'docker'
		      AND rt.docker_image = dc.image
		      AND COALESCE(rt.host_id, '') = dc.host_id
		  )
		ORDER BY host_name, dc.image, dc.image_tag`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]models.TrackableContainer, 0)
	for rows.Next() {
		var tc models.TrackableContainer
		if err := rows.Scan(&tc.HostID, &tc.HostName, &tc.Image, &tc.ImageTag, &tc.ComposeProject, &tc.ComposeService); err != nil {
			return nil, err
		}
		out = append(out, tc)
	}
	return out, rows.Err()
}

// ListPickableContainers returns every running container across hosts, for the
// single-tracker container picker that replaced the free-text image/tag inputs.
// Unlike ListTrackableContainers it applies no compose-label filter and does not
// hide already-tracked images: a manual tracker only needs an image reference,
// and hiding a container because some other tracker already watches its image
// would make the picker silently incomplete (a second tracker with a different
// update action on the same image is legitimate). Tracked flags the ones that
// already have a docker tracker so the UI can say so instead of hiding them.
func (db *DB) ListPickableContainers(ctx context.Context) ([]models.TrackableContainer, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT DISTINCT
		    dc.host_id,
		    COALESCE(h.name, '') AS host_name,
		    dc.name AS container_name,
		    dc.image,
		    COALESCE(NULLIF(dc.image_tag, ''), 'latest') AS image_tag,
		    COALESCE(dc.labels->>'com.docker.compose.project', '') AS compose_project,
		    COALESCE(dc.labels->>'com.docker.compose.service', '') AS compose_service,
		    EXISTS (
		      SELECT 1 FROM release_trackers rt
		      WHERE rt.tracker_type = 'docker'
		        AND rt.docker_image = dc.image
		        AND COALESCE(rt.host_id, '') = dc.host_id
		    ) AS tracked
		FROM docker_containers dc
		JOIN hosts h ON h.id = dc.host_id
		WHERE dc.image <> ''
		ORDER BY host_name, container_name, dc.image`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]models.TrackableContainer, 0)
	for rows.Next() {
		var tc models.TrackableContainer
		if err := rows.Scan(&tc.HostID, &tc.HostName, &tc.ContainerName, &tc.Image, &tc.ImageTag,
			&tc.ComposeProject, &tc.ComposeService, &tc.Tracked); err != nil {
			return nil, err
		}
		out = append(out, tc)
	}
	return out, rows.Err()
}

// DeployedImageState tells whether the containers running image:tag on a host
// hold the published digest. known is false when none of them reports a digest.
// One matching container is enough: several projects may run the same
// reference, and redeploying on a doubt is the costly mistake.
func (db *DB) DeployedImageState(ctx context.Context, hostID, image, tag, published string) (known, current bool, err error) {
	if tag == "" {
		tag = "latest"
	}
	var deployed []string
	err = db.conn.QueryRowContext(ctx,
		`SELECT COALESCE(array_agg(d) FILTER (WHERE d <> ''), '{}')
		   FROM docker_containers, unnest(array_prepend(image_digest, image_digests)) AS d
		  WHERE host_id=$1 AND image=$2 AND image_tag=$3`, hostID, image, tag).Scan(pq.Array(&deployed))
	if err != nil || len(deployed) == 0 {
		return false, false, err
	}
	latest := imageversion.Published{Digest: published}
	// A container pulled by platform digest runs what the published index holds.
	err = db.conn.QueryRowContext(ctx,
		`SELECT platform_digests FROM image_releases WHERE digest=$1 LIMIT 1`,
		strings.TrimPrefix(published, "sha256:")).Scan(pq.Array(&latest.PlatformDigests))
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, false, err
	}
	return true, imageversion.SameImage(deployed, latest), nil
}

// TrackerDriftDetected reports whether a compose tracker's actually-deployed
// image digest has diverged from the registry digest it last recorded — e.g.
// someone changed the running container out of band, or a deployment failed
// silently. Always false for trackers with no dispatch target, no digest
// recorded yet, or a non-compose update_action (only compose trackers have an
// agent-reported "actually deployed" state to compare against).
func (db *DB) TrackerDriftDetected(ctx context.Context, t models.ReleaseTracker) (bool, error) {
	if t.UpdateAction != "compose" || t.HostID == "" || t.ComposeProject == "" || t.LatestImageDigest == "" {
		return false, nil
	}
	known, current, err := db.DeployedImageState(ctx, t.HostID, t.DockerImage, t.DockerTag, t.LatestImageDigest)
	return err == nil && known && !current, err
}

// GetEnabledReleaseTrackers returns all enabled trackers for polling.
func (db *DB) GetEnabledReleaseTrackers(ctx context.Context) ([]models.ReleaseTracker, error) {
	rows, err := db.conn.QueryContext(ctx,
		`SELECT id, name, tracker_type, provider, repo_owner, repo_name,
		        docker_image, docker_tag, host_id, custom_task_id,
		        last_release_tag, latest_image_digest, cooldown_hours, last_release_detected_at, last_triggered_at, notify_channels, notify_on_release,
		        update_action, compose_project, compose_service, pre_update_task_id, post_update_task_id,
		        cleanup_after_update, healthcheck_timeout_sec, rollback_on_failure, registry_credentials_id, reconcile_drift,
		        git_base_url, git_token
		 FROM release_trackers WHERE enabled = TRUE ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []models.ReleaseTracker
	for rows.Next() {
		var t models.ReleaseTracker
		var hostID sql.NullString
		var updateAction string
		var composeProject, composeService, preTask, postTask, regCredID sql.NullString
		var cleanup, rollback, reconcileDrift bool
		var healthTimeout int
		if err := rows.Scan(
			&t.ID, &t.Name, &t.TrackerType, &t.Provider, &t.RepoOwner, &t.RepoName,
			&t.DockerImage, &t.DockerTag, &hostID, &t.CustomTaskID,
			&t.LastReleaseTag, &t.LatestImageDigest, &t.CooldownHours, &t.LastReleaseDetectedAt, &t.LastTriggeredAt,
			pq.Array(&t.NotifyChannels), &t.NotifyOnRelease,
			&updateAction, &composeProject, &composeService, &preTask, &postTask,
			&cleanup, &healthTimeout, &rollback, &regCredID, &reconcileDrift,
			&t.GitBaseURL, &t.GitToken,
		); err != nil {
			return nil, err
		}
		t.HostID = hostID.String
		applyComposeFields(&t, updateAction, composeProject, composeService, preTask, postTask, regCredID, cleanup, rollback, reconcileDrift, healthTimeout)
		if t.NotifyChannels == nil {
			t.NotifyChannels = []string{}
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// UpdateReleaseTrackerLastSeen updates the last known tag, check timestamp, and clears any error.
// If triggered=true, also updates last_triggered_at.
func (db *DB) UpdateReleaseTrackerLastSeen(ctx context.Context, id, newTag string, triggered bool) error {
	now := time.Now()
	if triggered {
		_, err := db.conn.ExecContext(ctx, 
			`UPDATE release_trackers SET last_release_tag=$1, last_checked_at=$2, last_triggered_at=$2, last_error='' WHERE id=$3`,
			newTag, now, id)
		return err
	}
	if newTag != "" {
		_, err := db.conn.ExecContext(ctx, 
			`UPDATE release_trackers SET last_release_tag=$1, last_checked_at=$2, last_error='' WHERE id=$3`,
			newTag, now, id)
		return err
	}
	_, err := db.conn.ExecContext(ctx, 
		`UPDATE release_trackers SET last_checked_at=$1, last_error='' WHERE id=$2`, now, id)
	return err
}

// UpdateReleaseTrackerDetected updates the last known release tag and records
// when this release was first detected, without marking it as triggered.
func (db *DB) UpdateReleaseTrackerDetected(ctx context.Context, id, newTag string) error {
	now := time.Now()
	_, err := db.conn.ExecContext(ctx, 
		`UPDATE release_trackers
		 SET last_release_tag=$1,
		     last_release_detected_at=$2,
		     last_checked_at=$2,
		     last_error=''
		 WHERE id=$3`,
		newTag, now, id,
	)
	return err
}

// MarkReleaseTrackerTriggered marks a tracker as triggered now and clears errors.
func (db *DB) MarkReleaseTrackerTriggered(ctx context.Context, id string) error {
	now := time.Now()
	_, err := db.conn.ExecContext(ctx, 
		`UPDATE release_trackers
		 SET last_triggered_at=$1,
		     last_checked_at=$1,
		     last_error=''
		 WHERE id=$2`,
		now, id,
	)
	return err
}

// UpdateReleaseTrackerDigest stores the manifest digest of the latest release image.
func (db *DB) UpdateReleaseTrackerDigest(ctx context.Context, id, digest string) error {
	_, err := db.conn.ExecContext(ctx, 
		`UPDATE release_trackers SET latest_image_digest=$1 WHERE id=$2`, digest, id)
	return err
}

// StoreTrackerTagDigest persists a (tag, digest) pair for historical version lookup.
// Uses ON CONFLICT to update the digest if the tag was already recorded (re-tagged image).
func (db *DB) StoreTrackerTagDigest(ctx context.Context, trackerID, tag, digest string) error {
	_, err := db.conn.ExecContext(ctx, 
		`INSERT INTO release_tracker_tag_digests (tracker_id, tag, digest)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (tracker_id, tag, digest) DO UPDATE SET
		   digest = EXCLUDED.digest,
		   created_at = NOW()`,
		trackerID, tag, digest)
	return err
}

// GetAllTrackerTagDigests returns all stored (trackerID, tag, digest) triples.
// Used by buildVersionComparisons to resolve a container's image digest to a version tag.
func (db *DB) GetAllTrackerTagDigests(ctx context.Context) (map[string]string, error) {
	rows, err := db.conn.QueryContext(ctx, 
		`SELECT tracker_id, tag, digest FROM release_tracker_tag_digests`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	m := make(map[string]string)
	for rows.Next() {
		var trackerID, tag, digest string
		if err := rows.Scan(&trackerID, &tag, &digest); err != nil {
			continue
		}
		key := trackerID + "|" + digest
		if cur, ok := m[key]; ok {
			if compareVersionTagsForDB(tag, cur) > 0 {
				m[key] = tag
			}
			continue
		}
		m[key] = tag
	}
	return m, nil
}

func compareVersionTagsForDB(a, b string) int {
	ap, aok := parseVersionPartsForDB(a)
	bp, bok := parseVersionPartsForDB(b)

	if aok && !bok {
		return 1
	}
	if !aok && bok {
		return -1
	}
	if aok && bok {
		maxLen := len(ap)
		if len(bp) > maxLen {
			maxLen = len(bp)
		}
		for i := 0; i < maxLen; i++ {
			av := -1
			bv := -1
			if i < len(ap) {
				av = ap[i]
			}
			if i < len(bp) {
				bv = bp[i]
			}
			if av != bv {
				if av > bv {
					return 1
				}
				return -1
			}
		}
		return 0
	}

	if a > b {
		return 1
	}
	if a < b {
		return -1
	}
	return 0
}

func parseVersionPartsForDB(tag string) ([]int, bool) {
	t := strings.TrimSpace(strings.ToLower(tag))
	t = strings.TrimPrefix(t, "v")
	if t == "" {
		return nil, false
	}

	raw := strings.Split(t, ".")
	parts := make([]int, 0, len(raw))
	for _, seg := range raw {
		if seg == "" {
			return nil, false
		}
		n := leadingDigitsForDB(seg)
		if n == "" {
			return nil, false
		}
		v, err := strconv.Atoi(n)
		if err != nil {
			return nil, false
		}
		parts = append(parts, v)
	}
	return parts, true
}

func leadingDigitsForDB(s string) string {
	for i, r := range s {
		if r < '0' || r > '9' {
			if i == 0 {
				return ""
			}
			return s[:i]
		}
	}
	return s
}

func (db *DB) ListTrackerTagDigests(ctx context.Context, trackerID string, limit int) ([]models.ReleaseVersionHistoryItem, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := db.conn.QueryContext(ctx, 
		`SELECT tag, created_at
		 FROM release_tracker_tag_digests
		 WHERE tracker_id=$1
		 ORDER BY created_at DESC
		 LIMIT $2`,
		trackerID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]models.ReleaseVersionHistoryItem, 0)
	for rows.Next() {
		var tag string
		var createdAt time.Time
		if err := rows.Scan(&tag, &createdAt); err != nil {
			return nil, err
		}
		created := createdAt
		out = append(out, models.ReleaseVersionHistoryItem{
			Version:     tag,
			PublishedAt: &created,
		})
	}
	return out, rows.Err()
}

// CleanupTrackerTagDigests removes old digest entries, keeping only the most recent
// keepPerTracker rows per tracker. This prevents unbounded growth of the table.
// Returns the total number of deleted rows.
func (db *DB) CleanupTrackerTagDigests(ctx context.Context, keepPerTracker int) (int64, error) {
	if keepPerTracker <= 0 {
		keepPerTracker = 100
	}
	res, err := db.conn.ExecContext(ctx, `
		DELETE FROM release_tracker_tag_digests
		WHERE (tracker_id, tag) NOT IN (
		    SELECT tracker_id, tag
		    FROM (
		        SELECT tracker_id, tag,
		               ROW_NUMBER() OVER (PARTITION BY tracker_id ORDER BY created_at DESC) AS rn
		        FROM release_tracker_tag_digests
		    ) ranked
		    WHERE rn <= $1
		)`, keepPerTracker)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// UpdateReleaseTrackerError stores an error from the last check attempt.
func (db *DB) UpdateReleaseTrackerError(ctx context.Context, id, errMsg string) error {
	now := time.Now()
	_, err := db.conn.ExecContext(ctx, 
		`UPDATE release_trackers SET last_checked_at=$1, last_error=$2 WHERE id=$3`, now, errMsg, id)
	return err
}

// GetRunningExecutionForReleaseTracker returns true if a pending/running execution exists.
func (db *DB) GetRunningExecutionForReleaseTracker(ctx context.Context, trackerID string) (bool, error) {
	var count int
	err := db.conn.QueryRowContext(ctx, 
		`SELECT COUNT(*) FROM release_tracker_executions
		 WHERE tracker_id=$1 AND status IN ('pending','running')`, trackerID,
	).Scan(&count)
	return count > 0, err
}

func (db *DB) CreateReleaseTrackerExecution(ctx context.Context, e models.ReleaseTrackerExecution) (*models.ReleaseTrackerExecution, error) {
	var result models.ReleaseTrackerExecution
	err := db.conn.QueryRowContext(ctx, 
		`INSERT INTO release_tracker_executions
		 (tracker_id, tag_name, release_url, release_name, status)
		 VALUES ($1,$2,$3,$4,$5)
		 RETURNING id, tracker_id, tag_name, release_url, release_name, status, triggered_at`,
		e.TrackerID, e.TagName, e.ReleaseURL, e.ReleaseName, e.Status,
	).Scan(
		&result.ID, &result.TrackerID, &result.TagName, &result.ReleaseURL,
		&result.ReleaseName, &result.Status, &result.TriggeredAt,
	)
	return &result, err
}

func (db *DB) UpdateReleaseTrackerExecutionCommandID(ctx context.Context, execID, commandID string) error {
	_, err := db.conn.ExecContext(ctx, 
		`UPDATE release_tracker_executions SET command_id=$1 WHERE id=$2`, commandID, execID)
	return err
}

func (db *DB) UpdateReleaseTrackerExecutionStatus(ctx context.Context, id, status string, completedAt *time.Time) error {
	_, err := db.conn.ExecContext(ctx, 
		`UPDATE release_tracker_executions SET status=$1, completed_at=$2 WHERE id=$3`,
		status, completedAt, id)
	return err
}

// UpdateReleaseTrackerExecutionByCommandID updates execution status when a command completes.
// Returns tracker info for notification dispatch.
func (db *DB) UpdateReleaseTrackerExecutionByCommandID(ctx context.Context, commandID, status string) (
	trackerID string, notifyOnRelease bool, channels []string, err error,
) {
	now := time.Now()
	err = db.conn.QueryRowContext(ctx, 
		`UPDATE release_tracker_executions SET status=$1, completed_at=$2
		 WHERE command_id=$3
		 RETURNING tracker_id`,
		status, now, commandID,
	).Scan(&trackerID)
	if err != nil {
		return
	}
	err = db.conn.QueryRowContext(ctx, 
		`SELECT notify_on_release, notify_channels FROM release_trackers WHERE id=$1`, trackerID,
	).Scan(&notifyOnRelease, pq.Array(&channels))
	return
}

func (db *DB) ListReleaseTrackerExecutions(ctx context.Context, trackerID string, limit int) ([]models.ReleaseTrackerExecution, error) {
	// alerts_after_count: incidents on the tracker's target host in the
	// 15 minutes after the execution started — a cheap "did this deployment
	// just break something" signal (see ReleaseTrackerExecution.AlertsAfterCount).
	rows, err := db.conn.QueryContext(ctx,
		`SELECT e.id, e.tracker_id, e.command_id, e.tag_name, e.release_url, e.release_name,
		        e.status, e.triggered_at, e.completed_at,
		        COALESCE(rt.host_id, ''), COALESCE(h.name, ''),
		        (SELECT COUNT(*) FROM alert_incidents ai
		          WHERE ai.host_id = rt.host_id AND rt.host_id != ''
		            AND ai.triggered_at >= e.triggered_at
		            AND ai.triggered_at <= e.triggered_at + INTERVAL '15 minutes'
		        ) AS alerts_after_count
		 FROM release_tracker_executions e
		 JOIN release_trackers rt ON rt.id = e.tracker_id
		 LEFT JOIN hosts h ON h.id = rt.host_id
		 WHERE e.tracker_id=$1 ORDER BY e.triggered_at DESC LIMIT $2`,
		trackerID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []models.ReleaseTrackerExecution
	for rows.Next() {
		var e models.ReleaseTrackerExecution
		var cmdID sql.NullString
		var completed sql.NullTime
		if err := rows.Scan(
			&e.ID, &e.TrackerID, &cmdID,
			&e.TagName, &e.ReleaseURL, &e.ReleaseName,
			&e.Status, &e.TriggeredAt, &completed,
			&e.HostID, &e.HostName,
			&e.AlertsAfterCount,
		); err != nil {
			return nil, err
		}
		if cmdID.Valid {
			e.CommandID = &cmdID.String
		}
		if completed.Valid {
			e.CompletedAt = &completed.Time
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
