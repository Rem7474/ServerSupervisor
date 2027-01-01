// Package uptime is the application/service layer for synthetic uptime probes.
// It owns the probe business logic (validation defaults, check-now orchestration)
// behind a Repository port, so the logic is unit-testable without a database and
// the HTTP handler is reduced to request/response translation.
package uptime

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/synthetic"
)

// Repository is the data-access port the service depends on. *database.DB
// satisfies it structurally; tests provide an in-memory fake.
type Repository interface {
	ListUptimeProbes(ctx context.Context) ([]models.UptimeProbe, error)
	GetUptimeProbe(ctx context.Context, id string) (*models.UptimeProbe, error)
	CreateUptimeProbe(ctx context.Context, p models.UptimeProbe) (*models.UptimeProbe, error)
	UpdateUptimeProbe(ctx context.Context, p models.UptimeProbe) error
	DeleteUptimeProbe(ctx context.Context, id string) error
	SyncNPMProxyHostUptimeFlag(ctx context.Context, probeID string, enabled bool) error
	GetUptimeProbeResults(ctx context.Context, probeID string, limit int) ([]models.UptimeProbeResult, error)
	GetUptimeStats(ctx context.Context, probeID string, windowHours int) (*models.UptimeStats, error)
	GetUptimeHistoryBuckets(ctx context.Context, probeID string, windowHours int, buckets int) ([]models.UptimeHistoryBucket, error)
	RecordUptimeProbeResult(ctx context.Context, r models.UptimeProbeResult) error
	GetUptimeDailyCounts(ctx context.Context, probeIDs []string, days int) ([]models.UptimeDailyCount, error)
	GetUptimeSlotCounts(ctx context.Context, probeIDs []string, since time.Time, slot time.Duration) ([]models.UptimeSlotCount, error)
	GetUptimeDownSince(ctx context.Context) (map[string]time.Time, error)
	ListUptimeDownPeriods(ctx context.Context, probeIDs []string, since time.Time, limit int) ([]models.UptimeDownPeriod, error)
}

// HistoryBucketCount is the fixed number of time slices returned by HistoryBuckets,
// regardless of the selected window — the availability bar / latency chart render
// at this resolution whether the window is 1h or 30j.
const HistoryBucketCount = 50

// ProbeRunner executes a probe once and returns its result. Injected so tests can
// avoid real network I/O; defaults to synthetic.RunOnce.
type ProbeRunner func(ctx context.Context, p models.UptimeProbe) models.UptimeProbeResult

// Service holds the uptime use-cases.
type Service struct {
	repo    Repository
	runOnce ProbeRunner
	now     func() time.Time

	boardMu sync.Mutex
	board   *models.UptimeBoard
}

// NewService wires the service with the production probe runner.
func NewService(repo Repository) *Service {
	return &Service{repo: repo, runOnce: synthetic.RunOnce, now: time.Now}
}

// probeFromRequest maps a create/update request onto a probe model, applying the
// server-side defaults (the business rules this layer owns).
func probeFromRequest(p models.UptimeProbeRequest) models.UptimeProbe {
	m := models.UptimeProbe{
		Name:              strings.TrimSpace(p.Name),
		Type:              p.Type,
		Target:            strings.TrimSpace(p.Target),
		IntervalSec:       p.IntervalSec,
		TimeoutSec:        p.TimeoutSec,
		ExpectedStatus:    p.ExpectedStatus,
		ExpectedBodyRegex: p.ExpectedBodyRegex,
		FollowRedirects:   true,
		VerifyTLS:         true,
		Enabled:           true,
	}
	if m.IntervalSec < 10 {
		m.IntervalSec = 60
	}
	if m.TimeoutSec <= 0 {
		m.TimeoutSec = 10
	}
	if m.Type == "http" && m.ExpectedStatus == 0 {
		m.ExpectedStatus = 200
	}
	if p.FollowRedirects != nil {
		m.FollowRedirects = *p.FollowRedirects
	}
	if p.VerifyTLS != nil {
		m.VerifyTLS = *p.VerifyTLS
	}
	if p.Enabled != nil {
		m.Enabled = *p.Enabled
	}
	// Zero means "unset": the repository applies DefaultSLOTarget on create
	// and keeps the stored objective on update.
	if p.SLOTarget != nil {
		m.SLOTarget = *p.SLOTarget
	}
	return m
}

