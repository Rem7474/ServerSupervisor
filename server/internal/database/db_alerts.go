package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/lib/pq"
	"strings"
	"time"

	"github.com/serversupervisor/server/internal/models"
)

// ========== Alert Rules ==========

func (db *DB) CreateAlertRule(ctx context.Context, rule *models.AlertRule) error {
	rule.NormalizeCompatibility()
	actionsJSON, _ := json.Marshal(rule.Actions)
	proxmoxScopeJSON, _ := json.Marshal(rule.ProxmoxScope)
	dockerScopeJSON, _ := json.Marshal(rule.DockerScope)
	upsScopeJSON, _ := json.Marshal(rule.UPSScope)
	return db.conn.QueryRowContext(ctx,
		`INSERT INTO alert_rules (name, source_type, host_id, proxmox_scope, docker_scope, metric, operator, threshold_warn, threshold_crit, threshold_clear_warn, threshold_clear_crit, duration_seconds, actions, enabled, baseline_window_seconds, target_type, host_group_id, target_tags, ups_scope)
 VALUES ($1,$2,$3,CAST($4 AS JSONB),CAST($5 AS JSONB),$6,$7,$8,$9,$10,$11,$12,CAST($13 AS JSONB),$14,$15,$16,$17,CAST($18 AS JSONB),CAST($19 AS JSONB))
 RETURNING id, created_at, updated_at`,
		rule.Name, rule.SourceType, rule.HostID, string(proxmoxScopeJSON), string(dockerScopeJSON), rule.Metric, rule.Operator, rule.ThresholdWarn, rule.ThresholdCrit, rule.ThresholdClearWarn, rule.ThresholdClearCrit, rule.DurationSeconds, string(actionsJSON), rule.Enabled, rule.BaselineWindowSeconds,
		rule.TargetType, rule.HostGroupID, marshalTags(rule.TargetTags), string(upsScopeJSON),
	).Scan(&rule.ID, &rule.CreatedAt, &rule.UpdatedAt)
}

func (db *DB) UpdateAlertRule(ctx context.Context, rule *models.AlertRule) error {
	rule.NormalizeCompatibility()
	actionsJSON, _ := json.Marshal(rule.Actions)
	proxmoxScopeJSON, _ := json.Marshal(rule.ProxmoxScope)
	dockerScopeJSON, _ := json.Marshal(rule.DockerScope)
	upsScopeJSON, _ := json.Marshal(rule.UPSScope)
	_, err := db.conn.ExecContext(ctx,
		`UPDATE alert_rules SET
name = $1,
source_type = $2,
host_id = $3,
proxmox_scope = CAST($4 AS JSONB),
docker_scope = CAST($5 AS JSONB),
metric = $6,
operator = $7,
threshold_warn = $8,
threshold_crit = $9,
threshold_clear_warn = $10,
threshold_clear_crit = $11,
duration_seconds = $12,
actions = CAST($13 AS JSONB),
enabled = $14,
baseline_window_seconds = $15,
target_type = $16,
host_group_id = $17,
target_tags = CAST($18 AS JSONB),
ups_scope = CAST($20 AS JSONB),
updated_at = NOW()
 WHERE id = $19`,
		rule.Name, rule.SourceType, rule.HostID, string(proxmoxScopeJSON), string(dockerScopeJSON), rule.Metric, rule.Operator, rule.ThresholdWarn, rule.ThresholdCrit, rule.ThresholdClearWarn, rule.ThresholdClearCrit, rule.DurationSeconds, string(actionsJSON), rule.Enabled, rule.BaselineWindowSeconds,
		rule.TargetType, rule.HostGroupID, marshalTags(rule.TargetTags), rule.ID, string(upsScopeJSON),
	)
	return err
}

