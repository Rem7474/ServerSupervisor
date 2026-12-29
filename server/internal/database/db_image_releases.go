package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/lib/pq"

	"github.com/serversupervisor/server/internal/models"
)

const imageReleaseCols = `repository, digest, version, source, registry_tag, built_at, platform_digests,
	reason, rules_version, resolved_at, retry_after`

func scanImageRelease(scan func(dest ...any) error) (models.ImageRelease, error) {
	var r models.ImageRelease
	var builtAt, retryAfter sql.NullTime
	err := scan(&r.Repository, &r.Digest, &r.Version, &r.Source, &r.RegistryTag, &builtAt,
		pq.Array(&r.PlatformDigests), &r.Reason, &r.RulesVersion, &r.ResolvedAt, &retryAfter)
	if builtAt.Valid {
		r.BuiltAt = &builtAt.Time
	}
	if retryAfter.Valid {
		r.RetryAfter = &retryAfter.Time
	}
	return r, err
}

// GetImageRelease returns nil when the image has never been read.
func (db *DB) GetImageRelease(ctx context.Context, repository, digest string) (*models.ImageRelease, error) {
	r, err := scanImageRelease(db.conn.QueryRowContext(ctx,
		`SELECT `+imageReleaseCols+` FROM image_releases WHERE repository=$1 AND digest=$2`,
		repository, digest).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// ListImageReleases returns the releases of the given digests.
func (db *DB) ListImageReleases(ctx context.Context, digests []string) ([]models.ImageRelease, error) {
	out := []models.ImageRelease{}
	if len(digests) == 0 {
		return out, nil
	}
	rows, err := db.conn.QueryContext(ctx,
		`SELECT `+imageReleaseCols+` FROM image_releases WHERE digest = ANY($1)`, pq.Array(digests))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		r, err := scanImageRelease(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (db *DB) UpsertImageRelease(ctx context.Context, r models.ImageRelease) error {
	if r.PlatformDigests == nil {
		r.PlatformDigests = []string{}
	}
	_, err := db.conn.ExecContext(ctx,
		`INSERT INTO image_releases (`+imageReleaseCols+`)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,NOW(),$10)
		 ON CONFLICT (repository, digest) DO UPDATE SET
		   version = EXCLUDED.version, source = EXCLUDED.source, registry_tag = EXCLUDED.registry_tag,
		   built_at = EXCLUDED.built_at, platform_digests = EXCLUDED.platform_digests,
		   reason = EXCLUDED.reason, rules_version = EXCLUDED.rules_version,
		   resolved_at = NOW(), retry_after = EXCLUDED.retry_after`,
		r.Repository, r.Digest, r.Version, r.Source, r.RegistryTag, r.BuiltAt, pq.Array(r.PlatformDigests),
		r.Reason, r.RulesVersion, r.RetryAfter)
	return err
}

// PruneImageReleases drops the releases read before the given time that no
// container, inventory, published reference or tracker names any more.
func (db *DB) PruneImageReleases(ctx context.Context, before time.Time) (int64, error) {
	res, err := db.conn.ExecContext(ctx, `
		WITH used(digest) AS (
			SELECT replace(image_digest, 'sha256:', '') FROM docker_containers
			UNION SELECT replace(d, 'sha256:', '') FROM docker_containers, unnest(image_digests) AS d
			UNION SELECT replace(digest, 'sha256:', '') FROM inventory_components WHERE kind = 'container'
			UNION SELECT replace(latest_digest, 'sha256:', '') FROM docker_image_versions
			UNION SELECT replace(latest_image_digest, 'sha256:', '') FROM release_trackers
			UNION SELECT replace(digest, 'sha256:', '') FROM release_tracker_tag_digests
		)
		DELETE FROM image_releases r
		WHERE r.resolved_at < $1 AND NOT EXISTS (SELECT 1 FROM used u WHERE u.digest = r.digest)`, before)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ListInstalledImages returns every image present on a machine: the containers
// of the hosts, and those the inventories list.
func (db *DB) ListInstalledImages(ctx context.Context) ([]models.InstalledImage, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT image, image_tag, array_remove(array_prepend(image_digest, image_digests), ''),
		       COALESCE(labels::text, '{}'), COALESCE(env_vars::text, '{}')
		  FROM docker_containers WHERE image <> ''
		UNION ALL
		SELECT image, tag, array_remove(ARRAY[digest::text], ''), '{}', '{}'
		  FROM inventory_components WHERE kind = 'container' AND image <> ''`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []models.InstalledImage{}
	for rows.Next() {
		var i models.InstalledImage
		var labels, env string
		if err := rows.Scan(&i.Image, &i.Tag, pq.Array(&i.Digests), &labels, &env); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(labels), &i.Labels)
		_ = json.Unmarshal([]byte(env), &i.Env)
		out = append(out, i)
	}
	return out, rows.Err()
}
