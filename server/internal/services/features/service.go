// Package features derives, from what is configured and what the agents have
// reported, which sections of the interface have something to show. There is no
// switch to keep in step: adding a connection or reporting data is enough.
package features

import (
	"context"

	"github.com/serversupervisor/server/internal/hostscope"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/services/oauth"
)

// Repository is the persistence port, satisfied by *database.DB.
type Repository interface {
	GetAllHosts(ctx context.Context) ([]models.Host, error)
	ListProxmoxConnections(ctx context.Context) ([]models.ProxmoxConnection, error)
	ListNPMConnections(ctx context.Context) ([]models.NPMConnection, error)
	ListUPSConnections(ctx context.Context) ([]models.UPSConnection, error)
	// GetReportedFeatures sets Docker, WebLogs and Exposure, from what hostIDs
	// (nil = every host) have sent.
	GetReportedFeatures(ctx context.Context, hostIDs []string) (models.Features, error)
	HasVulnWatch(ctx context.Context, scopes []string) (bool, error)
	HasGitConnections(ctx context.Context) (bool, error)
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

// Get reports the sections in use for an account seeing the hosts of scope. The
// security watch and the pull requests only exist for an administrator.
func (s *Service) Get(ctx context.Context, scope hostscope.Scope, admin bool) (models.Features, error) {
	// The data itself, not the agent's settings: Docker and exposure are
	// collected by default, including where there is nothing to collect.
	out, err := s.repo.GetReportedFeatures(ctx, scope.IDs())
	if err != nil {
		return models.Features{}, err
	}
	out.Logs = s.logsEnabled
	if admin {
		if out.VulnWatch, err = s.repo.HasVulnWatch(ctx, []string{oauth.ScopeVulnRead, oauth.ScopeVulnWrite}); err != nil {
			return models.Features{}, err
		}
		if out.PullRequests, err = s.repo.HasGitConnections(ctx); err != nil {
			return models.Features{}, err
		}
	}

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

	// APT is the exception: a host has no APT data until its first update, which
	// is run from the very screen this flag shows.
	hosts, err := s.repo.GetAllHosts(ctx)
	if err != nil {
		return models.Features{}, err
	}
	for _, h := range scope.Hosts(hosts) {
		// An agent that reports without listing its collectors may collect
		// anything; a host that never reported brings nothing yet.
		unlisted := len(h.Collectors) == 0 && h.AgentVersion != ""
		out.APT = out.APT || unlisted || h.Collectors["apt"]
	}
	return out, nil
}
