package database

import (
	"context"
	"database/sql"
	"errors"

	"github.com/lib/pq"

	"github.com/serversupervisor/server/internal/models"
)

const logDetectionCols = `key, name, description, query, window_seconds, enabled, builtin, created_at, updated_at`

func scanLogDetectionRule(row interface{ Scan(...interface{}) error }) (models.LogDetectionRule, error) {
	var r models.LogDetectionRule
	err := row.Scan(&r.Key, &r.Name, &r.Description, &r.Query, &r.WindowSeconds, &r.Enabled, &r.Builtin, &r.CreatedAt, &r.UpdatedAt)
	return r, err
}

// ListLogDetectionRules returns every detection rule ordered by name.
func (db *DB) ListLogDetectionRules(ctx context.Context) ([]models.LogDetectionRule, error) {
	rows, err := db.conn.QueryContext(ctx, `SELECT `+logDetectionCols+` FROM log_detection_rules ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []models.LogDetectionRule{}
	for rows.Next() {
		r, err := scanLogDetectionRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetLogDetectionRule returns one rule, or (nil, nil) when it does not exist.
func (db *DB) GetLogDetectionRule(ctx context.Context, key string) (*models.LogDetectionRule, error) {
	r, err := scanLogDetectionRule(db.conn.QueryRowContext(ctx, `SELECT `+logDetectionCols+` FROM log_detection_rules WHERE key = $1`, key))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// CreateLogDetectionRule inserts a custom rule; created=false means the key is taken.
func (db *DB) CreateLogDetectionRule(ctx context.Context, r models.LogDetectionRule) (created bool, err error) {
	res, err := db.conn.ExecContext(ctx, `
		INSERT INTO log_detection_rules (key, name, description, query, window_seconds, enabled, builtin)
		VALUES ($1,$2,$3,$4,$5,$6,FALSE) ON CONFLICT (key) DO NOTHING`,
		r.Key, r.Name, r.Description, r.Query, r.WindowSeconds, r.Enabled)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// UpdateLogDetectionRule rewrites a rule's editable fields; false when missing.
func (db *DB) UpdateLogDetectionRule(ctx context.Context, r models.LogDetectionRule) (bool, error) {
	res, err := db.conn.ExecContext(ctx, `
		UPDATE log_detection_rules SET name=$2, description=$3, query=$4, window_seconds=$5, enabled=$6, updated_at=NOW()
		WHERE key=$1`, r.Key, r.Name, r.Description, r.Query, r.WindowSeconds, r.Enabled)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// DeleteLogDetectionRule removes a custom rule; false when missing or built-in.
func (db *DB) DeleteLogDetectionRule(ctx context.Context, key string) (bool, error) {
	res, err := db.conn.ExecContext(ctx, `DELETE FROM log_detection_rules WHERE key=$1 AND builtin = FALSE`, key)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// ReplaceLogDetectionCounts stores the per-host counts of one rule in a
// single transaction. Hosts absent from counts are reset to zero (their row
// is removed), and counts for unknown hosts are ignored.
func (db *DB) ReplaceLogDetectionCounts(ctx context.Context, key string, counts map[string]int64) error {
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM log_detection_counts WHERE rule_key=$1`, key); err != nil {
		return err
	}
	for host, n := range counts {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO log_detection_counts (rule_key, host_id, count)
			SELECT $1, id, $3 FROM hosts WHERE id = $2`, key, host, n)
		if err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE log_detection_rules SET last_evaluated_at=NOW() WHERE key=$1`, key); err != nil {
		return err
	}
	return tx.Commit()
}

// LogDetectionCount returns a host's latest count for a rule. ok=false when
// the rule has never been evaluated, so an alert does not read "0 hits" from a
// rule that never ran; a rule that ran with no match reports (0, true).
func (db *DB) LogDetectionCount(ctx context.Context, key, hostID string) (count int64, ok bool, err error) {
	var evaluated sql.NullTime
	err = db.conn.QueryRowContext(ctx, `SELECT last_evaluated_at FROM log_detection_rules WHERE key=$1`, key).Scan(&evaluated)
	if err != nil || !evaluated.Valid {
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
		return 0, false, err
	}
	err = db.conn.QueryRowContext(ctx, `SELECT count FROM log_detection_counts WHERE rule_key=$1 AND host_id=$2`, key, hostID).Scan(&count)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, true, nil
	}
	return count, err == nil, err
}

// TouchHostLogActivity records that these hosts had logs stored right now.
// Ids that are not registered hosts are ignored.
func (db *DB) TouchHostLogActivity(ctx context.Context, hostIDs []string) error {
	if len(hostIDs) == 0 {
		return nil
	}
	_, err := db.conn.ExecContext(ctx, `
		INSERT INTO host_log_activity (host_id, last_seen)
		SELECT id, NOW() FROM hosts WHERE id = ANY($1)
		ON CONFLICT (host_id) DO UPDATE SET last_seen = EXCLUDED.last_seen`, pq.Array(hostIDs))
	return err
}

// HostLogSilenceSeconds returns how long ago the host last had a log line
// stored. ok=false when it never has (a host that never shipped logs is not
// "silent", it is not shipping).
func (db *DB) HostLogSilenceSeconds(ctx context.Context, hostID string) (seconds float64, ok bool, err error) {
	err = db.conn.QueryRowContext(ctx, `SELECT EXTRACT(EPOCH FROM (NOW() - last_seen)) FROM host_log_activity WHERE host_id=$1`, hostID).Scan(&seconds)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	return seconds, err == nil, err
}
