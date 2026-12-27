package features

import (
	"context"
	"errors"
	"testing"

	"github.com/serversupervisor/server/internal/hostscope"
	"github.com/serversupervisor/server/internal/models"
)

type fakeRepo struct {
	hosts   []models.Host
	proxmox []models.ProxmoxConnection
	npm     []models.NPMConnection
	ups     []models.UPSConnection
	fail    string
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

func TestGet(t *testing.T) {
	web := models.Host{ID: "web", AgentVersion: "12.4.0", Collectors: map[string]bool{"docker": true, "web_logs": true, "apt": false}}
	db := models.Host{ID: "db", AgentVersion: "12.4.0", Collectors: map[string]bool{"apt": true, "exposure": true, "docker": false}}

	tests := []struct {
		name  string
		repo  fakeRepo
		logs  bool
		scope hostscope.Scope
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
			name:  "collectors of every host",
			repo:  fakeRepo{hosts: []models.Host{web, db}},
			scope: hostscope.All(),
			want:  models.Features{Docker: true, APT: true, WebLogs: true, Exposure: true},
		},
		{
			name:  "only the hosts the account sees",
			repo:  fakeRepo{hosts: []models.Host{web, db}},
			scope: hostscope.Of("db"),
			want:  models.Features{APT: true, Exposure: true},
		},
		{
			name:  "an agent listing no collector hides nothing",
			repo:  fakeRepo{hosts: []models.Host{{ID: "old", AgentVersion: "9.0.0"}}},
			scope: hostscope.All(),
			want:  models.Features{Docker: true, APT: true, WebLogs: true, Exposure: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewService(tt.repo, tt.logs).Get(context.Background(), tt.scope)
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
	for _, source := range []string{"hosts", "proxmox", "npm", "ups"} {
		t.Run(source, func(t *testing.T) {
			if _, err := NewService(fakeRepo{fail: source}, false).Get(context.Background(), hostscope.All()); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}