// DeleteAlertRule removes a rule. Its open incidents are resolved in the
// same transaction (silently: nothing evaluates them once the rule is gone,
// and the foreign key would otherwise leave them open with a NULL rule_id),
// each with an alert_resolved_rule_deleted audit entry attributed to actor.
func (db *DB) DeleteAlertRule(ctx context.Context, id int64, actor string) error {
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.QueryContext(ctx,
		`UPDATE alert_incidents SET resolved_at = NOW()
		 WHERE rule_id = $1 AND resolved_at IS NULL
		 RETURNING id, host_id, severity`, id)
	if err != nil {
		return err
	}
	type resolved struct {
		id               int64
		hostID, severity string
	}
	var incidents []resolved
	for rows.Next() {
		var r resolved
		if err := rows.Scan(&r.id, &r.hostID, &r.severity); err != nil {
			_ = rows.Close()
			return err
		}
		incidents = append(incidents, r)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}

	const action = "alert_resolved_rule_deleted"
	for _, inc := range incidents {
		details := fmt.Sprintf(`{"rule_id":%d,"incident_id":%d,"severity":%q}`, id, inc.id, inc.severity)
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO audit_logs (username, action, host_id, ip_address, details, status, category)
			 VALUES ($1, $2, $3, '', $4, 'success', $5)`,
			actor, action, inc.hostID, details, models.CategorizeAuditAction(action)); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM alert_rules WHERE id = $1`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (db *DB) GetAlertRules(ctx context.Context) ([]models.AlertRule, error) {
	rows, err := db.conn.QueryContext(ctx,
		`SELECT ar.id, ar.name, ar.source_type, ar.host_id, ar.proxmox_scope, ar.docker_scope, ar.metric, ar.operator,
        ar.threshold_warn, ar.threshold_crit, ar.threshold_clear_warn, ar.threshold_clear_crit,
        ar.duration_seconds, ar.actions, ar.last_fired, ar.enabled, ar.created_at, ar.updated_at,
        ar.baseline_window_seconds, ar.target_type, ar.host_group_id, ar.target_tags::text, ar.ups_scope,
        COALESCE(ic.active_count, 0)
 FROM alert_rules ar
 LEFT JOIN (
   SELECT rule_id, COUNT(*) AS active_count
   FROM alert_incidents
   WHERE resolved_at IS NULL
   GROUP BY rule_id
 ) ic ON ic.rule_id = ar.id
 ORDER BY ar.created_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var rules []models.AlertRule
	for rows.Next() {
		var r models.AlertRule
		var name, hostID, sourceType sql.NullString
		var thresholdWarn, thresholdCrit, thresholdClearWarn, thresholdClearCrit sql.NullFloat64
		var actionsJSON, proxmoxScopeJSON, dockerScopeJSON, upsScopeJSON []byte
		var lastFired, updatedAt sql.NullTime
		var baselineWindowSeconds sql.NullInt64
		var hostGroupID sql.NullString
		var targetTagsJSON string

		if err := rows.Scan(
			&r.ID, &name, &sourceType, &hostID, &proxmoxScopeJSON, &dockerScopeJSON, &r.Metric, &r.Operator, &thresholdWarn, &thresholdCrit,
			&thresholdClearWarn, &thresholdClearCrit, &r.DurationSeconds,
			&actionsJSON, &lastFired, &r.Enabled, &r.CreatedAt, &updatedAt,
			&baselineWindowSeconds, &r.TargetType, &hostGroupID, &targetTagsJSON, &upsScopeJSON,
			&r.ActiveIncidentCount,
		); err != nil {
			continue
		}
		applyAlertRuleTarget(&r, hostGroupID, targetTagsJSON)

		if name.Valid {
			r.Name = &name.String
		}
		if hostID.Valid {
			r.HostID = &hostID.String
		}
		if sourceType.Valid {
			r.SourceType = models.AlertSourceType(sourceType.String)
		}
		if thresholdWarn.Valid {
			r.ThresholdWarn = &thresholdWarn.Float64
		}
		if thresholdCrit.Valid {
			r.ThresholdCrit = &thresholdCrit.Float64
		}
		if thresholdClearWarn.Valid {
			r.ThresholdClearWarn = &thresholdClearWarn.Float64
		}
		if thresholdClearCrit.Valid {
			r.ThresholdClearCrit = &thresholdClearCrit.Float64
		}
		if lastFired.Valid {
			r.LastFired = &lastFired.Time
		}
		if updatedAt.Valid {
			r.UpdatedAt = &updatedAt.Time
		}
		if baselineWindowSeconds.Valid {
			v := int(baselineWindowSeconds.Int64)
			r.BaselineWindowSeconds = &v
		}
		if len(actionsJSON) > 0 {
			_ = json.Unmarshal(actionsJSON, &r.Actions)
		}
		if len(proxmoxScopeJSON) > 0 {
			_ = json.Unmarshal(proxmoxScopeJSON, &r.ProxmoxScope)
		}
		if len(dockerScopeJSON) > 0 {
			_ = json.Unmarshal(dockerScopeJSON, &r.DockerScope)
		}
		if len(upsScopeJSON) > 0 {
			_ = json.Unmarshal(upsScopeJSON, &r.UPSScope)
		}
		if r.Actions.Channels == nil {
			r.Actions.Channels = []string{}
		}
		r.NormalizeCompatibility()

		rules = append(rules, r)
	}
	return rules, nil
}

// ========== Alert Incidents ==========

func (db *DB) GetOpenAlertIncident(ctx context.Context, ruleID int64, hostID string) (*models.AlertIncident, error) {
	var inc models.AlertIncident
	var nullableRuleID sql.NullInt64
	var nullableCommandID sql.NullString
	var ackAt, lastEscalatedAt sql.NullTime
	var ackBy sql.NullString
	var correlatedWith sql.NullInt64
	err := db.conn.QueryRowContext(ctx,
		`SELECT id, rule_id, host_id, severity, triggered_at, resolved_at, value, command_id,
 acknowledged_at, acknowledged_by, last_escalated_at, correlated_with
 FROM alert_incidents
 WHERE rule_id = $1 AND host_id = $2 AND resolved_at IS NULL
 ORDER BY triggered_at DESC LIMIT 1`,
		ruleID, hostID,
	).Scan(&inc.ID, &nullableRuleID, &inc.HostID, &inc.Severity, &inc.TriggeredAt, &inc.ResolvedAt, &inc.Value, &nullableCommandID,
		&ackAt, &ackBy, &lastEscalatedAt, &correlatedWith)
	if err != nil {
		return nil, err
	}
	if nullableRuleID.Valid {
		inc.RuleID = &nullableRuleID.Int64
	}
	if nullableCommandID.Valid {
		inc.CommandID = &nullableCommandID.String
	}
	if ackAt.Valid {
		inc.AcknowledgedAt = &ackAt.Time
	}
	if ackBy.Valid {
		inc.AcknowledgedBy = &ackBy.String
	}
	if lastEscalatedAt.Valid {
		inc.LastEscalatedAt = &lastEscalatedAt.Time
	}
	if correlatedWith.Valid {
		inc.CorrelatedWith = &correlatedWith.Int64
	}
	return &inc, nil
}

// GetOpenHostDownIncidentID returns the id of hostID's own open
// status_offline/heartbeat_timeout incident, if any — the "root cause" a
// cascading child incident on the same host correlates against (see
// maybeCorrelateWithHostDown in internal/alerts/engine.go). Returns (nil, nil)
// when the host isn't currently down.
func (db *DB) GetOpenHostDownIncidentID(ctx context.Context, hostID string) (*int64, error) {
	var id int64
	err := db.conn.QueryRowContext(ctx,
		`SELECT ai.id FROM alert_incidents ai
		 JOIN alert_rules ar ON ar.id = ai.rule_id
		 WHERE ai.host_id = $1 AND ai.resolved_at IS NULL
		   AND ar.metric IN ('status_offline', 'heartbeat_timeout')
		 ORDER BY ai.triggered_at ASC LIMIT 1`,
		hostID,
	).Scan(&id)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

// SetAlertIncidentCorrelation links a newly-created incident to the host-down
// incident it cascaded from. Called once at creation time, never updated
// afterward (see migration 088's comment).
func (db *DB) SetAlertIncidentCorrelation(ctx context.Context, id, correlatedWith int64) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE alert_incidents SET correlated_with = $2 WHERE id = $1`,
		id, correlatedWith,
	)
	return err
}

func (db *DB) ListAllOpenAlertIncidents(ctx context.Context) (map[string]*models.AlertIncident, error) {
	rows, err := db.conn.QueryContext(ctx,
		`SELECT id, rule_id, host_id, severity, triggered_at, resolved_at, value, command_id,
		 acknowledged_at, acknowledged_by, last_escalated_at, correlated_with
		 FROM alert_incidents
		 WHERE resolved_at IS NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	res := make(map[string]*models.AlertIncident)
	for rows.Next() {
		var inc models.AlertIncident
		var nullableRuleID sql.NullInt64
		var nullableCommandID sql.NullString
		var ackAt, lastEscalatedAt sql.NullTime
		var ackBy sql.NullString
		var correlatedWith sql.NullInt64

		if err := rows.Scan(&inc.ID, &nullableRuleID, &inc.HostID, &inc.Severity, &inc.TriggeredAt, &inc.ResolvedAt, &inc.Value, &nullableCommandID,
			&ackAt, &ackBy, &lastEscalatedAt, &correlatedWith); err == nil {
			if nullableRuleID.Valid {
				inc.RuleID = &nullableRuleID.Int64
			}
			if nullableCommandID.Valid {
				inc.CommandID = &nullableCommandID.String
			}
			if ackAt.Valid {
				inc.AcknowledgedAt = &ackAt.Time
			}
			if ackBy.Valid {
				inc.AcknowledgedBy = &ackBy.String
			}
			if lastEscalatedAt.Valid {
				inc.LastEscalatedAt = &lastEscalatedAt.Time
			}
			if correlatedWith.Valid {
				inc.CorrelatedWith = &correlatedWith.Int64
			}
			if inc.RuleID != nil {
				key := fmt.Sprintf("%d|%s", *inc.RuleID, inc.HostID)
				res[key] = &inc
			}
		}
	}
	return res, nil
}

// ListOpenAlertIncidentsByRule returns all unresolved incidents for a rule.
func (db *DB) ListOpenAlertIncidentsByRule(ctx context.Context, ruleID int64) ([]models.AlertIncident, error) {
	rows, err := db.conn.QueryContext(ctx,
		`SELECT id, rule_id, host_id, severity, triggered_at, resolved_at, value
		 FROM alert_incidents
		 WHERE rule_id = $1 AND resolved_at IS NULL
		 ORDER BY triggered_at DESC`,
		ruleID,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	incidents := make([]models.AlertIncident, 0)
	for rows.Next() {
		var inc models.AlertIncident
		var nullableRuleID sql.NullInt64
		if err := rows.Scan(&inc.ID, &nullableRuleID, &inc.HostID, &inc.Severity, &inc.TriggeredAt, &inc.ResolvedAt, &inc.Value); err != nil {
			continue
		}
		if nullableRuleID.Valid {
			inc.RuleID = &nullableRuleID.Int64
		}
		incidents = append(incidents, inc)
	}
	return incidents, rows.Err()
}

// CreateAlertIncident inserts a new alert incident and returns its generated ID.
func (db *DB) CreateAlertIncident(ctx context.Context, ruleID int64, hostID string, value float64, severity string) (int64, error) {
	var id int64
	if severity == "" {
		severity = "crit"
	}
	err := db.conn.QueryRowContext(ctx,
		`INSERT INTO alert_incidents (rule_id, host_id, value, severity) VALUES ($1, $2, $3, $4) RETURNING id`,
		ruleID, hostID, value, severity,
	).Scan(&id)
	return id, err
}

func (db *DB) ResolveAlertIncident(ctx context.Context, id int64) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE alert_incidents SET resolved_at = NOW() WHERE id = $1 AND resolved_at IS NULL`,
		id,
	)
	return err
}

// AcknowledgeAlertIncident marks an open incident as being handled. A no-op
// (no error) if the incident is already acknowledged or already resolved —
// acknowledging is idempotent from the caller's point of view, same as
// resolving twice being harmless.
func (db *DB) AcknowledgeAlertIncident(ctx context.Context, id int64, username string) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE alert_incidents SET acknowledged_at = NOW(), acknowledged_by = $2
		 WHERE id = $1 AND resolved_at IS NULL AND acknowledged_at IS NULL`,
		id, username,
	)
	return err
}

// UpdateAlertIncidentLastEscalated stamps the last time the engine re-sent a
// notification for this open, unacknowledged incident (AlertActions.EscalateAfterMinutes).
func (db *DB) UpdateAlertIncidentLastEscalated(ctx context.Context, id int64, t time.Time) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE alert_incidents SET last_escalated_at = $2 WHERE id = $1`,
		id, t,
	)
	return err
}

