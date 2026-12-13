package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// PVEFirewallSnapshot is the stored copy of one firewall scope.
type PVEFirewallSnapshot struct {
	ConnectionID string          `json:"connection_id"`
	ScopeKind    string          `json:"scope_kind"`
	ScopeRef     string          `json:"scope_ref"`
	Data         json.RawMessage `json:"data"`
	Hash         string          `json:"hash"`
	AccessStatus string          `json:"access_status"`
	AccessError  string          `json:"access_error"`
	FetchedAt    time.Time       `json:"fetched_at"`
	ChangedAt    time.Time       `json:"changed_at"`
}

// PVEFirewallChange is one recorded change of a scope.
type PVEFirewallChange struct {
	ID           int64           `json:"id"`
	ConnectionID string          `json:"connection_id"`
	ScopeKind    string          `json:"scope_kind"`
	ScopeRef     string          `json:"scope_ref"`
	OldHash      string          `json:"old_hash"`
	NewHash      string          `json:"new_hash"`
	Diff         json.RawMessage `json:"diff"`
	ChangedAt    time.Time       `json:"changed_at"`
}

// Access states of a snapshot.
const (
	PVEFirewallAccessOK        = "ok"
	PVEFirewallAccessForbidden = "forbidden"
	PVEFirewallAccessError     = "error"
)

// GetPVEFirewallSnapshot returns the stored snapshot of a scope, or (nil, nil)
// when the scope has never been read.
func (db *DB) GetPVEFirewallSnapshot(ctx context.Context, connID, kind, ref string) (*PVEFirewallSnapshot, error) {
	var s PVEFirewallSnapshot
	var data []byte
	err := db.conn.QueryRowContext(ctx, `
		SELECT connection_id, scope_kind, scope_ref, data, hash, access_status, access_error, fetched_at, changed_at
		FROM pve_firewall_snapshots
		WHERE connection_id = $1 AND scope_kind = $2 AND scope_ref = $3`,
		connID, kind, ref,
	).Scan(&s.ConnectionID, &s.ScopeKind, &s.ScopeRef, &data, &s.Hash, &s.AccessStatus, &s.AccessError, &s.FetchedAt, &s.ChangedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s.Data = data
	return &s, nil
}

// ListPVEFirewallSnapshots returns every stored scope of a connection.
func (db *DB) ListPVEFirewallSnapshots(ctx context.Context, connID string) ([]PVEFirewallSnapshot, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT connection_id, scope_kind, scope_ref, data, hash, access_status, access_error, fetched_at, changed_at
		FROM pve_firewall_snapshots
		WHERE connection_id = $1
		ORDER BY scope_kind, scope_ref`, connID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PVEFirewallSnapshot{}
	for rows.Next() {
		var s PVEFirewallSnapshot
		var data []byte
		if err := rows.Scan(&s.ConnectionID, &s.ScopeKind, &s.ScopeRef, &data, &s.Hash, &s.AccessStatus, &s.AccessError, &s.FetchedAt, &s.ChangedAt); err != nil {
			return nil, err
		}
		s.Data = data
		out = append(out, s)
	}
	return out, rows.Err()
}

// SavePVEFirewallSnapshot stores a successfully read scope. When change is
// non-nil it is recorded in the same transaction, so a snapshot never moves
// without its history entry. changed_at only advances when the hash does.
func (db *DB) SavePVEFirewallSnapshot(ctx context.Context, s PVEFirewallSnapshot, change *PVEFirewallChange) error {
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO pve_firewall_snapshots
			(connection_id, scope_kind, scope_ref, data, hash, access_status, access_error, fetched_at, changed_at)
		VALUES ($1, $2, $3, $4, $5, 'ok', '', now(), now())
		ON CONFLICT (connection_id, scope_kind, scope_ref) DO UPDATE SET
			data = EXCLUDED.data,
			changed_at = CASE WHEN pve_firewall_snapshots.hash = EXCLUDED.hash
			                  THEN pve_firewall_snapshots.changed_at ELSE now() END,
			hash = EXCLUDED.hash,
			access_status = 'ok',
			access_error = '',
			fetched_at = now()`,
		s.ConnectionID, s.ScopeKind, s.ScopeRef, []byte(s.Data), s.Hash,
	); err != nil {
		return err
	}
	if change != nil {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO pve_firewall_changes
				(connection_id, scope_kind, scope_ref, old_hash, new_hash, diff)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			change.ConnectionID, change.ScopeKind, change.ScopeRef,
			change.OldHash, change.NewHash, []byte(change.Diff),
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SetPVEFirewallAccess records that a scope could not be read ('forbidden' or
// 'error'). The last good data and hash are kept so the next successful read
// diffs against them instead of looking like a brand new configuration.
func (db *DB) SetPVEFirewallAccess(ctx context.Context, connID, kind, ref, status, msg string) error {
	_, err := db.conn.ExecContext(ctx, `
		INSERT INTO pve_firewall_snapshots
			(connection_id, scope_kind, scope_ref, access_status, access_error, fetched_at, changed_at)
		VALUES ($1, $2, $3, $4, $5, now(), now())
		ON CONFLICT (connection_id, scope_kind, scope_ref) DO UPDATE SET
			access_status = EXCLUDED.access_status,
			access_error = EXCLUDED.access_error,
			fetched_at = now()`,
		connID, kind, ref, status, msg)
	return err
}

// ListPVEFirewallChanges returns the most recent changes of a connection,
// newest first.
func (db *DB) ListPVEFirewallChanges(ctx context.Context, connID string, limit int) ([]PVEFirewallChange, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := db.conn.QueryContext(ctx, `
		SELECT id, connection_id, scope_kind, scope_ref, old_hash, new_hash, diff, changed_at
		FROM pve_firewall_changes
		WHERE connection_id = $1
		ORDER BY changed_at DESC, id DESC
		LIMIT $2`, connID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PVEFirewallChange{}
	for rows.Next() {
		var c PVEFirewallChange
		var diff []byte
		if err := rows.Scan(&c.ID, &c.ConnectionID, &c.ScopeKind, &c.ScopeRef, &c.OldHash, &c.NewHash, &diff, &c.ChangedAt); err != nil {
			return nil, err
		}
		c.Diff = diff
		out = append(out, c)
	}
	return out, rows.Err()
}

// DeleteStalePVEFirewallSnapshots drops the scopes of a connection that were
// not refreshed since cutoff (a deleted guest, a removed node). Their change
// history is kept until PrunePVEFirewallChanges ages it out.
func (db *DB) DeleteStalePVEFirewallSnapshots(ctx context.Context, connID string, cutoff time.Time) error {
	_, err := db.conn.ExecContext(ctx,
		`DELETE FROM pve_firewall_snapshots WHERE connection_id = $1 AND fetched_at < $2`, connID, cutoff)
	return err
}

// PrunePVEFirewallChanges deletes change history older than cutoff.
func (db *DB) PrunePVEFirewallChanges(ctx context.Context, cutoff time.Time) error {
	_, err := db.conn.ExecContext(ctx, `DELETE FROM pve_firewall_changes WHERE changed_at < $1`, cutoff)
	return err
}
