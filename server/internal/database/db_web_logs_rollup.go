package database

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// rollupFreshness is how far back the rollup job recomputes buckets on every
// run, and therefore how recent a bucket must be before reads fall back to the
// raw table: requests can be stored a little after their captured_at.
const rollupFreshness = 3 * time.Hour

// rollupRetention bounds web_log_hourly; the raw table keeps far less.
const rollupRetention = 400 * 24 * time.Hour

// RefreshWebLogHourly recomputes the hourly buckets that may still change
// (the last rollupFreshness) and, on a first run or after a gap, every bucket
// the raw table holds that the rollup lacks. Buckets are replaced, never
// summed, so running it again is harmless. It returns the number of rows
// written.
func (db *DB) RefreshWebLogHourly(ctx context.Context, now time.Time) (int64, error) {
	from := now.Add(-rollupFreshness).Truncate(time.Hour)

	var last sql.NullTime
	if err := db.conn.QueryRowContext(ctx, `SELECT MAX(bucket) FROM web_log_hourly`).Scan(&last); err != nil {
		return 0, err
	}
	if last.Valid && last.Time.Add(time.Hour).Before(from) {
		from = last.Time.Add(time.Hour)
	} else if !last.Valid {
		var first sql.NullTime
		if err := db.conn.QueryRowContext(ctx, `SELECT MIN(captured_at) FROM web_log_requests`).Scan(&first); err != nil {
			return 0, err
		}
		if !first.Valid {
			return 0, nil
		}
		from = first.Time.Truncate(time.Hour)
	}

	var written int64
	// One day at a time so a first backfill never holds a huge transaction.
	for start := from; start.Before(now); start = start.Add(24 * time.Hour) {
		end := start.Add(24 * time.Hour)
		n, err := db.refreshWebLogHourlyRange(ctx, start, end)
		if err != nil {
			return written, err
		}
		written += n
	}
	return written, nil
}

func (db *DB) refreshWebLogHourlyRange(ctx context.Context, start, end time.Time) (int64, error) {
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM web_log_hourly WHERE bucket >= $1 AND bucket < $2`, start, end); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO web_log_hourly
		(bucket, host_id, source, requests, bytes, status_2xx, status_3xx, status_4xx, status_5xx, suspicious, blocked)
		SELECT date_trunc('hour', captured_at), host_id, source, COUNT(*), COALESCE(SUM(bytes),0),
			COUNT(*) FILTER (WHERE status BETWEEN 200 AND 299),
			COUNT(*) FILTER (WHERE status BETWEEN 300 AND 399),
			COUNT(*) FILTER (WHERE status BETWEEN 400 AND 499),
			COUNT(*) FILTER (WHERE status >= 500),
			COUNT(*) FILTER (WHERE suspicious = TRUE),
			COUNT(*) FILTER (WHERE blocked = TRUE)
		FROM web_log_requests
		WHERE captured_at >= $1 AND captured_at < $2
		GROUP BY 1, host_id, source`, start, end)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return n, nil
}

// CleanOldWebLogHourly drops rollup buckets past their retention.
func (db *DB) CleanOldWebLogHourly(ctx context.Context, now time.Time) (int64, error) {
	res, err := db.conn.ExecContext(ctx, `DELETE FROM web_log_hourly WHERE bucket < $1`, now.Add(-rollupRetention))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// hourlyTimeseriesFromRollup reads whole hours [from, to) from the rollup.
func (db *DB) hourlyTimeseriesFromRollup(ctx context.Context, from, to time.Time, hostID, source string) ([]map[string]any, error) {
	args := []any{from, to}
	where := "bucket >= $1 AND bucket < $2"
	if hostID != "" {
		args = append(args, hostID)
		where += " AND host_id = $3"
	}
	if source != "" {
		args = append(args, source)
		where += fmt.Sprintf(" AND source = $%d", len(args))
	}
	rows, err := db.conn.QueryContext(ctx, `SELECT bucket, SUM(requests), SUM(suspicious),
		SUM(status_2xx), SUM(status_3xx), SUM(status_4xx), SUM(status_5xx)
		FROM web_log_hourly WHERE `+where+` GROUP BY bucket ORDER BY bucket`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var ts time.Time
		var total, bot, s2, s3, s4, s5 int64
		if err := rows.Scan(&ts, &total, &bot, &s2, &s3, &s4, &s5); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"timestamp": ts, "total": total, "bot": bot, "human": total - bot,
			"status_2xx": s2, "status_3xx": s3, "status_4xx": s4, "status_5xx": s5,
		})
	}
	return out, rows.Err()
}

// rollupStart returns the oldest bucket of the rollup.
func (db *DB) rollupStart(ctx context.Context) (time.Time, bool, error) {
	var first sql.NullTime
	if err := db.conn.QueryRowContext(ctx, `SELECT MIN(bucket) FROM web_log_hourly`).Scan(&first); err != nil {
		return time.Time{}, false, err
	}
	return first.Time, first.Valid, nil
}