// UpdateAlertRuleLastFired stamps the rule's last-fired time. The engine uses
// this to enforce AlertActions.Cooldown between repeated notifications/command
// triggers for a rule that keeps flapping across the fire/resolve boundary.
func (db *DB) UpdateAlertRuleLastFired(ctx context.Context, ruleID int64, t time.Time) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE alert_rules SET last_fired = $2 WHERE id = $1`,
		ruleID, t,
	)
	return err
}

// UpdateAlertIncidentCommandID links an incident to the remote_commands row
// its command_trigger dispatched, so the remediation outcome can be read back
// alongside the incident later (see GetAlertIncidents' join).
func (db *DB) UpdateAlertIncidentCommandID(ctx context.Context, incidentID int64, commandID string) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE alert_incidents SET command_id = $2 WHERE id = $1`,
		incidentID, commandID,
	)
	return err
}

// UpdateAlertIncidentContext refreshes the host/value/severity of an open incident.
// This keeps the active incident aligned with the latest evaluation state.
func (db *DB) UpdateAlertIncidentContext(ctx context.Context, id int64, hostID string, value float64, severity string) error {
	if severity == "" {
		severity = "crit"
	}
	_, err := db.conn.ExecContext(ctx,
		`UPDATE alert_incidents
		 SET host_id = $2,
		     value = $3,
		     severity = $4
		 WHERE id = $1 AND resolved_at IS NULL`,
		id, hostID, value, severity,
	)
	return err
}

