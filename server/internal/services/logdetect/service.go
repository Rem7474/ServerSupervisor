// Package logdetect is the log-based detection domain: admin-managed LogsQL
// filters whose per-host match counts are refreshed on a schedule and read by
// alert rules through the metric "log_detection:<key>". Alerting itself stays
// in the alert engine — this package only produces the counts.
package logdetect

import (
	"context"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/logstore"
	"github.com/serversupervisor/server/internal/models"
)

// MetricPrefix is the alert metric namespace served by this package.
const MetricPrefix = "log_detection:"

// SilenceMetric is the alert metric giving, per host, the seconds since its
// last stored log line.
const SilenceMetric = "log_silence_seconds"

// activityWindow is how far back a stored line proves a host is shipping.
const activityWindow = 2 * time.Minute

var keyPattern = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)

// Repository is the data-access port. *database.DB satisfies it structurally.
type Repository interface {
	ListLogDetectionRules(ctx context.Context) ([]models.LogDetectionRule, error)
	GetLogDetectionRule(ctx context.Context, key string) (*models.LogDetectionRule, error)
	CreateLogDetectionRule(ctx context.Context, r models.LogDetectionRule) (bool, error)
	UpdateLogDetectionRule(ctx context.Context, r models.LogDetectionRule) (bool, error)
	DeleteLogDetectionRule(ctx context.Context, key string) (bool, error)
	ReplaceLogDetectionCounts(ctx context.Context, key string, counts map[string]int64) error
	TouchHostLogActivity(ctx context.Context, hostIDs []string) error
}

// Service holds the detection use-cases.
type Service struct {
	repo  Repository
	store logstore.Store
}

func NewService(repo Repository, store logstore.Store) *Service {
	return &Service{repo: repo, store: store}
}

// MetricKey returns the rule key an alert metric refers to.
func MetricKey(metric string) (string, bool) {
	key, ok := strings.CutPrefix(metric, MetricPrefix)
	return key, ok && keyPattern.MatchString(key)
}

func (s *Service) List(ctx context.Context) ([]models.LogDetectionRule, error) {
	return s.repo.ListLogDetectionRules(ctx)
}

func validate(r models.LogDetectionRule) error {
	if !keyPattern.MatchString(r.Key) || strings.TrimSpace(r.Name) == "" || strings.TrimSpace(r.Query) == "" ||
		len(r.Name) > 255 || r.WindowSeconds < 60 || r.WindowSeconds > 86400 {
		return apperr.Validation("invalid detection rule").I18n(apperr.CodeLogDetectionInvalid, nil)
	}
	return nil
}

func (s *Service) Create(ctx context.Context, r models.LogDetectionRule) (*models.LogDetectionRule, error) {
	if err := validate(r); err != nil {
		return nil, err
	}
	created, err := s.repo.CreateLogDetectionRule(ctx, r)
	if err != nil {
		return nil, err
	}
	if !created {
		return nil, apperr.Conflict("detection rule key already used").I18n(apperr.CodeLogDetectionKeyTaken, nil)
	}
	return s.repo.GetLogDetectionRule(ctx, r.Key)
}

// Update changes a rule's name, description, query, window and enabled flag.
func (s *Service) Update(ctx context.Context, r models.LogDetectionRule) (*models.LogDetectionRule, error) {
	if err := validate(r); err != nil {
		return nil, err
	}
	ok, err := s.repo.UpdateLogDetectionRule(ctx, r)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperr.NotFound("detection rule not found").I18n(apperr.CodeLogDetectionNotFound, nil)
	}
	return s.repo.GetLogDetectionRule(ctx, r.Key)
}

// Delete removes a custom rule; built-in rules can only be disabled.
func (s *Service) Delete(ctx context.Context, key string) error {
	r, err := s.repo.GetLogDetectionRule(ctx, key)
	if err != nil {
		return err
	}
	if r == nil {
		return apperr.NotFound("detection rule not found").I18n(apperr.CodeLogDetectionNotFound, nil)
	}
	if r.Builtin {
		return apperr.Conflict("built-in rule").I18n(apperr.CodeLogDetectionBuiltin, nil)
	}
	_, err = s.repo.DeleteLogDetectionRule(ctx, key)
	return err
}

// EvaluateAll refreshes the per-host counts of every enabled rule. A rule whose
// query fails keeps its previous counts, and the others are still evaluated.
func (s *Service) EvaluateAll(ctx context.Context) {
	s.refreshActivity(ctx)
	rules, err := s.repo.ListLogDetectionRules(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "log detection: list rules", slog.Any("err", err))
		return
	}
	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		qctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		counts, err := s.store.CountBy(qctx, r.Query, "host_id", time.Duration(r.WindowSeconds)*time.Second)
		cancel()
		if err != nil {
			slog.WarnContext(ctx, "log detection: count failed", slog.String("rule", r.Key), slog.Any("err", err))
			continue
		}
		if err := s.repo.ReplaceLogDetectionCounts(ctx, r.Key, counts); err != nil {
			slog.ErrorContext(ctx, "log detection: store counts", slog.String("rule", r.Key), slog.Any("err", err))
		}
	}
}

// refreshActivity stamps every host that has a line stored in the last couple
// of minutes, which is what the silence metric measures from.
func (s *Service) refreshActivity(ctx context.Context) {
	qctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	counts, err := s.store.CountBy(qctx, "*", "host_id", activityWindow)
	if err != nil {
		slog.WarnContext(ctx, "log detection: activity scan failed", slog.Any("err", err))
		return
	}
	hosts := make([]string, 0, len(counts))
	for h := range counts {
		hosts = append(hosts, h)
	}
	if err := s.repo.TouchHostLogActivity(ctx, hosts); err != nil {
		slog.ErrorContext(ctx, "log detection: store activity", slog.Any("err", err))
	}
}
