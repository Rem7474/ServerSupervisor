package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/lib/pq"

	"github.com/serversupervisor/server/internal/models"
)

// ReplaceHostListeners makes the stored listener set equal to the reported one
// in a single transaction. first_seen is preserved for sockets already known.
func (db *DB) ReplaceHostListeners(ctx context.Context, hostID string, listeners []models.HostListener) error {
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now()
	for _, l := range listeners {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO host_listeners (host_id, proto, bind_ip, port, pid, process, scope, first_seen, last_seen)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$8)
			ON CONFLICT (host_id, proto, bind_ip, port) DO UPDATE
			SET pid = EXCLUDED.pid, process = EXCLUDED.process, scope = EXCLUDED.scope, last_seen = EXCLUDED.last_seen`,
			hostID, l.Proto, l.BindIP, l.Port, l.PID, l.Process, l.Scope, now); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM host_listeners WHERE host_id = $1 AND last_seen < $2`, hostID, now); err != nil {
		return err
	}
	return tx.Commit()
}

// ListHostListeners returns the host's current listeners, widest scope first.
func (db *DB) ListHostListeners(ctx context.Context, hostID string) ([]models.HostListener, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT proto, bind_ip, port, pid, process, scope, first_seen, last_seen
		FROM host_listeners WHERE host_id = $1
		ORDER BY CASE scope WHEN 'any' THEN 0 WHEN 'specific' THEN 1 ELSE 2 END, port, proto, bind_ip`, hostID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.HostListener{}
	for rows.Next() {
		var l models.HostListener
		var first, last time.Time
		if err := rows.Scan(&l.Proto, &l.BindIP, &l.Port, &l.PID, &l.Process, &l.Scope, &first, &last); err != nil {
			return nil, err
		}
		l.FirstSeen, l.LastSeen = &first, &last
		out = append(out, l)
	}
	return out, rows.Err()
}

// UpsertHostExposureState stores the non-listener part of a report.
func (db *DB) UpsertHostExposureState(ctx context.Context, hostID string, r *models.ExposureReport) error {
	var docker, sshd, firewall any
	if r.DockerDaemon != nil {
		b, _ := json.Marshal(r.DockerDaemon)
		docker = string(b)
	}
	if r.SSHD != nil {
		b, _ := json.Marshal(r.SSHD)
		sshd = string(b)
	}
	if r.HostFirewall != nil {
		b, _ := json.Marshal(r.HostFirewall)
		firewall = string(b)
	}
	collected := r.CollectedAt
	if collected.IsZero() {
		collected = time.Now()
	}
	_, err := db.conn.ExecContext(ctx, `
		INSERT INTO host_exposure_state (host_id, truncated, docker_daemon, sshd, collected_at, host_firewall)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (host_id) DO UPDATE
		SET truncated = EXCLUDED.truncated, docker_daemon = EXCLUDED.docker_daemon,
		    sshd = EXCLUDED.sshd, collected_at = EXCLUDED.collected_at,
		    host_firewall = EXCLUDED.host_firewall`,
		hostID, r.Truncated, docker, sshd, collected, firewall)
	return err
}

// GetHostExposureState returns (nil, nil) when the host never reported exposure.
func (db *DB) GetHostExposureState(ctx context.Context, hostID string) (*models.HostExposureSurface, error) {
	var s models.HostExposureSurface
	var docker, sshd, firewall []byte
	var collected time.Time
	err := db.conn.QueryRowContext(ctx, `
		SELECT truncated, docker_daemon, sshd, collected_at, host_firewall FROM host_exposure_state WHERE host_id = $1`, hostID).
		Scan(&s.Truncated, &docker, &sshd, &collected, &firewall)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(docker) > 0 {
		s.DockerDaemon = &models.DockerDaemonExposure{}
		if json.Unmarshal(docker, s.DockerDaemon) != nil {
			s.DockerDaemon = nil
		}
	}
	if len(sshd) > 0 {
		s.SSHD = &models.SSHDExposure{}
		if json.Unmarshal(sshd, s.SSHD) != nil {
			s.SSHD = nil
		}
	}
	if len(firewall) > 0 {
		s.HostFirewall = &models.HostFirewall{}
		if json.Unmarshal(firewall, s.HostFirewall) != nil {
			s.HostFirewall = nil
		}
	}
	s.CollectedAt = &collected
	return &s, nil
}

// ExposureFindingInput is one currently-true finding handed to SyncExposureFindings.
type ExposureFindingInput struct {
	RuleKey  string
	Subject  string
	Severity string
	Evidence map[string]any
}

// SyncExposureFindings upserts the active findings and resolves every other
// open finding of the host, atomically. A finding that was resolved and comes
// back is re-opened as new (first_seen reset, acknowledgement cleared).
// changed reports whether any finding was opened, re-opened or resolved.
func (db *DB) SyncExposureFindings(ctx context.Context, hostID string, active []ExposureFindingInput) (changed bool, err error) {
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now()
	for _, f := range active {
		ev, _ := json.Marshal(f.Evidence)
		var inserted bool
		err := tx.QueryRowContext(ctx, `
			INSERT INTO host_exposure_findings (host_id, rule_key, subject, severity, evidence, first_seen, last_seen)
			VALUES ($1,$2,$3,$4,$5,$6,$6)
			ON CONFLICT (host_id, rule_key, subject) DO UPDATE SET
			    severity = EXCLUDED.severity,
			    evidence = EXCLUDED.evidence,
			    last_seen = EXCLUDED.last_seen,
			    first_seen = CASE WHEN host_exposure_findings.resolved_at IS NOT NULL THEN EXCLUDED.first_seen ELSE host_exposure_findings.first_seen END,
			    acknowledged_by = CASE WHEN host_exposure_findings.resolved_at IS NOT NULL THEN NULL ELSE host_exposure_findings.acknowledged_by END,
			    acknowledged_at = CASE WHEN host_exposure_findings.resolved_at IS NOT NULL THEN NULL ELSE host_exposure_findings.acknowledged_at END,
			    ack_reason = CASE WHEN host_exposure_findings.resolved_at IS NOT NULL THEN NULL ELSE host_exposure_findings.ack_reason END,
			    resolved_at = NULL
			RETURNING (xmax = 0) OR first_seen = $6`,
			hostID, f.RuleKey, f.Subject, f.Severity, string(ev), now).Scan(&inserted)
		if err != nil {
			return false, err
		}
		changed = changed || inserted
	}

	// Resolve everything open that is no longer active.
	rows, err := tx.QueryContext(ctx, `
		SELECT id, rule_key, subject FROM host_exposure_findings WHERE host_id = $1 AND resolved_at IS NULL`, hostID)
	if err != nil {
		return false, err
	}
	activeSet := make(map[[2]string]bool, len(active))
	for _, f := range active {
		activeSet[[2]string{f.RuleKey, f.Subject}] = true
	}
	var stale []int64
	for rows.Next() {
		var id int64
		var rule, subject string
		if err := rows.Scan(&id, &rule, &subject); err != nil {
			rows.Close()
			return false, err
		}
		if !activeSet[[2]string{rule, subject}] {
			stale = append(stale, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, err
	}
	for _, id := range stale {
		if _, err := tx.ExecContext(ctx, `UPDATE host_exposure_findings SET resolved_at = $2 WHERE id = $1`, id, now); err != nil {
			return false, err
		}
		changed = true
	}
	return changed, tx.Commit()
}

// ListOpenExposureSubjects returns the subjects of the host's open findings of one rule.
func (db *DB) ListOpenExposureSubjects(ctx context.Context, hostID, ruleKey string) ([]string, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT subject FROM host_exposure_findings WHERE host_id = $1 AND rule_key = $2 AND resolved_at IS NULL`, hostID, ruleKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

const exposureFindingCols = `f.id, f.host_id, COALESCE(h.name, ''), f.rule_key, f.subject, f.severity, f.evidence,
	f.first_seen, f.last_seen, f.resolved_at, COALESCE(f.acknowledged_by, ''), f.acknowledged_at, COALESCE(f.ack_reason, '')`

func scanExposureFinding(sc interface{ Scan(...any) error }) (models.ExposureFinding, error) {
	var f models.ExposureFinding
	var ev []byte
	err := sc.Scan(&f.ID, &f.HostID, &f.HostName, &f.RuleKey, &f.Subject, &f.Severity, &ev,
		&f.FirstSeen, &f.LastSeen, &f.ResolvedAt, &f.AcknowledgedBy, &f.AcknowledgedAt, &f.AckReason)
	if err != nil {
		return f, err
	}
	var parsed any
	if json.Unmarshal(ev, &parsed) == nil {
		f.Evidence = parsed
	}
	return f, nil
}

// ListExposureFindings returns findings matching the filter, most severe first.
func (db *DB) ListExposureFindings(ctx context.Context, flt models.ExposureFindingFilter) ([]models.ExposureFinding, error) {
	q := `SELECT ` + exposureFindingCols + ` FROM host_exposure_findings f JOIN hosts h ON h.id = f.host_id WHERE TRUE`
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		q += " AND " + cond + "$" + strconv.Itoa(len(args))
	}
	switch flt.Status {
	case "resolved":
		q += " AND f.resolved_at IS NOT NULL"
	case "all":
	default:
		q += " AND f.resolved_at IS NULL"
	}
	if flt.HostID != "" {
		add("f.host_id = ", flt.HostID)
	}
	if flt.Severity != "" {
		add("f.severity = ", flt.Severity)
	}
	if flt.HostIDs != nil {
		if len(flt.HostIDs) == 0 {
			return []models.ExposureFinding{}, nil
		}
		args = append(args, pq.Array(flt.HostIDs))
		q += " AND f.host_id = ANY($" + strconv.Itoa(len(args)) + ")"
	}
	q += ` ORDER BY CASE f.severity WHEN 'critical' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 ELSE 3 END,
		h.name, f.rule_key, f.subject`
	rows, err := db.conn.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.ExposureFinding{}
	for rows.Next() {
		f, err := scanExposureFinding(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// GetExposureFinding returns one finding, sql.ErrNoRows when absent.
func (db *DB) GetExposureFinding(ctx context.Context, id int64) (*models.ExposureFinding, error) {
	row := db.conn.QueryRowContext(ctx, `SELECT `+exposureFindingCols+
		` FROM host_exposure_findings f JOIN hosts h ON h.id = f.host_id WHERE f.id = $1`, id)
	f, err := scanExposureFinding(row)
	if err != nil {
		return nil, err
	}
	return &f, nil
}

// SetExposureFindingAck acknowledges (by != "") or un-acknowledges a still-open finding.
func (db *DB) SetExposureFindingAck(ctx context.Context, id int64, by, reason string) error {
	var res sql.Result
	var err error
	if by == "" {
		res, err = db.conn.ExecContext(ctx, `
			UPDATE host_exposure_findings SET acknowledged_by = NULL, acknowledged_at = NULL, ack_reason = NULL
			WHERE id = $1 AND resolved_at IS NULL`, id)
	} else {
		res, err = db.conn.ExecContext(ctx, `
			UPDATE host_exposure_findings SET acknowledged_by = $2, acknowledged_at = now(), ack_reason = $3
			WHERE id = $1 AND resolved_at IS NULL`, id, by, reason)
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// ExposureMaxSeverityRank is the alert-engine view of a host: the rank of its
// most severe open, unacknowledged finding (0 none, 1 low, 2 medium, 3 high, 4 critical).
func (db *DB) ExposureMaxSeverityRank(ctx context.Context, hostID string) (int, error) {
	var rank int
	err := db.conn.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(CASE severity WHEN 'critical' THEN 4 WHEN 'high' THEN 3 WHEN 'medium' THEN 2 ELSE 1 END), 0)
		FROM host_exposure_findings
		WHERE host_id = $1 AND resolved_at IS NULL AND acknowledged_at IS NULL`, hostID).Scan(&rank)
	return rank, err
}

// CountOpenExposureFindings counts the host's open, unacknowledged findings of one rule.
func (db *DB) CountOpenExposureFindings(ctx context.Context, hostID, ruleKey string) (int, error) {
	var n int
	err := db.conn.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM host_exposure_findings
		WHERE host_id = $1 AND rule_key = $2 AND resolved_at IS NULL AND acknowledged_at IS NULL`, hostID, ruleKey).Scan(&n)
	return n, err
}
