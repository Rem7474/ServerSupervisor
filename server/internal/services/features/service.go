// Package features derives, from what is configured and what the agents report,
// which sections of the interface have something to show. There is no switch to
// keep in step: adding a connection or enabling a collector is enough.
package features

import (
	"context"

	"github.com/serversupervisor/server/internal/hostscope"
	"github.com/serversupervisor/server/internal/models"
)

// Repository is the persistence port, satisfied by *database.DB.
type Repository interface {
	GetAllHosts(ctx context.Context) ([]models.Host, error)
	ListProxmoxConnections(ctx context.Context) ([]models.ProxmoxConnection, error)
	ListNPMConnections(ctx context.Context) ([]models.NPMConnection, error)
	ListUPSConnections(ctx context.Context) ([]models.UPSConnection, error)
}

// Service answers which sections are in use.
type Service struct {
	repo        Repository
	logsEnabled bool
}

// NewService builds the service; logsEnabled is the deployment's LOGS_ENABLED.
func NewService(repo Repository, logsEnabled bool) *Service {
	return &Service{repo: repo, logsEnabled: logsEnabled}
}

// Get reports the sections in use for an account seeing the hosts of scope.
func (s *Service) Get(ctx context.Context, scope hostscope.Scope) (models.Features, error) {
	out := models.Features{Logs: s.logsEnabled}

	proxmox, err := s.repo.ListProxmoxConnections(ctx)
	if err != nil {
		return models.Features{}, err
	}
	npm, err := s.repo.ListNPMConnections(ctx)
	if err != nil {
		return models.Features{}, err
	}
	ups, err := s.repo.ListUPSConnections(ctx)
	if err != nil {
		return models.Features{}, err
	}
	out.Proxmox, out.NPM, out.UPS = len(proxmox) > 0, len(npm) > 0, len(ups) > 0

	hosts, err := s.repo.GetAllHosts(ctx)
	if err != nil {
		return models.Features{}, err
	}
	for _, h := range scope.Hosts(hosts) {
		// An agent that reports without listing its collectors may collect
		// anything; a host that never reported brings nothing yet.
		unlisted := len(h.Collectors) == 0 && h.AgentVersion != ""
		out.Docker = out.Docker || unlisted || h.Collectors["docker"]
		out.APT = out.APT || unlisted || h.Collectors["apt"]
		out.WebLogs = out.WebLogs || unlisted || h.Collectors["web_logs"]
		out.Exposure = out.Exposure || unlisted || h.Collectors["exposure"]
	}
	return out, nil
}
