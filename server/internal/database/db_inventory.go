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

// InventoryRow is a stored component, as needed to compare two readings.
type InventoryRow struct {
	ID                                          int64
	Kind, Scope, Name, Arch                     string
	Version                                     *string
	UnknownReason, InstalledVersion, Image, Tag string
	Digest                                      string
	LastKnownVersion                            *string
	LastKnownAt                                 *time.Time
}

// InventoryDelta is what a new reading changes in a section.
type InventoryDelta struct {
	Insert  []InventoryRow
	Update  []InventoryRow
	Delete  []int64
	Changes []models.InventoryChange
}

// Record adds a history entry. Pending security updates are left out: they
// duplicate the package changes that resolve them.
func (d *InventoryDelta) Record(c models.InventoryChange) {
	if c.Kind != models.InventoryKindSecurityUpdate {
		d.Changes = append(d.Changes, c)
	}
}

// InventoryDiffFunc compares the stored section (nil when never read) with a
// new reading.
type InventoryDiffFunc func(prev *models.InventorySection, stored []InventoryRow, next models.InventorySectionReport) InventoryDelta

// EnsureHostInventoryTarget registers a supervised host as a target. It returns
// sql.ErrNoRows when the host does not exist.
func (db *DB) EnsureHostInventoryTarget(ctx context.Context, hostID string) error {
	var id string
	return db.conn.QueryRowContext(ctx, `
		INSERT INTO inventory_targets (id, kind, name, host_id)
		SELECT h.id, 'host', h.name, h.id FROM hosts h WHERE h.id = $1
		ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name
		RETURNING id`, hostID).Scan(&id)
}

func (db *DB) CreateStandaloneInventoryTarget(ctx context.Context, id, name, createdBy string) error {
	_, err := db.conn.ExecContext(ctx,
		`INSERT INTO inventory_targets (id, kind, name, created_by) VALUES ($1, 'standalone', $2, $3)`, id, name, createdBy)
	return err
}

