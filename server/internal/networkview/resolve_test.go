package networkview

import (
	"context"
	"net/netip"
	"testing"

	"github.com/serversupervisor/server/internal/models"
)

func TestDirectoryFind(t *testing.T) {
	hosts := []models.Host{
		{ID: "a", Name: "Media", Hostname: "media.lan", IPAddress: "10.0.0.1"},
		{ID: "b", Name: "twin", IPAddress: "10.0.0.2"},
		{ID: "c", Name: "twin", IPAddress: "10.0.0.3"},
	}
	guests := []models.NetworkProxmoxGuestIP{
		{GuestID: "g", Name: "wiki", IPAddresses: []string{"10.0.0.4"}},
		// The guest of host a, under the name of the host.
		{GuestID: "ga", Name: "media", HostID: "a", IPAddresses: []string{"10.0.0.1"}},
	}
	lookups := 0
	d := newDirectory(hosts, guests, func(_ context.Context, name string) (netip.Addr, bool) {
		lookups++
		if name == "media.example" {
			return netip.MustParseAddr("10.0.0.1"), true
		}
		return netip.Addr{}, false
	})

	for _, c := range []struct{ target, id, how string }{
		{"10.0.0.4", "g", "address"},
		{"10.0.0.1", "a", "address"},
		{"MEDIA.lan", "a", "name"},
		{"media", "a", "name"},
		{"wiki", "g", "name"},
		{"media.example", "a", "dns"},
		{"twin", "", ""},
		{"unknown.example", "", ""},
		{"192.0.2.9", "", ""},
		{"", "", ""},
	} {
		ref, how, ok := d.find(context.Background(), c.target)
		if ref.id != c.id || ok != (c.id != "") || (ok && how != c.how) {
			t.Errorf("find(%q) = %q by %q, want %q by %q", c.target, ref.id, how, c.id, c.how)
		}
	}
	// An ambiguous name, an unknown address and an empty target are not looked up; a name is looked up once.
	d.find(context.Background(), "media.example")
	if lookups != 2 {
		t.Errorf("lookups = %d, want 2", lookups)
	}
}

func TestIsProxyItself(t *testing.T) {
	for target, want := range map[string]bool{
		"localhost": true, "127.0.0.1": true, "::1": true, "host.docker.internal": true, "172.17.0.1": true, "172.31.0.1": true,
		"172.17.0.2": false, "172.32.0.1": false, "10.0.0.1": false, "fd00::1": false, "media": false,
	} {
		if got := isProxyItself(target); got != want {
			t.Errorf("isProxyItself(%q) = %v, want %v", target, got, want)
		}
	}
}

func TestProxyMachine(t *testing.T) {
	hosts := []models.Host{{ID: "a", Name: "a", IPAddress: "10.0.0.1"}, {ID: "b", Name: "b", IPAddress: "10.0.0.2"}}
	d := newDirectory(hosts, nil, nil)
	npm := func(host, state string) models.DockerContainer {
		return models.DockerContainer{HostID: host, State: state, Image: "jc21/nginx-proxy-manager"}
	}
	id := "b"
	for _, c := range []struct {
		name       string
		conn       models.NPMConnection
		containers []models.DockerContainer
		want       string
		topology   *models.NetworkTopologyConfig
	}{
		{"the host named by the connection", models.NPMConnection{HostID: &id, APIURL: "http://10.0.0.1:81"}, nil, "b", nil},
		{"the address of the API", models.NPMConnection{APIURL: "http://10.0.0.1:81"}, []models.DockerContainer{npm("b", "running")}, "a", &models.NetworkTopologyConfig{RootHostID: "b"}},
		{"the only running container", models.NPMConnection{APIURL: "http://npm:81"}, []models.DockerContainer{npm("b", "running"), npm("a", "exited")}, "b", nil},
		{"two containers: unknown", models.NPMConnection{APIURL: "http://npm:81"}, []models.DockerContainer{npm("a", "running"), npm("b", "running")}, "", nil},
		{"the machine named on the map", models.NPMConnection{APIURL: "http://npm:81"}, []models.DockerContainer{npm("a", "running")}, "b", &models.NetworkTopologyConfig{RootHostID: "b"}},
		{"the address written on the map", models.NPMConnection{APIURL: "http://npm:81"}, nil, "a", &models.NetworkTopologyConfig{RootHostID: "guest:c:100", RootIP: "10.0.0.1"}},
		{"loopback says nothing", models.NPMConnection{APIURL: "http://localhost:81"}, nil, "", nil},
	} {
		ref, ok := proxyMachine(context.Background(), c.conn, c.topology, hosts, c.containers, d)
		if ref.id != c.want || ok != (c.want != "") {
			t.Errorf("%s: %q, want %q", c.name, ref.id, c.want)
		}
	}
}
