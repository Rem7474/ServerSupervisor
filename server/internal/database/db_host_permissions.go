package database

import (
	"context"
	"database/sql"

	"github.com/serversupervisor/server/internal/models"
)

// HostPermission stores a per-host access entry.
type HostPermission struct {
	Username  string `json:"username"`
	HostID    string `json:"host_id"`
	Level     string `json:"level"`
	CreatedAt string `json:"created_at"`
}

// GetHostAccess returns whether the user has explicit host restrictions and,
// if so, the level granted for hostID ("" = host not in their allow-list).
// Returns (restricted=false, ...) when the user has no host_permissions rows at all.
// The entry of a deleted host still counts: the account stays limited.
func (db *DB) GetHostAccess(ctx context.Context, username, hostID string) (restricted bool, level string, err error) {
	// Single query: check total count + level for this specific host.
	var totalCount int
	var hostLevel *string
	err = db.conn.QueryRowContext(ctx, `
		SELECT
			COUNT(*),
			MAX(CASE WHEN host_id = $2 THEN level END)
		FROM host_permissions
		WHERE username = $1
	`, username, hostID).Scan(&totalCount, &hostLevel)
	if err != nil {
		return false, "", err
	}
	if totalCount == 0 {
		return false, "", nil // no restrictions at all
	}
	if hostLevel == nil {
		return true, "", nil // restricted but this host not in their list
	}
	return true, *hostLevel, nil
}

// ListHostPermissions returns all entries for a given host.
func (db *DB) ListHostPermissions(ctx context.Context, hostID string) ([]models.HostPermission, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT username, host_id, level, created_at
		FROM host_permissions
		WHERE host_id = $1
		ORDER BY username
	`, hostID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []models.HostPermission
	for rows.Next() {
		var p models.HostPermission
		if err := rows.Scan(&p.Username, &p.HostID, &p.Level, &p.CreatedAt); err != nil {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

// ListUserHostPermissions returns all host permission entries for a given username.
// It never returns a partial list: no entry means an account without limit.
func (db *DB) ListUserHostPermissions(ctx context.Context, username string) ([]models.HostPermission, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT username, host_id, level, created_at
		FROM host_permissions
		WHERE username = $1
		ORDER BY host_id
	`, username)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []models.HostPermission
	for rows.Next() {
		var p models.HostPermission
		if err := rows.Scan(&p.Username, &p.HostID, &p.Level, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SetHostPermission upserts an access entry for username+hostID. It returns
// sql.ErrNoRows when the host does not exist.
func (db *DB) SetHostPermission(ctx context.Context, username, hostID, level string) error {
	res, err := db.conn.ExecContext(ctx, `
		INSERT INTO host_permissions (username, host_id, level)
		SELECT $1, id, $3 FROM hosts WHERE id = $2
		ON CONFLICT (username, host_id) DO UPDATE SET level = EXCLUDED.level
	`, username, hostID, level)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n > 0 {
		return err
	}
	return sql.ErrNoRows
}

// DeleteHostPermission removes an access entry for username+hostID, with the
// entries of the user left by deleted hosts: no screen shows those, and they
// would keep limiting an account whose last visible entry is removed.
func (db *DB) DeleteHostPermission(ctx context.Context, username, hostID string) error {
	_, err := db.conn.ExecContext(ctx, `
		DELETE FROM host_permissions p
		WHERE username = $1
		  AND (host_id = $2 OR NOT EXISTS (SELECT 1 FROM hosts h WHERE h.id = p.host_id))
	`, username, hostID)
	return err
}