// ResolveOpenAlertIncidentsByRule marks all open incidents for a rule as resolved.
// It returns the number of incidents that were updated.
func (db *DB) ResolveOpenAlertIncidentsByRule(ctx context.Context, ruleID int64) (int64, error) {
	result, err := db.conn.ExecContext(ctx,
		`UPDATE alert_incidents SET resolved_at = NOW() WHERE rule_id = $1 AND resolved_at IS NULL`,
		ruleID,
	)
	if err != nil {
		return 0, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	return rows, nil
}

func (db *DB) GetAlertIncidents(ctx context.Context, limit, offset int) ([]models.AlertIncident, error) {
	rows, err := db.conn.QueryContext(ctx,
		`SELECT ai.id, ai.rule_id, ai.host_id, ai.severity, ai.triggered_at, ai.resolved_at, ai.value,
		        ai.command_id, COALESCE(rc.status, '') AS command_status,
		        ai.acknowledged_at, ai.acknowledged_by, ai.correlated_with
 FROM alert_incidents ai
 LEFT JOIN remote_commands rc ON rc.id = ai.command_id
 ORDER BY ai.triggered_at DESC LIMIT $1 OFFSET $2`,
		limit, offset,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var incidents []models.AlertIncident
	for rows.Next() {
		var inc models.AlertIncident
		var nullableRuleID sql.NullInt64
		var nullableCommandID sql.NullString
		var ackAt sql.NullTime
		var ackBy sql.NullString
		var correlatedWith sql.NullInt64
		if err := rows.Scan(&inc.ID, &nullableRuleID, &inc.HostID, &inc.Severity, &inc.TriggeredAt, &inc.ResolvedAt, &inc.Value, &nullableCommandID, &inc.CommandStatus, &ackAt, &ackBy, &correlatedWith); err != nil {
			continue
		}
		if nullableRuleID.Valid {
			inc.RuleID = &nullableRuleID.Int64
		}
		if nullableCommandID.Valid {
			inc.CommandID = &nullableCommandID.String
		}
		if ackAt.Valid {
			inc.AcknowledgedAt = &ackAt.Time
		}
		if ackBy.Valid {
			inc.AcknowledgedBy = &ackBy.String
		}
		if correlatedWith.Valid {
			inc.CorrelatedWith = &correlatedWith.Int64
		}
		db.enrichDockerIncident(ctx, &inc)
		incidents = append(incidents, inc)
	}
	return incidents, nil
}

// AlertIncidentFilter selects incidents. HostIDs nil means every host.
type AlertIncidentFilter struct {
	HostIDs  []string
	HostID   string
	OpenOnly bool
	BeforeID int64 // 0 starts from the newest
	Limit    int
}

// AlertIncidentView is an incident with the names needed to read it alone.
type AlertIncidentView struct {
	models.AlertIncident
	RuleName, Metric string
	// OwnerID and OwnerName are the supervised host the target belongs to; empty
	// for a target that is not tied to one (UPS, probe, Proxmox).
	OwnerID, OwnerName string
	Container          string
	// TargetName names a target that is not a host: a Proxmox object or a UPS.
	// Empty when it no longer exists.
	TargetName string
}

// SearchAlertIncidents returns incidents, newest first. With HostIDs, those
// that cannot be tied to one of these hosts are left out.
func (db *DB) SearchAlertIncidents(ctx context.Context, f AlertIncidentFilter) ([]AlertIncidentView, error) {
	rows, err := db.conn.QueryContext(ctx, `
		WITH incidents AS (
			SELECT ai.*, COALESCE(dc.name, '') AS container,
			       CASE WHEN ai.host_id LIKE 'docker:container:%' THEN dc.host_id
			            WHEN ai.host_id LIKE 'docker:compose:%' THEN split_part(ai.host_id, ':', 3)
			            ELSE ai.host_id END AS owner_id
			FROM alert_incidents ai
			LEFT JOIN docker_containers dc ON ai.host_id = 'docker:container:' || dc.id
		)
		SELECT i.id, i.rule_id, COALESCE(i.host_id, ''), i.severity, i.triggered_at, i.resolved_at, COALESCE(i.value, 0),
		       i.acknowledged_at, i.correlated_with, COALESCE(NULLIF(ar.name, ''), ar.metric, ''), COALESCE(ar.metric, ''),
		       COALESCE(h.id, ''), COALESCE(h.name, ''), i.container,
		       COALESCE(CASE
		         WHEN i.host_id LIKE 'proxmox:node:%' THEN (SELECT node_name FROM proxmox_nodes WHERE id::text = split_part(i.host_id, ':', 3))
		         WHEN i.host_id LIKE 'proxmox:guest:%' THEN (SELECT name || ' (' || vmid || ')' FROM proxmox_guests WHERE id::text = split_part(i.host_id, ':', 3))
		         WHEN i.host_id LIKE 'proxmox:storage:%' THEN (SELECT storage_name || ' on ' || node_name FROM proxmox_storages WHERE id::text = split_part(i.host_id, ':', 3))
		         WHEN i.host_id LIKE 'proxmox:disk:%' THEN (SELECT dev_path || ' on ' || node_name FROM proxmox_disks WHERE id::text = split_part(i.host_id, ':', 3))
		         WHEN i.host_id LIKE 'proxmox:connection:%' THEN (SELECT name FROM proxmox_connections WHERE id::text = split_part(i.host_id, ':', 3))
		         WHEN i.host_id LIKE 'ups:%' THEN (SELECT name FROM ups_devices WHERE id::text = split_part(i.host_id, ':', 2))
		       END, '')
		FROM incidents i
		LEFT JOIN hosts h ON h.id = i.owner_id
		LEFT JOIN alert_rules ar ON ar.id = i.rule_id
		WHERE ($1::text[] IS NULL OR h.id = ANY($1))
		  AND ($2 = '' OR h.id = $2)
		  AND (NOT $3 OR i.resolved_at IS NULL)
		  AND ($4 = 0 OR i.id < $4)
		ORDER BY i.id DESC LIMIT $5`,
		pq.Array(f.HostIDs), f.HostID, f.OpenOnly, f.BeforeID, f.Limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []AlertIncidentView
	for rows.Next() {
		var v AlertIncidentView
		if err := rows.Scan(&v.ID, &v.RuleID, &v.HostID, &v.Severity, &v.TriggeredAt, &v.ResolvedAt, &v.Value,
			&v.AcknowledgedAt, &v.CorrelatedWith, &v.RuleName, &v.Metric, &v.OwnerID, &v.OwnerName, &v.Container, &v.TargetName); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// AlertIncidentWithRule embeds AlertIncident and adds the associated rule name for display.
type AlertIncidentWithRule struct {
	models.AlertIncident
	RuleName string `json:"rule_name"`
	Metric   string `json:"metric"`
}

// GetAlertIncidentsByHost returns the most recent alert incidents for a host,
// joined with the rule name for display in timelines and history.
func (db *DB) GetAlertIncidentsByHost(ctx context.Context, hostID string, limit int) ([]AlertIncidentWithRule, error) {
	rows, err := db.conn.QueryContext(ctx,
		`SELECT ai.id, ai.rule_id, ai.host_id, ai.severity, ai.triggered_at, ai.resolved_at, ai.value,
		        COALESCE(ar.name, '') AS rule_name, COALESCE(ar.metric, '') AS metric
		 FROM alert_incidents ai
		 LEFT JOIN alert_rules ar ON ar.id = ai.rule_id
		 WHERE ai.host_id = $1
		 ORDER BY ai.triggered_at DESC
		 LIMIT $2`, hostID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var result []AlertIncidentWithRule
	for rows.Next() {
		var inc AlertIncidentWithRule
		var nullableRuleID sql.NullInt64
		if err := rows.Scan(&inc.ID, &nullableRuleID, &inc.HostID, &inc.Severity, &inc.TriggeredAt, &inc.ResolvedAt, &inc.Value, &inc.RuleName, &inc.Metric); err != nil {
			continue
		}
		if nullableRuleID.Valid {
			inc.RuleID = &nullableRuleID.Int64
		}
		result = append(result, inc)
	}
	return result, nil
}

// enrichDockerIncident fills LinkHostID and ValueLabel for incidents whose
// host_id is a synthetic Docker identifier (docker:container: / docker:compose:).
func (db *DB) enrichDockerIncident(ctx context.Context, inc *models.AlertIncident) {
	if strings.HasPrefix(inc.HostID, "docker:container:") {
		uuid := strings.TrimPrefix(inc.HostID, "docker:container:")
		var name, state, hostID string
		if err := db.conn.QueryRowContext(ctx,
			`SELECT name, state, host_id FROM docker_containers WHERE id = $1`, uuid,
		).Scan(&name, &state, &hostID); err == nil {
			inc.LinkHostID = hostID
			inc.ValueLabel = state
		}
		return
	}
	if strings.HasPrefix(inc.HostID, "docker:compose:") {
		rest := strings.TrimPrefix(inc.HostID, "docker:compose:")
		if idx := strings.Index(rest, ":"); idx >= 0 {
			inc.LinkHostID = rest[:idx]
		}
	}
}
