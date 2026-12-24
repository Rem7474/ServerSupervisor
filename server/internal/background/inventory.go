package background

import (
	"context"
	"log/slog"
	"time"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/poller"
	inventorysvc "github.com/serversupervisor/server/internal/services/inventory"
)

// NewInventoryRetentionJob drops version changes past their retention, daily.
func NewInventoryRetentionJob(db *database.DB) Job {
	return Job{
		Name: "inventory-retention",
		Run: func(ctx context.Context) {
			poller.Every(ctx, 24*time.Hour, true, "inventory-retention", func(ctx context.Context) {
				deleted, err := db.CleanOldInventoryChanges(ctx, time.Now().Add(-inventorysvc.ChangeRetention))
				if err != nil {
					slog.ErrorContext(ctx, "inventory retention failed", slog.Any("err", err))
				} else if deleted > 0 {
					slog.InfoContext(ctx, "inventory retention done", slog.Int64("deleted", deleted))
				}
			})
		},
	}
}
