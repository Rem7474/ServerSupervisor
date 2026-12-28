package database

import (
	"context"

	"github.com/lib/pq"
	"github.com/serversupervisor/server/internal/models"
)

// GetReportedFeatures sets Docker, WebLogs and Exposure, from the data hostIDs
// have sent (nil = every host).
func (db *DB) GetReportedFeatures(ctx context.Context, hostIDs []string) (models.Features, error) {
	var d models.Features
	err := db.conn.QueryRowContext(ctx, `
		SELECT
			EXISTS (SELECT 1 FROM docker_containers   WHERE $1::text[] IS NULL OR host_id = ANY($1)),
			EXISTS (SELECT 1 FROM web_log_snapshots   WHERE $1::text[] IS NULL OR host_id = ANY($1)),
			EXISTS (SELECT 1 FROM host_exposure_state WHERE $1::text[] IS NULL OR host_id = ANY($1))
	`, pq.Array(hostIDs)).Scan(&d.Docker, &d.WebLogs, &d.Exposure)
	return d, err
}
