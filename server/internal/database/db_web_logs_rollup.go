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

	// Resume where the least advanced of the two rollups stops.
	var last sql.NullTime
	if err := db.conn.QueryRowContext(ctx, `SELECT CASE
		WHEN EXISTS (SELECT 1 FROM web_log_domain_hourly)
		THEN LEAST((SELECT MAX(bucket) FROM web_log_hourly), (SELECT MAX(bucket) FROM web_log_domain_hourly))
		END`).Scan(&last); err != nil {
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
	if _, err := tx.ExecContext(ctx, `DELETE FROM web_log_domain_hourly WHERE bucket >= $1 AND bucket < $2`, start, end); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO web_log_domain_hourly
		(bucket, host_id, source, domain, method, requests, bytes, status_4xx, status_5xx)
		SELECT date_trunc('hour', captured_at), host_id, source, COALESCE(NULLIF(domain,''), '(unknown)'), method,
			COUNT(*), COALESCE(SUM(bytes),0),
			COUNT(*) FILTER (WHERE status BETWEEN 400 AND 499),
			COUNT(*) FILTER (WHERE status >= 500)
		FROM web_log_requests
		WHERE captured_at >= $1 AND captured_at < $2
		GROUP BY 1, 2, 3, 4, 5`, start, end); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return n, nil
}

// CleanOldWebLogHourly drops rollup buckets past their retention, and those of
// deleted hosts: their raw rows went with the host.
func (db *DB) CleanOldWebLogHourly(ctx context.Context, now time.Time) (int64, error) {
	var removed int64
	for _, table := range []string{"web_log_hourly", "web_log_domain_hourly"} {
		res, err := db.conn.ExecContext(ctx, `DELETE FROM `+table+` r WHERE bucket < $1
			OR NOT EXISTS (SELECT 1 FROM hosts h WHERE h.id = r.host_id)`, now.Add(-rollupRetention))
		if err != nil {
			return removed, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return removed, err
		}
		removed += n
	}
	return removed, nil
}

// rollupWhere filters web_log_hourly on whole hours, host and source.
func rollupWhere(from, to time.Time, hostID, source string) (string, []any) {
	args := []any{from, to}
	where := "bucket >= $1 AND bucket < $2"
	if hostID != "" {
		args = append(args, hostID)
		where += fmt.Sprintf(" AND host_id = $%d", len(args))
	}
	if source != "" {
		args = append(args, source)
		where += fmt.Sprintf(" AND source = $%d", len(args))
	}
	return where, args
}

// hourlyTimeseriesFromRollup reads whole hours [from, to) from the rollup.
func (db *DB) hourlyTimeseriesFromRollup(ctx context.Context, from, to time.Time, hostID, source string) ([]map[string]any, error) {
	where, args := rollupWhere(from, to, hostID, source)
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

// Rollup tables of web traffic.
const (
	hourlyRollup = "web_log_hourly"
	domainRollup = "web_log_domain_hourly"
)

// settledHours returns the whole hours [from, to) of the window that the rollup
// table can answer: within what it holds (a first backfill fills it oldest
// first) and past the hours the job may still rewrite. ok is false when there
// is none.
func (db *DB) settledHours(ctx context.Context, table string, since, until, now time.Time) (from, to time.Time, ok bool, err error) {
	var first, last sql.NullTime
	if err := db.conn.QueryRowContext(ctx, `SELECT MIN(bucket), MAX(bucket) FROM `+table).Scan(&first, &last); err != nil {
		return from, to, false, err
	}
	if !first.Valid {
		return from, to, false, nil
	}
	from = since.Truncate(time.Hour)
	if from.Before(since) {
		from = from.Add(time.Hour)
	}
	if from.Before(first.Time) {
		from = first.Time
	}
	to = now.Add(-rollupFreshness).Truncate(time.Hour)
	if !until.IsZero() && until.Truncate(time.Hour).Before(to) {
		to = until.Truncate(time.Hour)
	}
	if end := last.Time.Add(time.Hour); end.Before(to) {
		to = end
	}
	return from, to, from.Before(to), nil
}

// splitQuery describes a window read partly from a rollup table (the hours
// [from, to)) and partly from the raw rows around them.
type splitQuery struct {
	rollupWhere, rawWhere string
	args                  []any
}

// splitWindow builds the two filters over one argument list. Without a settled
// hour the rollup filter matches nothing and the raw one covers the window.
func (db *DB) splitWindow(ctx context.Context, table string, since, until time.Time, hostID, source string, now time.Time) (splitQuery, error) {
	rawWhere, args := buildWebLogsWhere(since, until, hostID, source)
	from, to, ok, err := db.settledHours(ctx, table, since, until, now)
	if err != nil || !ok {
		return splitQuery{rollupWhere: "FALSE", rawWhere: rawWhere, args: args}, err
	}
	args = append(args, from, to)
	f, t := len(args)-1, len(args)
	rollup := fmt.Sprintf("bucket >= $%d AND bucket < $%d", f, t)
	if hostID != "" {
		args = append(args, hostID)
		rollup += fmt.Sprintf(" AND host_id = $%d", len(args))
	}
	if source != "" {
		args = append(args, source)
		rollup += fmt.Sprintf(" AND source = $%d", len(args))
	}
	rawWhere += fmt.Sprintf(" AND (captured_at < $%d OR captured_at >= $%d)", f, t)
	return splitQuery{rollupWhere: rollup, rawWhere: rawWhere, args: args}, nil
}

// trafficTotals are the additive figures of a window of web traffic.
type trafficTotals struct {
	requests, bytes, status2xx, status3xx, status4xx, status5xx, blocked int64
}

func (t *trafficTotals) add(o trafficTotals) {
	t.requests += o.requests
	t.bytes += o.bytes
	t.status2xx += o.status2xx
	t.status3xx += o.status3xx
	t.status4xx += o.status4xx
	t.status5xx += o.status5xx
	t.blocked += o.blocked
}

func (db *DB) rawTotals(ctx context.Context, since, until time.Time, hostID, source string) (trafficTotals, error) {
	var t trafficTotals
	where, args := buildWebLogsWhere(since, until, hostID, source)
	err := db.conn.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(bytes),0),
		COUNT(*) FILTER (WHERE status BETWEEN 200 AND 299),
		COUNT(*) FILTER (WHERE status BETWEEN 300 AND 399),
		COUNT(*) FILTER (WHERE status BETWEEN 400 AND 499),
		COUNT(*) FILTER (WHERE status >= 500),
		COUNT(*) FILTER (WHERE blocked = TRUE)
		FROM web_log_requests WHERE `+where, args...).
		Scan(&t.requests, &t.bytes, &t.status2xx, &t.status3xx, &t.status4xx, &t.status5xx, &t.blocked)
	return t, err
}

