// Package exposure is the application layer for the network-exposure posture:
// it ingests the agent's passive Report.Exposure, derives findings from a
// catalog of rules (rules.go), keeps them resolved/acknowledged over time and
// serves them to the UI and the alert engine. The agent only reports facts;
// what counts as risky is decided here.
package exposure

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/events"
	"github.com/serversupervisor/server/internal/models"
)

// Repository is the data-access port. *database.DB satisfies it structurally.
type Repository interface {
	ReplaceHostListeners(ctx context.Context, hostID string, listeners []models.HostListener) error
	ListHostListeners(ctx context.Context, hostID string) ([]models.HostListener, error)
	UpsertHostExposureState(ctx context.Context, hostID string, r *models.ExposureReport) error
	GetHostExposureState(ctx context.Context, hostID string) (*models.HostExposureSurface, error)
	SyncExposureFindings(ctx context.Context, hostID string, active []database.ExposureFindingInput) (bool, error)
	ListOpenExposureSubjects(ctx context.Context, hostID, ruleKey string) ([]string, error)
	ListExposureFindings(ctx context.Context, f models.ExposureFindingFilter) ([]models.ExposureFinding, error)
	GetExposureFinding(ctx context.Context, id int64) (*models.ExposureFinding, error)
	SetExposureFindingAck(ctx context.Context, id int64, by, reason string) error
	GetDockerContainers(ctx context.Context, hostID string) ([]models.DockerContainer, error)
	CreateAuditLog(ctx context.Context, username, action, hostID, ipAddress, details, status string) (int64, error)
}

// Service holds the exposure use-cases.
type Service struct {
	repo     Repository
	bus      *events.Bus
	firewall FirewallResolver // optional; nil = Proxmox firewall not consulted
	// dockerMinMajor is read at each report so a settings change applies
	// without restart; nil = docker_engine_eol disabled.
	dockerMinMajor func() int
}

// SetDockerMinMajor wires the configured docker_engine_eol threshold.
func (s *Service) SetDockerMinMajor(fn func() int) { s.dockerMinMajor = fn }

// SetFirewallResolver wires the optional Proxmox-firewall lookup used to qualify
// listener findings (same post-construction pattern as the agent pusher).
func (s *Service) SetFirewallResolver(r FirewallResolver) { s.firewall = r }

func NewService(repo Repository, bus *events.Bus) *Service {
	return &Service{repo: repo, bus: bus}
}

// Ingest stores one host's report and re-derives its findings. Called from the
// agent report path; a failure is logged by the caller and never fails the report.
func (s *Service) Ingest(ctx context.Context, hostID string, report *models.ExposureReport) error {
	if report == nil {
		return nil
	}
	state, err := s.repo.GetHostExposureState(ctx, hostID)
	if err != nil {
		return fmt.Errorf("read exposure state: %w", err)
	}
	previous, err := s.repo.ListHostListeners(ctx, hostID)
	if err != nil {
		return fmt.Errorf("read listeners: %w", err)
	}
	openNew, err := s.repo.ListOpenExposureSubjects(ctx, hostID, RuleNewListener)
	if err != nil {
		return fmt.Errorf("read open new_listener findings: %w", err)
	}

	var published []PublishedPort
	if containers, err := s.repo.GetDockerContainers(ctx, hostID); err == nil {
		for _, c := range containers {
			if strings.EqualFold(c.State, "running") {
				published = append(published, ParsePublishedPorts(c.Ports, c.Name)...)
			}
		}
	}

	minMajor := 0
	if s.dockerMinMajor != nil {
		minMajor = s.dockerMinMajor()
	}
	findings := Evaluate(EvalInput{
		Report: report, Published: published,
		Previous: previous, HadState: state != nil, OpenNewListener: openNew,
		DockerMinMajor: minMajor,
	})

	if s.firewall != nil {
		applyFirewall(s.firewall.ForHost(ctx, hostID), findings)
	}

	if err := s.repo.ReplaceHostListeners(ctx, hostID, report.Listeners); err != nil {
		return fmt.Errorf("store listeners: %w", err)
	}
	if err := s.repo.UpsertHostExposureState(ctx, hostID, report); err != nil {
		return fmt.Errorf("store exposure state: %w", err)
	}
	changed, err := s.repo.SyncExposureFindings(ctx, hostID, findings)
	if err != nil {
		return fmt.Errorf("sync findings: %w", err)
	}
	if changed {
		s.bus.Publish(events.TopicExposure)
		s.bus.Publish(events.HostTopic(hostID))
	}
	return nil
}

