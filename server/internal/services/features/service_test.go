package features

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/serversupervisor/server/internal/hostscope"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/services/oauth"
)

type fakeRepo struct {
	hosts   []models.Host
	proxmox []models.ProxmoxConnection
	npm     []models.NPMConnection
	ups     []models.UPSConnection
	data    map[string]models.Features
	fail    string
	watch   bool
	git     bool
}

func (f fakeRepo) err(name string) error {
	if f.fail == name {
		return errors.New("boom")
	}
	return nil
}

func (f fakeRepo) GetAllHosts(context.Context) ([]models.Host, error) {
	return f.hosts, f.err("hosts")
}

func (f fakeRepo) ListProxmoxConnections(context.Context) ([]models.ProxmoxConnection, error) {
	return f.proxmox, f.err("proxmox")
}

func (f fakeRepo) ListNPMConnections(context.Context) ([]models.NPMConnection, error) {
	return f.npm, f.err("npm")
}

func (f fakeRepo) ListUPSConnections(context.Context) ([]models.UPSConnection, error) {
	return f.ups, f.err("ups")
}

func (f fakeRepo) GetReportedFeatures(_ context.Context, hostIDs []string) (models.Features, error) {
	var out models.Features
	for id, d := range f.data {
		if hostIDs == nil || slices.Contains(hostIDs, id) {
			out.Docker = out.Docker || d.Docker
			out.WebLogs = out.WebLogs || d.WebLogs
			out.Exposure = out.Exposure || d.Exposure
		}
	}
	return out, f.err("data")
}

func (f fakeRepo) HasVulnWatch(_ context.Context, scopes []string) (bool, error) {
	return f.watch && slices.Contains(scopes, oauth.ScopeVulnWrite), f.err("vulnwatch")
}

func (f fakeRepo) HasGitConnections(context.Context) (bool, error) {
	return f.git, f.err("git")
}

func TestGet(t *testing.T) {
	web := models.Host{ID: "web", AgentVersion: "12.4.0", Collectors: map[string]bool{"apt": false}}
	db := models.Host{ID: "db", AgentVersion: "12.4.0", Collectors: map[string]bool{"apt": true}}
	data := map[string]models.Features{"web": {Docker: true, WebLogs: true}, "db": {Exposure: true}}

	tests := []struct {
		name  string
		repo  fakeRepo
		logs  bool
		scope hostscope.Scope
		admin bool
		want  models.Features
	}{
		{name: "nothing configured", scope: hostscope.All()},
		{
			name:  "a host that never reported brings nothing",
			repo:  fakeRepo{hosts: []models.Host{{ID: "new"}}},
			scope: hostscope.All(),
		},
		{
			name: "connections and logs",
			repo: fakeRepo{
				proxmox: []models.ProxmoxConnection{{}}, npm: []models.NPMConnection{{}}, ups: []models.UPSConnection{{}},
			},
			logs:  true,
			scope: hostscope.All(),
			want:  models.Features{Proxmox: true, NPM: true, UPS: true, Logs: true},
		},
		{
			name:  "what every host reports",
			repo:  fakeRepo{hosts: []models.Host{web, db}, data: data},
			scope: hostscope.All(),
			want:  models.Features{Docker: true, APT: true, WebLogs: true, Exposure: true},
		},
		{
			name:  "only the hosts the account sees",
			repo:  fakeRepo{hosts: []models.Host{web, db}, data: data},
			scope: hostscope.Of("db"),
			want:  models.Features{APT: true, Exposure: true},
		},
		{
			name: "a collector switched on where there is nothing to collect",
			repo: fakeRepo{hosts: []models.Host{{
				ID: "bare", AgentVersion: "12.4.0", Collectors: map[string]bool{"docker": true, "web_logs": true, "exposure": true},
			}}},
			scope: hostscope.All(),
		},
		{
			name:  "the security watch for an administrator",
			repo:  fakeRepo{watch: true},
			scope: hostscope.All(),
			admin: true,
			want:  models.Features{VulnWatch: true},
		},
		{
			name:  "no security watch for another account",
			repo:  fakeRepo{watch: true},
			scope: hostscope.All(),
		},
		{
			name:  "GitHub connections for an administrator",
			repo:  fakeRepo{git: true},
			scope: hostscope.All(),
			admin: true,
			want:  models.Features{PullRequests: true},
		},
		{
			name:  "no pull requests for another account",
			repo:  fakeRepo{git: true},
			scope: hostscope.All(),
		},
		{
			name:  "an agent listing no collector may use APT",
			repo:  fakeRepo{hosts: []models.Host{{ID: "old", AgentVersion: "9.0.0"}}},
			scope: hostscope.All(),
			want:  models.Features{APT: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewService(tt.repo, tt.logs).Get(context.Background(), tt.scope, tt.admin)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

// A partial answer would hide sections that are in use: any failed read fails.
func TestGetFailsWhenASourceCannotBeRead(t *testing.T) {
	for _, source := range []string{"hosts", "proxmox", "npm", "ups", "data", "vulnwatch", "git"} {
		t.Run(source, func(t *testing.T) {
			if _, err := NewService(fakeRepo{fail: source}, false).Get(context.Background(), hostscope.All(), true); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}