func (db *DB) rollupTotals(ctx context.Context, from, to time.Time, hostID, source string) (trafficTotals, error) {
	var t trafficTotals
	where, args := rollupWhere(from, to, hostID, source)
	err := db.conn.QueryRowContext(ctx, `SELECT COALESCE(SUM(requests),0), COALESCE(SUM(bytes),0),
		COALESCE(SUM(status_2xx),0), COALESCE(SUM(status_3xx),0), COALESCE(SUM(status_4xx),0),
		COALESCE(SUM(status_5xx),0), COALESCE(SUM(blocked),0)
		FROM web_log_hourly WHERE `+where, args...).
		Scan(&t.requests, &t.bytes, &t.status2xx, &t.status3xx, &t.status4xx, &t.status5xx, &t.blocked)
	return t, err
}

// trafficTotals sums a window, from the rollup for its settled hours and from
// the raw table for the partial and recent ones.
func (db *DB) trafficTotals(ctx context.Context, since, until time.Time, hostID, source string, now time.Time) (trafficTotals, error) {
	from, to, ok, err := db.settledHours(ctx, hourlyRollup, since, until, now)
	if err != nil {
		return trafficTotals{}, err
	}
	if !ok {
		return db.rawTotals(ctx, since, until, hostID, source)
	}
	total, err := db.rollupTotals(ctx, from, to, hostID, source)
	if err != nil {
		return total, err
	}
	head, err := db.rawTotals(ctx, since, from, hostID, source)
	if err != nil {
		return total, err
	}
	tail, err := db.rawTotals(ctx, to, until, hostID, source)
	if err != nil {
		return total, err
	}
	total.add(head)
	total.add(tail)
	return total, nil
}