// validateRequest checks the fields the database would otherwise reject with
// an opaque constraint error.
func validateRequest(p models.UptimeProbeRequest) error {
	if p.SLOTarget != nil {
		return ValidateSLOTarget(*p.SLOTarget)
	}
	return nil
}

// ListProbes returns all probes (never nil).
func (s *Service) ListProbes(ctx context.Context) ([]models.UptimeProbe, error) {
	probes, err := s.repo.ListUptimeProbes(ctx)
	if err != nil {
		return nil, err
	}
	if probes == nil {
		probes = []models.UptimeProbe{}
	}
	return probes, nil
}

// GetProbe returns a single probe by id, or apperr.NotFound when it is absent.
func (s *Service) GetProbe(ctx context.Context, id string) (*models.UptimeProbe, error) {
	p, err := s.repo.GetUptimeProbe(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperr.NotFound("probe not found")
	}
	if err != nil {
		return nil, err
	}
	return p, nil
}

// CreateProbe validates+defaults the request and persists a new probe.
func (s *Service) CreateProbe(ctx context.Context, req models.UptimeProbeRequest) (*models.UptimeProbe, error) {
	if err := validateRequest(req); err != nil {
		return nil, err
	}
	return s.repo.CreateUptimeProbe(ctx, probeFromRequest(req))
}

// UpdateProbe applies the request to the probe identified by id and returns the
// stored result.
func (s *Service) UpdateProbe(ctx context.Context, id string, req models.UptimeProbeRequest) (*models.UptimeProbe, error) {
	if err := validateRequest(req); err != nil {
		return nil, err
	}
	m := probeFromRequest(req)
	m.ID = id
	if err := s.repo.UpdateUptimeProbe(ctx, m); err != nil {
		return nil, err
	}
	if err := s.repo.SyncNPMProxyHostUptimeFlag(ctx, id, m.Enabled); err != nil {
		return nil, err
	}
	return s.repo.GetUptimeProbe(ctx, id)
}

// DeleteProbe removes a probe by id.
func (s *Service) DeleteProbe(ctx context.Context, id string) error {
	return s.repo.DeleteUptimeProbe(ctx, id)
}

// History returns recent result samples for a probe (never nil).
func (s *Service) History(ctx context.Context, id string, limit int) ([]models.UptimeProbeResult, error) {
	results, err := s.repo.GetUptimeProbeResults(ctx, id, limit)
	if err != nil {
		return nil, err
	}
	if results == nil {
		results = []models.UptimeProbeResult{}
	}
	return results, nil
}

// Stats returns aggregated uptime/latency over a window.
func (s *Service) Stats(ctx context.Context, id string, hours int) (*models.UptimeStats, error) {
	return s.repo.GetUptimeStats(ctx, id, hours)
}

// HistoryBuckets returns HistoryBucketCount time-bucketed aggregates over the
// given window (never nil), for the availability bar / latency chart.
func (s *Service) HistoryBuckets(ctx context.Context, id string, hours int) ([]models.UptimeHistoryBucket, error) {
	buckets, err := s.repo.GetUptimeHistoryBuckets(ctx, id, hours, HistoryBucketCount)
	if err != nil {
		return nil, err
	}
	if buckets == nil {
		buckets = []models.UptimeHistoryBucket{}
	}
	return buckets, nil
}

// CheckNow runs the probe immediately, records the result and returns it.
func (s *Service) CheckNow(ctx context.Context, id string) (*models.UptimeProbeResult, error) {
	probe, err := s.GetProbe(ctx, id)
	if err != nil {
		return nil, err
	}
	result := s.runOnce(ctx, *probe)
	if err := s.repo.RecordUptimeProbeResult(ctx, result); err != nil {
		return nil, err
	}
	return &result, nil
}
