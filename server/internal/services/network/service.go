// Package network is the application/service layer for the network topology view.
// The live snapshot is built by the networkview package (which needs the concrete
// *database.DB), so it is injected as a builder func to keep the service decoupled;
// the persisted topology config goes through a Repository port.
package network

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/events"
	"github.com/serversupervisor/server/internal/models"
)

// Repository is the data-access port for the persisted topology config.
// *database.DB satisfies it structurally.
type Repository interface {
	GetNetworkTopologyConfig(ctx context.Context) (*models.NetworkTopologyConfig, error)
	SaveNetworkTopologyConfig(ctx context.Context, cfg *models.NetworkTopologyConfig) error
	CreateAuditLog(ctx context.Context, username, action, hostID, ipAddress, details, status string) (int64, error)
}

// SnapshotBuilder builds the live network snapshot (wired to networkview.BuildSnapshot).
type SnapshotBuilder func(ctx context.Context) (*models.NetworkSnapshot, error)

// IPInventoryBuilder builds the live, non-persisted Proxmox/NPM IP inventory
// (wired to networkview.BuildIPInventory). Nil until SetIPInventoryBuilder is
// called, same post-construction-wiring idiom as dispatch.Dispatcher's
// AgentPusher — it needs *proxmox.Service and *npm.Service, both constructed
// after this service in router.go, so it can't be a constructor argument.
type IPInventoryBuilder func(ctx context.Context) (*models.NetworkIPInventory, error)

// Service holds the network use-cases.
type Service struct {
	repo             Repository
	build            SnapshotBuilder
	buildIPInventory IPInventoryBuilder
	bus              *events.Bus
}

func NewService(repo Repository, build SnapshotBuilder, bus *events.Bus) *Service {
	return &Service{repo: repo, build: build, bus: bus}
}

// SetIPInventoryBuilder wires the IP inventory builder after construction.
func (s *Service) SetIPInventoryBuilder(build IPInventoryBuilder) {
	s.buildIPInventory = build
}

// Snapshot returns the live network snapshot.
func (s *Service) Snapshot(ctx context.Context) (*models.NetworkSnapshot, error) {
	return s.build(ctx)
}

// IPInventory returns the live Proxmox/NPM IP inventory.
func (s *Service) IPInventory(ctx context.Context) (*models.NetworkIPInventory, error) {
	if s.buildIPInventory == nil {
		return nil, apperr.Internal(errors.New("IP inventory builder not configured"))
	}
	return s.buildIPInventory(ctx)
}

// TopologyConfig returns the persisted topology configuration.
func (s *Service) TopologyConfig(ctx context.Context) (*models.NetworkTopologyConfig, error) {
	return s.repo.GetNetworkTopologyConfig(ctx)
}

// SaveTopologyConfig persists the topology configuration, records an audit
// log entry for the acting user, then wakes the network view subscribers
// (nil-safe when no bus is wired). The map is one object: when cfg.UpdatedAt is
// set and someone else saved since, the save is refused instead of undoing theirs.
func (s *Service) SaveTopologyConfig(ctx context.Context, cfg *models.NetworkTopologyConfig, username, clientIP string) error {
	if err := normalizeConfig(cfg); err != nil {
		return err
	}
	err := s.repo.SaveNetworkTopologyConfig(ctx, cfg)
	if errors.Is(err, sql.ErrNoRows) {
		return apperr.Conflict("the network map was changed by someone else").I18n(apperr.CodeTopologyChanged, nil)
	}
	if err != nil {
		_, _ = s.repo.CreateAuditLog(ctx, username, "update_network_config", "", clientIP, "Network topology config update failed", "failed")
		return err
	}
	_, _ = s.repo.CreateAuditLog(ctx, username, "update_network_config", "", clientIP, "Network topology config updated", "success")
	s.bus.Publish(events.TopicNetwork)
	return nil
}

// normalizeConfig refuses JSON fields the map could not be read from again.
func normalizeConfig(cfg *models.NetworkTopologyConfig) error {
	for _, f := range []struct {
		value *string
		empty string
	}{
		{&cfg.HostOverrides, "[]"}, {&cfg.ManualServices, "[]"}, {&cfg.ServiceMap, "{}"}, {&cfg.NodePositions, "{}"},
	} {
		if *f.value == "" {
			*f.value = f.empty
		}
		if !json.Valid([]byte(*f.value)) || strings.TrimSpace(*f.value)[0] != f.empty[0] {
			return apperr.Validation("invalid network map").I18n(apperr.CodeInvalidInput, nil)
		}
	}
	return nil
}

// TopologySnapshot returns the live snapshot merged with the persisted config.
func (s *Service) TopologySnapshot(ctx context.Context) (*models.TopologySnapshot, error) {
	base, err := s.build(ctx)
	if err != nil {
		return nil, err
	}
	config, _ := s.repo.GetNetworkTopologyConfig(ctx)
	return &models.TopologySnapshot{
		Hosts:      base.Hosts,
		Containers: base.Containers,
		Config:     config,
		UpdatedAt:  time.Now(),
	}, nil
}