// DeleteStandaloneInventoryTarget never touches a host or a Proxmox node: their
// inventory goes with them.
func (db *DB) DeleteStandaloneInventoryTarget(ctx context.Context, id string) (bool, error) {
	res, err := db.conn.ExecContext(ctx, `DELETE FROM inventory_targets WHERE id = $1 AND kind = 'standalone'`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (db *DB) EnsureProxmoxInventoryTarget(ctx context.Context, id, nodeID, name string) error {
	_, err := db.conn.ExecContext(ctx, `
		INSERT INTO inventory_targets (id, kind, name, proxmox_node_id) VALUES ($1, 'proxmox_node', $2, $3)
		ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name`, id, name, nodeID)
	return err
}

const inventoryAgentColumns = `
	SELECT t.id, t.kind, COALESCE(h.name, t.name), t.agent_version, t.enroll_blocked,
	       COALESCE(k.prefix, ''), k.created_at, u.last_used_at, COALESCE(u.last_used_ip, '')
	FROM inventory_targets t
	LEFT JOIN hosts h ON h.id = t.host_id
	LEFT JOIN inventory_tokens k ON k.target_id = t.id AND k.revoked_at IS NULL
	LEFT JOIN LATERAL (
		SELECT last_used_at, last_used_ip FROM inventory_tokens
		WHERE target_id = t.id AND last_used_at IS NOT NULL ORDER BY last_used_at DESC LIMIT 1
	) u ON TRUE`

const (
	inventoryAgentByIDQuery = inventoryAgentColumns + ` WHERE t.id = $1`
	inventoryAgentsQuery    = inventoryAgentColumns + ` WHERE t.kind <> 'proxmox_node' ORDER BY lower(COALESCE(h.name, t.name)), t.id`
)

func scanInventoryAgent(row interface{ Scan(...any) error }) (models.InventoryAgent, error) {
	var a models.InventoryAgent
	err := row.Scan(&a.TargetID, &a.Kind, &a.Name, &a.AgentVersion, &a.EnrollBlocked, &a.TokenPrefix, &a.TokenCreated, &a.LastUsedAt, &a.LastUsedIP)
	return a, err
}

// GetInventoryAgent returns sql.ErrNoRows for an unknown target.
func (db *DB) GetInventoryAgent(ctx context.Context, targetID string) (*models.InventoryAgent, error) {
	a, err := scanInventoryAgent(db.conn.QueryRowContext(ctx, inventoryAgentByIDQuery, targetID))
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (db *DB) ListInventoryAgents(ctx context.Context) ([]models.InventoryAgent, error) {
	rows, err := db.conn.QueryContext(ctx, inventoryAgentsQuery)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.InventoryAgent{}
	for rows.Next() {
		a, err := scanInventoryAgent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ReplaceInventoryToken revokes the active token of a target, stores the new
// one and lifts an enrolment block, atomically.
func (db *DB) ReplaceInventoryToken(ctx context.Context, targetID, prefix, hash, createdBy string) error {
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// The row lock serializes two concurrent renewals of one target.
	if _, err := tx.ExecContext(ctx, `UPDATE inventory_targets SET enroll_blocked = FALSE WHERE id = $1`, targetID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE inventory_tokens SET revoked_at = now() WHERE target_id = $1 AND revoked_at IS NULL`, targetID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO inventory_tokens (target_id, prefix, token_hash, created_by) VALUES ($1, $2, $3, $4)`,
		targetID, prefix, hash, createdBy); err != nil {
		return err
	}
	return tx.Commit()
}

func (db *DB) RevokeInventoryToken(ctx context.Context, targetID string, blockEnroll bool) (bool, error) {
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `UPDATE inventory_targets SET enroll_blocked = enroll_blocked OR $2 WHERE id = $1`, targetID, blockEnroll); err != nil {
		return false, err
	}
	res, err := tx.ExecContext(ctx, `UPDATE inventory_tokens SET revoked_at = now() WHERE target_id = $1 AND revoked_at IS NULL`, targetID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, tx.Commit()
}

// GetInventoryTokenForAuth returns an active token, sql.ErrNoRows otherwise.
func (db *DB) GetInventoryTokenForAuth(ctx context.Context, prefix string) (id int64, targetID, hash string, err error) {
	err = db.conn.QueryRowContext(ctx,
		`SELECT id, target_id, token_hash FROM inventory_tokens WHERE prefix = $1 AND revoked_at IS NULL`, prefix).
		Scan(&id, &targetID, &hash)
	return id, targetID, hash, err
}

func (db *DB) TouchInventoryToken(ctx context.Context, id int64, ip string) error {
	_, err := db.conn.ExecContext(ctx, `UPDATE inventory_tokens SET last_used_at = now(), last_used_ip = $2 WHERE id = $1`, id, ip)
	return err
}

// ApplyInventorySection stores one section atomically and returns whether the
// history grew. A reading older than the stored one is ignored.
func (db *DB) ApplyInventorySection(ctx context.Context, targetID, agentVersion string, s models.InventorySectionReport, now time.Time, diff InventoryDiffFunc) (bool, error) {
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	// Locks the target, so two reports of one machine are applied one by one.
	if _, err := tx.ExecContext(ctx, `UPDATE inventory_targets SET agent_version = $2 WHERE id = $1`, targetID, agentVersion); err != nil {
		return false, err
	}
	prev, err := readInventorySection(ctx, tx, targetID, s.Name)
	if err != nil {
		return false, err
	}
	if prev != nil && s.CollectedAt.Before(prev.CollectedAt) {
		return false, nil
	}
	stored, err := readInventoryRows(ctx, tx, targetID, s.Name)
	if err != nil {
		return false, err
	}
	d := diff(prev, stored, s)
	if err := writeInventoryDelta(ctx, tx, targetID, s.Name, d, now); err != nil {
		return false, err
	}

	details, err := json.Marshal(s.Details)
	if err != nil {
		return false, err
	}
	var lastOK *time.Time
	if s.Status == models.InventoryOK {
		lastOK = &s.CollectedAt
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO inventory_sections (target_id, name, status, reason, source, details, collected_at, received_at, last_ok_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (target_id, name) DO UPDATE SET
			status = EXCLUDED.status, reason = EXCLUDED.reason, source = EXCLUDED.source, details = EXCLUDED.details,
			collected_at = EXCLUDED.collected_at, received_at = EXCLUDED.received_at,
			last_ok_at = COALESCE(EXCLUDED.last_ok_at, inventory_sections.last_ok_at)`,
		targetID, s.Name, s.Status, s.Reason, s.Source, string(details), s.CollectedAt, now, lastOK); err != nil {
		return false, err
	}
	return len(d.Changes) > 0, tx.Commit()
}

func readInventorySection(ctx context.Context, tx *sql.Tx, targetID, name string) (*models.InventorySection, error) {
	s := models.InventorySection{Name: name}
	err := tx.QueryRowContext(ctx,
		`SELECT status, collected_at, last_ok_at FROM inventory_sections WHERE target_id = $1 AND name = $2`, targetID, name).
		Scan(&s.Status, &s.CollectedAt, &s.LastOKAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func readInventoryRows(ctx context.Context, tx *sql.Tx, targetID, section string) ([]InventoryRow, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT id, kind, scope, name, arch, version, unknown_reason, installed_version, image, tag, digest, last_known_version, last_known_at
		FROM inventory_components WHERE target_id = $1 AND section = $2 ORDER BY id`, targetID, section)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []InventoryRow
	for rows.Next() {
		var r InventoryRow
		if err := rows.Scan(&r.ID, &r.Kind, &r.Scope, &r.Name, &r.Arch, &r.Version, &r.UnknownReason, &r.InstalledVersion,
			&r.Image, &r.Tag, &r.Digest, &r.LastKnownVersion, &r.LastKnownAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func writeInventoryDelta(ctx context.Context, tx *sql.Tx, targetID, section string, d InventoryDelta, now time.Time) error {
	if len(d.Delete) > 0 {
		if _, err := tx.ExecContext(ctx, `DELETE FROM inventory_components WHERE id = ANY($1)`, pq.Array(d.Delete)); err != nil {
			return err
		}
	}
	for _, r := range d.Update {
		if _, err := tx.ExecContext(ctx, `
			UPDATE inventory_components SET version = $2, unknown_reason = $3, installed_version = $4, image = $5, tag = $6,
				digest = $7, last_known_version = $8, last_known_at = $9, changed_at = $10
			WHERE id = $1`,
			r.ID, r.Version, r.UnknownReason, r.InstalledVersion, r.Image, r.Tag, r.Digest, r.LastKnownVersion, r.LastKnownAt, now); err != nil {
			return err
		}
	}
	if len(d.Insert) > 0 {
		// COPY keeps a first reading (a thousand packages) to one round trip.
		stmt, err := tx.PrepareContext(ctx, `COPY inventory_components (target_id, section, kind, scope, name, arch,
			version, unknown_reason, installed_version, image, tag, digest, first_seen_at, changed_at) FROM STDIN`)
		if err != nil {
			return err
		}
		for _, r := range d.Insert {
			if _, err := stmt.ExecContext(ctx, targetID, section, r.Kind, r.Scope, r.Name, r.Arch, r.Version,
				r.UnknownReason, r.InstalledVersion, r.Image, r.Tag, r.Digest, now, now); err != nil {
				_ = stmt.Close()
				return err
			}
		}
		if _, err := stmt.ExecContext(ctx); err != nil {
			_ = stmt.Close()
			return err
		}
		if err := stmt.Close(); err != nil {
			return err
		}
	}
	for _, c := range d.Changes {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO inventory_changes (target_id, change, kind, scope, name, old_version, new_version, old_tag, new_tag, old_digest, new_digest, reason, detected_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
			targetID, c.Change, c.Kind, c.Scope, c.Name, c.OldVersion, c.NewVersion, c.OldTag, c.NewTag, c.OldDigest, c.NewDigest, c.Reason, now); err != nil {
			return err
		}
	}
	return nil
}

// ListInventoryTargets lists every supervised host, whether or not it ever sent
// an inventory, plus the other targets. hostIDs nil means no restriction; a
// list, even empty, limits the result to those hosts.
func (db *DB) ListInventoryTargets(ctx context.Context, hostIDs []string) ([]models.InventoryTarget, error) {
	rows, err := db.conn.QueryContext(ctx, `
		WITH visible AS (
			SELECT h.id, 'host' AS kind, h.name, COALESCE(t.agent_version, '') AS agent_version, h.last_seen AS seen
			FROM hosts h LEFT JOIN inventory_targets t ON t.host_id = h.id
			WHERE $1::text[] IS NULL OR h.id = ANY($1)
			UNION ALL
			SELECT t.id, t.kind, t.name, t.agent_version, NULL
			FROM inventory_targets t WHERE t.kind <> 'host' AND $1::text[] IS NULL
		)
		SELECT v.id, v.kind, v.name, v.agent_version,
		       GREATEST(v.seen, (SELECT MAX(k.last_used_at) FROM inventory_tokens k WHERE k.target_id = v.id)),
		       (SELECT trim(c.name || ' ' || COALESCE(c.version, '')) FROM inventory_components c
		          JOIN inventory_sections s ON s.target_id = c.target_id AND s.name = c.section AND s.status = 'ok'
		          WHERE c.target_id = v.id AND c.kind = 'os' LIMIT 1),
		       (SELECT c.version FROM inventory_components c
		          JOIN inventory_sections s ON s.target_id = c.target_id AND s.name = c.section AND s.status = 'ok'
		          WHERE c.target_id = v.id AND c.kind = 'kernel' LIMIT 1)
		FROM visible v ORDER BY lower(v.name), v.id`, pq.Array(hostIDs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.InventoryTarget{}
	for rows.Next() {
		var t models.InventoryTarget
		if err := rows.Scan(&t.ID, &t.Kind, &t.Name, &t.AgentVersion, &t.LastContactAt, &t.OS, &t.Kernel); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ListInventorySections returns the sections by target id, for one target or
// for all the visible ones (targetID empty).
func (db *DB) ListInventorySections(ctx context.Context, hostIDs []string, targetID string) (map[string][]models.InventorySection, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT s.target_id, s.name, s.status, s.reason, s.source, s.details, s.collected_at, s.received_at, s.last_ok_at,
		       COALESCE(n.total, 0), COALESCE(n.unknown, 0)
		FROM inventory_sections s
		JOIN inventory_targets t ON t.id = s.target_id
		LEFT JOIN (
			SELECT target_id, section, COUNT(*) AS total, COUNT(*) FILTER (WHERE version IS NULL) AS unknown
			FROM inventory_components GROUP BY target_id, section
		) n ON n.target_id = s.target_id AND n.section = s.name
		WHERE ($1::text[] IS NULL OR t.host_id = ANY($1)) AND ($2 = '' OR s.target_id = $2)
		ORDER BY s.target_id, s.name`, pq.Array(hostIDs), targetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]models.InventorySection{}
	for rows.Next() {
		var id string
		var details []byte
		var s models.InventorySection
		if err := rows.Scan(&id, &s.Name, &s.Status, &s.Reason, &s.Source, &details, &s.CollectedAt, &s.ReceivedAt, &s.LastOKAt, &s.Components, &s.Unknown); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(details, &s.Details); err != nil {
			return nil, err
		}
		out[id] = append(out[id], s)
	}
	return out, rows.Err()
}

// InventoryFilter selects components. Name is lower case; it matches the
// component's name or, for a container, its image.
type InventoryFilter struct {
	HostIDs              []string
	TargetID, Kind       string
	Name, Match          string
	AfterKind, AfterName string
	AfterID              int64
	Limit                int
}

// ListInventoryComponents returns components ordered by (kind, name, id). When
// their section could not be read, the version is NULL and the stored one is
// given as the last known, with the date it was read.
func (db *DB) ListInventoryComponents(ctx context.Context, f InventoryFilter) ([]models.InventoryComponent, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT c.id, c.target_id, COALESCE(h.name, t.name), c.section, c.kind, c.scope, c.name, c.arch,
		       CASE WHEN s.status = 'ok' THEN c.version END,
		       CASE WHEN s.status = 'ok' THEN c.unknown_reason ELSE s.reason END,
		       CASE WHEN s.status = 'ok' THEN c.installed_version ELSE '' END,
		       c.image,
		       CASE WHEN s.status = 'ok' THEN c.tag ELSE '' END,
		       CASE WHEN s.status = 'ok' THEN c.digest ELSE '' END,
		       CASE WHEN s.status = 'ok' THEN c.last_known_version ELSE COALESCE(c.version, c.last_known_version) END,
		       CASE WHEN s.status = 'ok' OR c.version IS NULL THEN c.last_known_at ELSE s.last_ok_at END,
		       s.source, s.collected_at, c.first_seen_at, c.changed_at
		FROM inventory_components c
		JOIN inventory_targets t ON t.id = c.target_id
		JOIN inventory_sections s ON s.target_id = c.target_id AND s.name = c.section
		LEFT JOIN hosts h ON h.id = t.host_id
		WHERE ($1::text[] IS NULL OR t.host_id = ANY($1))
		  AND ($2 = '' OR c.target_id = $2)
		  AND ($3 = '' OR c.kind = $3)
		  AND ($4 = '' OR CASE $5
		        WHEN 'exact' THEN lower(c.name) = $4 OR lower(substring(c.image from '[^/]*$')) = $4
		        WHEN 'prefix' THEN starts_with(lower(c.name), $4) OR starts_with(lower(substring(c.image from '[^/]*$')), $4)
		        ELSE strpos(lower(c.name), $4) > 0 OR strpos(lower(c.image), $4) > 0 END)
		  AND ($8 = 0 OR (c.kind, c.name, c.id) > ($6, $7, $8))
		ORDER BY c.kind, c.name, c.id LIMIT $9`,
		pq.Array(f.HostIDs), f.TargetID, f.Kind, f.Name, f.Match, f.AfterKind, f.AfterName, f.AfterID, f.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.InventoryComponent{}
	for rows.Next() {
		var c models.InventoryComponent
		if err := rows.Scan(&c.ID, &c.TargetID, &c.TargetName, &c.Section, &c.Kind, &c.Scope, &c.Name, &c.Arch,
			&c.Version, &c.UnknownReason, &c.InstalledVersion, &c.Image, &c.Tag, &c.Digest, &c.LastKnownVersion, &c.LastKnownAt,
			&c.Source, &c.CollectedAt, &c.FirstSeenAt, &c.ChangedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// InventoryChangeFilter selects history entries. BeforeID 0 starts at the newest.
type InventoryChangeFilter struct {
	HostIDs        []string
	TargetID, Kind string
	Since          time.Time
	BeforeID       int64
	Limit          int
}

func (db *DB) ListInventoryChanges(ctx context.Context, f InventoryChangeFilter) ([]models.InventoryChange, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT c.id, c.target_id, COALESCE(h.name, t.name), c.change, c.kind, c.scope, c.name, c.old_version, c.new_version,
		       c.old_tag, c.new_tag, c.old_digest, c.new_digest, c.reason, c.detected_at
		FROM inventory_changes c
		JOIN inventory_targets t ON t.id = c.target_id
		LEFT JOIN hosts h ON h.id = t.host_id
		WHERE ($1::text[] IS NULL OR t.host_id = ANY($1))
		  AND ($2 = '' OR c.target_id = $2) AND ($3 = '' OR c.kind = $3)
		  AND c.detected_at >= $4 AND ($5 = 0 OR c.id < $5)
		ORDER BY c.id DESC LIMIT $6`,
		pq.Array(f.HostIDs), f.TargetID, f.Kind, f.Since, f.BeforeID, f.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.InventoryChange{}
	for rows.Next() {
		var c models.InventoryChange
		if err := rows.Scan(&c.ID, &c.TargetID, &c.TargetName, &c.Change, &c.Kind, &c.Scope, &c.Name, &c.OldVersion, &c.NewVersion,
			&c.OldTag, &c.NewTag, &c.OldDigest, &c.NewDigest, &c.Reason, &c.DetectedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CleanOldInventoryChanges drops history entries older than cutoff, and tokens
// revoked before it.
func (db *DB) CleanOldInventoryChanges(ctx context.Context, cutoff time.Time) (int64, error) {
	if _, err := db.conn.ExecContext(ctx, `DELETE FROM inventory_tokens WHERE revoked_at < $1`, cutoff); err != nil {
		return 0, err
	}
	res, err := db.conn.ExecContext(ctx, `DELETE FROM inventory_changes WHERE detected_at < $1`, cutoff)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
