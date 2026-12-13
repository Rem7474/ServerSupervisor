package database

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// NetworkZone is a named segment of the network.
type NetworkZone struct {
	ID          string              `json:"id"`
	Key         string              `json:"key"`
	Label       string              `json:"label"`
	Description string              `json:"description"`
	Color       string              `json:"color"`
	NPMAllowed  bool                `json:"npm_allowed"`
	Sort        int                 `json:"sort"`
	Members     []NetworkZoneMember `json:"members"`
}

// NetworkZoneMember attaches a host, guest, CIDR or address to a zone.
type NetworkZoneMember struct {
	ID     string `json:"id"`
	ZoneID string `json:"zone_id"`
	Kind   string `json:"kind"`
	Ref    string `json:"ref"`
}

// NetworkFlowRule is one declared flow, with the reason it exists.
type NetworkFlowRule struct {
	ID        string     `json:"id"`
	SrcKind   string     `json:"src_kind"`
	SrcRef    string     `json:"src_ref"`
	DstKind   string     `json:"dst_kind"`
	DstRef    string     `json:"dst_ref"`
	Proto     string     `json:"proto"`
	Ports     string     `json:"ports"`
	Reason    string     `json:"reason"`
	Owner     string     `json:"owner"`
	Enabled   bool       `json:"enabled"`
	Status    string     `json:"status"`
	Origin    string     `json:"origin"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	CreatedBy string     `json:"created_by"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// ListNetworkZones returns every zone with its members, ordered for display.
func (db *DB) ListNetworkZones(ctx context.Context) ([]NetworkZone, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT id, key, label, description, color, npm_allowed, sort
		FROM network_zones ORDER BY sort, key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	zones := []NetworkZone{}
	idx := map[string]int{}
	for rows.Next() {
		var z NetworkZone
		if err := rows.Scan(&z.ID, &z.Key, &z.Label, &z.Description, &z.Color, &z.NPMAllowed, &z.Sort); err != nil {
			return nil, err
		}
		z.Members = []NetworkZoneMember{}
		idx[z.ID] = len(zones)
		zones = append(zones, z)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	mrows, err := db.conn.QueryContext(ctx, `
		SELECT id, zone_id, kind, ref FROM network_zone_members ORDER BY kind, ref`)
	if err != nil {
		return nil, err
	}
	defer mrows.Close()
	for mrows.Next() {
		var m NetworkZoneMember
		if err := mrows.Scan(&m.ID, &m.ZoneID, &m.Kind, &m.Ref); err != nil {
			return nil, err
		}
		if i, ok := idx[m.ZoneID]; ok {
			zones[i].Members = append(zones[i].Members, m)
		}
	}
	return zones, mrows.Err()
}

// GetNetworkZoneByKey returns the zone with that key, or (nil, nil).
func (db *DB) GetNetworkZoneByKey(ctx context.Context, key string) (*NetworkZone, error) {
	var z NetworkZone
	err := db.conn.QueryRowContext(ctx, `
		SELECT id, key, label, description, color, npm_allowed, sort
		FROM network_zones WHERE key = $1`, key,
	).Scan(&z.ID, &z.Key, &z.Label, &z.Description, &z.Color, &z.NPMAllowed, &z.Sort)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	z.Members = []NetworkZoneMember{}
	return &z, nil
}

// CreateNetworkZone inserts a zone and returns its id.
func (db *DB) CreateNetworkZone(ctx context.Context, z NetworkZone) (string, error) {
	var id string
	err := db.conn.QueryRowContext(ctx, `
		INSERT INTO network_zones (key, label, description, color, npm_allowed, sort)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		z.Key, z.Label, z.Description, z.Color, z.NPMAllowed, z.Sort).Scan(&id)
	return id, err
}

// UpdateNetworkZone changes a zone's presentation and NPM flag; the key is
// immutable because flow rules reference it.
func (db *DB) UpdateNetworkZone(ctx context.Context, z NetworkZone) (bool, error) {
	res, err := db.conn.ExecContext(ctx, `
		UPDATE network_zones SET label = $2, description = $3, color = $4, npm_allowed = $5, sort = $6
		WHERE id = $1`, z.ID, z.Label, z.Description, z.Color, z.NPMAllowed, z.Sort)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// CountFlowRulesForZoneKey counts the flow rules that name a zone as source or
// destination.
func (db *DB) CountFlowRulesForZoneKey(ctx context.Context, key string) (int, error) {
	var n int
	err := db.conn.QueryRowContext(ctx, `
		SELECT count(*) FROM network_flow_rules
		WHERE (src_kind = 'zone' AND src_ref = $1) OR (dst_kind = 'zone' AND dst_ref = $1)`, key).Scan(&n)
	return n, err
}

// DeleteNetworkZone removes a zone and, by cascade, its members.
func (db *DB) DeleteNetworkZone(ctx context.Context, id string) (bool, error) {
	res, err := db.conn.ExecContext(ctx, `DELETE FROM network_zones WHERE id = $1`, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// AddNetworkZoneMember attaches a member; adding an existing one is a no-op and
// returns the existing id.
func (db *DB) AddNetworkZoneMember(ctx context.Context, zoneID, kind, ref string) (string, error) {
	var id string
	err := db.conn.QueryRowContext(ctx, `
		INSERT INTO network_zone_members (zone_id, kind, ref) VALUES ($1, $2, $3)
		ON CONFLICT (zone_id, kind, ref) DO UPDATE SET ref = EXCLUDED.ref
		RETURNING id`, zoneID, kind, ref).Scan(&id)
	return id, err
}

// DeleteNetworkZoneMember detaches a member of a zone.
func (db *DB) DeleteNetworkZoneMember(ctx context.Context, zoneID, memberID string) (bool, error) {
	res, err := db.conn.ExecContext(ctx,
		`DELETE FROM network_zone_members WHERE id = $1 AND zone_id = $2`, memberID, zoneID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

const flowCols = `id, src_kind, src_ref, dst_kind, dst_ref, proto, ports, reason, owner, enabled, status, origin, expires_at, created_by, created_at, updated_at`

func scanFlow(sc interface{ Scan(...any) error }) (NetworkFlowRule, error) {
	var f NetworkFlowRule
	err := sc.Scan(&f.ID, &f.SrcKind, &f.SrcRef, &f.DstKind, &f.DstRef, &f.Proto, &f.Ports, &f.Reason,
		&f.Owner, &f.Enabled, &f.Status, &f.Origin, &f.ExpiresAt, &f.CreatedBy, &f.CreatedAt, &f.UpdatedAt)
	return f, err
}

// ListNetworkFlowRules returns every declared flow, newest first.
func (db *DB) ListNetworkFlowRules(ctx context.Context) ([]NetworkFlowRule, error) {
	rows, err := db.conn.QueryContext(ctx, `SELECT `+flowCols+` FROM network_flow_rules ORDER BY created_at DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NetworkFlowRule{}
	for rows.Next() {
		f, err := scanFlow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// GetNetworkFlowRule returns a flow, or (nil, nil).
func (db *DB) GetNetworkFlowRule(ctx context.Context, id string) (*NetworkFlowRule, error) {
	f, err := scanFlow(db.conn.QueryRowContext(ctx, `SELECT `+flowCols+` FROM network_flow_rules WHERE id = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &f, nil
}

// CreateNetworkFlowRule inserts a flow and returns its id.
func (db *DB) CreateNetworkFlowRule(ctx context.Context, f NetworkFlowRule) (string, error) {
	var id string
	err := db.conn.QueryRowContext(ctx, `
		INSERT INTO network_flow_rules
			(src_kind, src_ref, dst_kind, dst_ref, proto, ports, reason, owner, enabled, status, origin, expires_at, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) RETURNING id`,
		f.SrcKind, f.SrcRef, f.DstKind, f.DstRef, f.Proto, f.Ports, f.Reason, f.Owner,
		f.Enabled, f.Status, f.Origin, f.ExpiresAt, f.CreatedBy).Scan(&id)
	return id, err
}

// UpdateNetworkFlowRule rewrites a flow's editable fields (not its origin).
func (db *DB) UpdateNetworkFlowRule(ctx context.Context, f NetworkFlowRule) (bool, error) {
	res, err := db.conn.ExecContext(ctx, `
		UPDATE network_flow_rules SET
			src_kind=$2, src_ref=$3, dst_kind=$4, dst_ref=$5, proto=$6, ports=$7,
			reason=$8, owner=$9, enabled=$10, status=$11, expires_at=$12, updated_at=now()
		WHERE id = $1`,
		f.ID, f.SrcKind, f.SrcRef, f.DstKind, f.DstRef, f.Proto, f.Ports,
		f.Reason, f.Owner, f.Enabled, f.Status, f.ExpiresAt)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// DeleteNetworkFlowRule removes a flow.
func (db *DB) DeleteNetworkFlowRule(ctx context.Context, id string) (bool, error) {
	res, err := db.conn.ExecContext(ctx, `DELETE FROM network_flow_rules WHERE id = $1`, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}
