package background

import (
	"context"
	"time"

	"github.com/serversupervisor/server/internal/alerts"
	"github.com/serversupervisor/server/internal/config"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/dispatch"
	"github.com/serversupervisor/server/internal/events"
	"github.com/serversupervisor/server/internal/services/push"
)

// NewAlertEvalJob evaluates all alert rules against current host metrics every 60 seconds,
// and at once when a UPS changes state: a power cut may not last a minute.
// pusher receives real-time browser push events on alert fire; pass nil to disable.
func NewAlertEvalJob(db *database.DB, cfg *config.Config, dispatcher *dispatch.Dispatcher, pusher alerts.NotificationPusher, pushSvc *push.Service, bus *events.Bus) Job {
	return Job{
		Name: "alert-eval",
		Run: func(ctx context.Context) {
			holds := alerts.NewHoldTracker()
			// Evaluate immediately on startup so stale open incidents are
			// resolved without waiting for the first 60-second tick.
			alerts.EvaluateAlerts(ctx, db, cfg, dispatcher, pusher, pushSvc, holds)

			ticker := time.NewTicker(60 * time.Second)
			defer ticker.Stop()
			upsChanged, unsubscribe := bus.Subscribe(events.TopicUPSEvent)
			defer unsubscribe()
			for {
				select {
				case <-ticker.C:
					alerts.EvaluateAlerts(ctx, db, cfg, dispatcher, pusher, pushSvc, holds)
				case <-upsChanged:
					alerts.EvaluateAlerts(ctx, db, cfg, dispatcher, pusher, pushSvc, holds)
				case <-ctx.Done():
					return
				}
			}
		},
	}
}