// Surface returns the host's listeners and last non-listener state (never nil).
func (s *Service) Surface(ctx context.Context, hostID string) (*models.HostExposureSurface, error) {
	listeners, err := s.repo.ListHostListeners(ctx, hostID)
	if err != nil {
		return nil, err
	}
	surface, err := s.repo.GetHostExposureState(ctx, hostID)
	if err != nil {
		return nil, err
	}
	if surface == nil {
		surface = &models.HostExposureSurface{}
	}
	surface.Listeners = listeners
	return surface, nil
}

// ListFindings returns findings matching the filter (never nil). Status
// defaults to open; an unknown status or severity is a validation error.
func (s *Service) ListFindings(ctx context.Context, f models.ExposureFindingFilter) ([]models.ExposureFinding, error) {
	switch f.Status {
	case "", "open", "resolved", "all":
	default:
		return nil, apperr.Validation("status must be open, resolved or all")
	}
	switch f.Severity {
	case "", models.ExposureSeverityCritical, models.ExposureSeverityHigh, models.ExposureSeverityMedium, models.ExposureSeverityLow:
	default:
		return nil, apperr.Validation("invalid severity")
	}
	return s.repo.ListExposureFindings(ctx, f)
}

// Summary counts open, unacknowledged findings by severity over the given
// hosts (nil = all hosts).
func (s *Service) Summary(ctx context.Context, hostIDs []string) (models.ExposureSummary, error) {
	var sum models.ExposureSummary
	findings, err := s.repo.ListExposureFindings(ctx, models.ExposureFindingFilter{HostIDs: hostIDs, Status: "open"})
	if err != nil {
		return sum, err
	}
	for _, f := range findings {
		if f.AcknowledgedAt != nil {
			continue
		}
		switch f.Severity {
		case models.ExposureSeverityCritical:
			sum.Critical++
		case models.ExposureSeverityHigh:
			sum.High++
		case models.ExposureSeverityMedium:
			sum.Medium++
		default:
			sum.Low++
		}
	}
	return sum, nil
}

// GetFinding returns a finding or apperr.NotFound.
func (s *Service) GetFinding(ctx context.Context, id int64) (*models.ExposureFinding, error) {
	f, err := s.repo.GetExposureFinding(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperr.NotFound("exposure finding not found").I18n(apperr.CodeExposureFindingNotFound, nil)
	}
	return f, err
}

// Acknowledge silences alerting for an open finding. The reason is mandatory:
// an acknowledgement is a decision ("Proxmox must listen on 8006"), not a mute.
func (s *Service) Acknowledge(ctx context.Context, id int64, username, clientIP, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return apperr.Validation("a reason is required").I18n(apperr.CodeExposureAckReasonMissing, nil)
	}
	f, err := s.GetFinding(ctx, id)
	if err != nil {
		return err
	}
	if err := s.repo.SetExposureFindingAck(ctx, id, username, reason); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apperr.NotFound("exposure finding not found").I18n(apperr.CodeExposureFindingNotFound, nil)
		}
		return err
	}
	s.audit(ctx, username, "exposure_ack", f, clientIP, fmt.Sprintf("rule=%s subject=%q reason=%q", f.RuleKey, f.Subject, reason))
	s.bus.Publish(events.TopicExposure)
	s.bus.Publish(events.HostTopic(f.HostID))
	return nil
}

// Unacknowledge re-arms alerting for an acknowledged, still-open finding.
func (s *Service) Unacknowledge(ctx context.Context, id int64, username, clientIP string) error {
	f, err := s.GetFinding(ctx, id)
	if err != nil {
		return err
	}
	if err := s.repo.SetExposureFindingAck(ctx, id, "", ""); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apperr.NotFound("exposure finding not found").I18n(apperr.CodeExposureFindingNotFound, nil)
		}
		return err
	}
	s.audit(ctx, username, "exposure_unack", f, clientIP, fmt.Sprintf("rule=%s subject=%q", f.RuleKey, f.Subject))
	s.bus.Publish(events.TopicExposure)
	s.bus.Publish(events.HostTopic(f.HostID))
	return nil
}

func (s *Service) audit(ctx context.Context, username, action string, f *models.ExposureFinding, clientIP, details string) {
	if _, err := s.repo.CreateAuditLog(ctx, username, action, f.HostID, clientIP, details, "success"); err != nil {
		slog.WarnContext(ctx, "exposure: audit log failed", slog.String("action", action), slog.Any("error", err))
	}
}
