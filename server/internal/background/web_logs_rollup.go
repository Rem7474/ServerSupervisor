package background

import (
	"context"
	"log/slog"
	"time"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/poller"
)

const webLogsRollupInterval = 5 * time.Minute

// NewWebLogsRollupJob keeps the hourly web-log rollup current and drops
// buckets past its retention.
func NewWebLogsRollupJob(db *database.DB) Job {
	return Job{
		Name: "web-logs-rollup",
		Run: func(ctx context.Context) {
			poller.Every(ctx, webLogsRollupInterval, true, "web-logs-rollup", func(ctx context.Context) {
				now := time.Now()
				if _, err := db.RefreshWebLogHourly(ctx, now); err != nil {
					slog.ErrorContext(ctx, "web logs rollup failed", slog.String("job", "web-logs-rollup"), slog.Any("err", err))
					return
				}
				if _, err := db.CleanOldWebLogHourly(ctx, now); err != nil {
					slog.ErrorContext(ctx, "web logs rollup cleanup failed", slog.String("job", "web-logs-rollup"), slog.Any("err", err))
				}
			})
		},
	}
}
