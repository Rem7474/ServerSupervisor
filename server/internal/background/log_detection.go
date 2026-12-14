package background

import (
	"context"
	"time"

	"github.com/serversupervisor/server/internal/poller"
	"github.com/serversupervisor/server/internal/services/logdetect"
)

const logDetectionInterval = 60 * time.Second

// NewLogDetectionJob refreshes the per-host match counts of the log detection
// rules every minute, ahead of the alert engine reading them.
func NewLogDetectionJob(svc *logdetect.Service) Job {
	return Job{
		Name: "log-detection",
		Run: func(ctx context.Context) {
			poller.Every(ctx, logDetectionInterval, true, "log-detection", svc.EvaluateAll)
		},
	}
}
