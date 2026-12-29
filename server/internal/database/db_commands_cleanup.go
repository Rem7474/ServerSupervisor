// Package database — stalled-command cleanups. Commands left in pending /
// running state past their TTL (agent crash, restart, network outage, lost
// result…) are failed, and the linked audit logs + scheduled tasks are reconciled so the
// UI doesn't show forever-running rows.
package database

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"

	"github.com/lib/pq"
)

// closeFailedCommands reads the (audit_log_id, scheduled_task_id) rows returned
// by a cleanup, fails the linked audit logs and scheduled tasks, and returns how
// many commands were failed. A linked row that cannot be updated is only logged.
func (db *DB) closeFailedCommands(ctx context.Context, rows *sql.Rows, details string) (int, error) {
	defer func() { _ = rows.Close() }()

	var auditIDs []int64
	var taskIDs []string
	count := 0
	for rows.Next() {
		count++
		var auditLogID sql.NullInt64
		var scheduledTaskID sql.NullString
		if err := rows.Scan(&auditLogID, &scheduledTaskID); err == nil {
			if auditLogID.Valid {
				auditIDs = append(auditIDs, auditLogID.Int64)
			}
			if scheduledTaskID.Valid {
				taskIDs = append(taskIDs, scheduledTaskID.String)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(auditIDs) > 0 {
		if _, err := db.conn.ExecContext(ctx,
			`UPDATE audit_logs SET status = 'failed', details = $1 WHERE id = ANY($2)`,
			details, pq.Array(auditIDs)); err != nil {
			slog.WarnContext(ctx, "failed to update audit logs during cleanup", slog.Int("count", len(auditIDs)), slog.Any("err", err))
		}
	}
	if len(taskIDs) > 0 {
		if _, err := db.conn.ExecContext(ctx,
			`UPDATE scheduled_tasks SET last_run_status = 'failed', last_run_at = NOW() WHERE id = ANY($1)`,
			pq.Array(taskIDs)); err != nil {
			slog.WarnContext(ctx, "failed to update scheduled tasks during cleanup", slog.Int("count", len(taskIDs)), slog.Any("err", err))
		}
	}
	return count, nil
}

const (
	stalledCommandDetails = "Command timed out - agent may have crashed or restarted"
	overdueCommandDetails = "No result received within the maximum duration of this command"
)

// CleanupStalledCommands marks old pending/running commands as failed and closes linked audit logs
// and linked scheduled tasks.
func (db *DB) CleanupStalledCommands(ctx context.Context, timeoutMinutes int) error {
	rows, err := db.conn.QueryContext(ctx, `
		UPDATE remote_commands
		SET status = 'failed',
		    output = $2,
		    ended_at = NOW()
		WHERE status IN ('pending', 'running')
		  AND COALESCE(last_activity_at, started_at, created_at) < NOW() - INTERVAL '1 minute' * $1
		RETURNING audit_log_id, scheduled_task_id`,
		timeoutMinutes, stalledCommandDetails)
	if err != nil {
		return fmt.Errorf("failed to cleanup stalled commands: %w", err)
	}
	count, err := db.closeFailedCommands(ctx, rows, stalledCommandDetails)
	if count > 0 {
		slog.InfoContext(ctx, "Cleaned up stalled remote commands", slog.Int("count", count))
	}
	return err
}

// FailRunningCommandsOnAgentReconnect immediately fails all 'running' commands for a host.
// Called when an offline agent reconnects — any command still in 'running' state is from
// the previous crashed session and will never complete.
func (db *DB) FailRunningCommandsOnAgentReconnect(ctx context.Context, hostID string) error {
	const details = "Agent restarted — command was interrupted"
	rows, err := db.conn.QueryContext(ctx, `
		UPDATE remote_commands
		SET status = 'failed',
		    output = $2,
		    ended_at = NOW()
		WHERE host_id = $1 AND status = 'running'
		RETURNING audit_log_id, scheduled_task_id`,
		hostID, details)
	if err != nil {
		return fmt.Errorf("failed to fail running commands on reconnect: %w", err)
	}
	count, err := db.closeFailedCommands(ctx, rows, details)
	if count > 0 {
		slog.InfoContext(ctx, "Agent reconnect: failed interrupted running commands", slog.Int("count", count), slog.String("host", logSafeHostID(hostID)))
	}
	return err
}

// CleanupHostStalledCommands marks old pending/running commands for a specific host as failed.
func (db *DB) CleanupHostStalledCommands(ctx context.Context, hostID string, timeoutMinutes int) error {
	rows, err := db.conn.QueryContext(ctx, `
		UPDATE remote_commands
		SET status = 'failed',
		    output = $3,
		    ended_at = NOW()
		WHERE host_id = $1
		  AND status IN ('pending', 'running')
		  AND COALESCE(last_activity_at, started_at, created_at) < NOW() - INTERVAL '1 minute' * $2
		RETURNING audit_log_id, scheduled_task_id`,
		hostID, timeoutMinutes, stalledCommandDetails)
	if err != nil {
		return fmt.Errorf("failed to cleanup host stalled commands: %w", err)
	}
	count, err := db.closeFailedCommands(ctx, rows, stalledCommandDetails)
	if count > 0 {
		slog.InfoContext(ctx, "Cleaned up stalled commands for host", slog.Int("count", count), slog.String("host", logSafeHostID(hostID)))
	}
	return err
}

// FailOverdueCommands fails the running commands of a host that outlived what the
// agent allows them, however alive the agent is: its reports keep refreshing the
// activity of a command whose result was lost.
//
// The limits sit above the agent's own (45 minutes, 24 hours for a restic
// backup); an agent update takes a few minutes. The agent runs batches one after
// the other and some commands one at a time, so a command claimed earlier can
// hold a later one back: the later one is left alone while such a command is
// within its limit, and its own time counts from the moment that one ended.
func (db *DB) FailOverdueCommands(ctx context.Context, hostID string) error {
	rows, err := db.conn.QueryContext(ctx, `
		WITH running AS (
			SELECT id,
			       COALESCE(started_at, created_at) AS started,
			       CASE
			           WHEN module = 'agent' AND action = 'update' THEN INTERVAL '15 minutes'
			           WHEN module = 'restic' AND action = 'run_backup' THEN INTERVAL '25 hours'
			           ELSE INTERVAL '1 hour'
			       END AS max_age
			FROM remote_commands
			WHERE host_id = $1 AND status = 'running'
		),
		overdue AS (
			SELECT r.id
			FROM running r
			WHERE GREATEST(r.started, (
			          SELECT MAX(o.ended_at) FROM remote_commands o
			          WHERE o.host_id = $1 AND o.id <> r.id AND o.started_at <= r.started
			      )) < NOW() - r.max_age
			  AND NOT EXISTS (
			          SELECT 1 FROM running b
			          WHERE b.id <> r.id AND b.started <= r.started AND b.started >= NOW() - b.max_age
			      )
		)
		UPDATE remote_commands
		SET status = 'failed',
		    output = $2,
		    ended_at = NOW()
		WHERE id IN (SELECT id FROM overdue) AND status = 'running'
		RETURNING audit_log_id, scheduled_task_id`,
		hostID, overdueCommandDetails)
	if err != nil {
		return fmt.Errorf("failed to fail overdue commands: %w", err)
	}
	count, err := db.closeFailedCommands(ctx, rows, overdueCommandDetails)
	if count > 0 {
		slog.InfoContext(ctx, "Failed overdue commands for host", slog.Int("count", count), slog.String("host", logSafeHostID(hostID)))
	}
	return err
}

// logSafeHostID strips line breaks from an agent-provided id before it is logged.
func logSafeHostID(hostID string) string {
	return strings.ReplaceAll(strings.ReplaceAll(hostID, "\n", ""), "\r", "")
}
