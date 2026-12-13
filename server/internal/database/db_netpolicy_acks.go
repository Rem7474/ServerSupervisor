package database

import (
	"context"
	"time"
)

// NetworkPolicyAck records that a compliance finding was accepted on purpose.
type NetworkPolicyAck struct {
	Code    string    `json:"code"`
	Subject string    `json:"subject"`
	Reason  string    `json:"reason"`
	AckedBy string    `json:"acked_by"`
	AckedAt time.Time `json:"acked_at"`
}

// ListNetworkPolicyAcks returns every acknowledgement.
func (db *DB) ListNetworkPolicyAcks(ctx context.Context) ([]NetworkPolicyAck, error) {
	rows, err := db.conn.QueryContext(ctx,
		`SELECT code, subject, reason, acked_by, acked_at FROM network_policy_acks ORDER BY code, subject`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NetworkPolicyAck{}
	for rows.Next() {
		var a NetworkPolicyAck
		if err := rows.Scan(&a.Code, &a.Subject, &a.Reason, &a.AckedBy, &a.AckedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// SetNetworkPolicyAck stores or replaces the acknowledgement of one finding.
func (db *DB) SetNetworkPolicyAck(ctx context.Context, a NetworkPolicyAck) error {
	_, err := db.conn.ExecContext(ctx, `
		INSERT INTO network_policy_acks (code, subject, reason, acked_by)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (code, subject) DO UPDATE
		SET reason = EXCLUDED.reason, acked_by = EXCLUDED.acked_by, acked_at = now()`,
		a.Code, a.Subject, a.Reason, a.AckedBy)
	return err
}

// DeleteNetworkPolicyAck removes an acknowledgement and reports whether one existed.
func (db *DB) DeleteNetworkPolicyAck(ctx context.Context, code, subject string) (bool, error) {
	res, err := db.conn.ExecContext(ctx, `DELETE FROM network_policy_acks WHERE code = $1 AND subject = $2`, code, subject)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
