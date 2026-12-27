package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/serversupervisor/server/internal/models"
)

// UpsertAptRepositoryHealth stores what a host reports about its repositories,
// and says whether that differs from what was stored.
func (db *DB) UpsertAptRepositoryHealth(ctx context.Context, hostID string, problems []models.AptRepositoryProblem) (bool, error) {
	if problems == nil {
		problems = []models.AptRepositoryProblem{}
	}
	raw, err := json.Marshal(problems)
	if err != nil {
		return false, err
	}
	res, err := db.conn.ExecContext(ctx,
		`INSERT INTO apt_repository_health (host_id, problems, updated_at)
		 VALUES ($1, CAST($2 AS JSONB), NOW())
		 ON CONFLICT (host_id) DO UPDATE SET problems = EXCLUDED.problems, updated_at = NOW()
		 WHERE apt_repository_health.problems IS DISTINCT FROM EXCLUDED.problems`,
		hostID, string(raw))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// GetAptRepositoryHealth returns nil when the host never reported it.
func (db *DB) GetAptRepositoryHealth(ctx context.Context, hostID string) (*models.AptRepositoryReport, error) {
	var raw []byte
	err := db.conn.QueryRowContext(ctx,
		`SELECT problems FROM apt_repository_health WHERE host_id = $1`, hostID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return decodeAptRepositories(raw)
}

// GetAptRepositoryHealthAll returns the reading of every host that reports it.
func (db *DB) GetAptRepositoryHealthAll(ctx context.Context) (map[string]*models.AptRepositoryReport, error) {
	rows, err := db.conn.QueryContext(ctx, `SELECT host_id, problems FROM apt_repository_health`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	res := map[string]*models.AptRepositoryReport{}
	for rows.Next() {
		var hostID string
		var raw []byte
		if err := rows.Scan(&hostID, &raw); err != nil {
			return nil, err
		}
		report, err := decodeAptRepositories(raw)
		if err != nil {
			return nil, err
		}
		res[hostID] = report
	}
	return res, rows.Err()
}

func decodeAptRepositories(raw []byte) (*models.AptRepositoryReport, error) {
	report := &models.AptRepositoryReport{Problems: []models.AptRepositoryProblem{}}
	if err := json.Unmarshal(raw, &report.Problems); err != nil {
		return nil, err
	}
	return report, nil
}
