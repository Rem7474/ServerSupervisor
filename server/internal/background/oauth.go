package background

import (
	"context"
	"log/slog"
	"time"

	"github.com/serversupervisor/server/internal/poller"
)

// OAuthMaintainer reports the authorizations about to end and deletes old rows.
type OAuthMaintainer interface {
	Maintain(ctx context.Context) error
}

// NewOAuthMaintenanceJob runs the maintenance of Claude's accesses, hourly.
func NewOAuthMaintenanceJob(m OAuthMaintainer) Job {
	return Job{
		Name: "oauth-maintenance",
		Run: func(ctx context.Context) {
			poller.Every(ctx, time.Hour, true, "oauth-maintenance", func(ctx context.Context) {
				if err := m.Maintain(ctx); err != nil {
					slog.ErrorContext(ctx, "oauth maintenance failed", slog.Any("err", err))
				}
			})
		},
	}
}
