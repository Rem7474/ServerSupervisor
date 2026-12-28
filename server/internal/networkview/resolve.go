package networkview

import (
	"context"
	"net"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/serversupervisor/server/internal/models"
)

// NameResolver looks a name up in the DNS; nil leaves names unresolved.
type NameResolver = func(context.Context, string) (netip.Addr, bool)

// lookupBudget bounds the time one inventory spends in the DNS, all names together.
const lookupBudget = 3 * time.Second

// machineRef is a machine an address or a name leads to.
type machineRef struct{ kind, id, name string }

const (
	kindHost  = "host"
	kindGuest = "proxmox_guest"
)

// directory finds the machine behind what a proxy configuration names, in the
// order the network policy resolves a backend: address, host name, guest name,
// DNS. A name carried by two machines designates neither.
type directory struct {
	addresses map[string]machineRef
	names     map[string]machineRef
	ambiguous map[string]bool
	resolve   NameResolver
	resolved  map[string]machineRef
}

func newDirectory(hosts []models.Host, guests []models.NetworkProxmoxGuestIP, resolve NameResolver) *directory {
	d := &directory{addresses: map[string]machineRef{}, names: map[string]machineRef{}, ambiguous: map[string]bool{}, resolve: resolve, resolved: map[string]machineRef{}}
	linked := map[string]bool{}
	// Guests first: a host's own address wins over the guest that carries it.
	for _, g := range guests {
		ref := machineRef{kindGuest, g.GuestID, g.Name}
		for _, ip := range g.IPAddresses {
			d.addresses[ip] = ref
		}
		linked[g.GuestID] = g.HostID != ""
	}
	for _, h := range hosts {
		ref := machineRef{kindHost, h.ID, displayHostName(h.Name, h.Hostname)}
		if h.IPAddress != "" {
			d.addresses[h.IPAddress] = ref
		}
		d.name(h.Name, ref)
		d.name(h.Hostname, ref)
	}
	for _, g := range guests {
		// A linked guest is its host: naming it names no second machine.
		if _, taken := d.names[strings.ToLower(g.Name)]; taken && linked[g.GuestID] {
			continue
		}
		d.name(g.Name, machineRef{kindGuest, g.GuestID, g.Name})
	}
	return d
}

func (d *directory) name(name string, ref machineRef) {
	key := strings.ToLower(name)
	if key == "" || d.ambiguous[key] {
		return
	}
	if prev, ok := d.names[key]; ok && prev.id != ref.id {
		delete(d.names, key)
		d.ambiguous[key] = true
		return
	}
	d.names[key] = ref
}

// find returns the machine a target designates, and how: "address", "name" or "dns".
func (d *directory) find(ctx context.Context, target string) (machineRef, string, bool) {
	key := strings.ToLower(strings.TrimSpace(target))
	if ref, ok := d.addresses[key]; ok {
		return ref, "address", true
	}
	if ref, ok := d.names[key]; ok {
		return ref, "name", true
	}
	if d.resolve == nil || d.ambiguous[key] || key == "" || net.ParseIP(key) != nil {
		return machineRef{}, "", false
	}
	ref, done := d.resolved[key]
	if !done {
		if addr, ok := d.resolve(ctx, key); ok {
			ref = d.addresses[addr.String()]
		}
		d.resolved[key] = ref
	}
	return ref, "dns", ref.id != ""
}

// isProxyItself says whether a target, as the proxy sees it, is the machine it
// runs on: loopback, the name Docker gives its host, or the gateway of a Docker
// bridge.
func isProxyItself(target string) bool {
	key := strings.ToLower(strings.TrimSpace(target))
	if key == "localhost" || key == "host.docker.internal" {
		return true
	}
	a, err := netip.ParseAddr(key)
	if err != nil {
		return false
	}
	if a.IsLoopback() {
		return true
	}
	if !a.Is4() {
		return false
	}
	// 172.17.0.1 to 172.31.0.1: the gateways Docker hands to its bridges.
	b := a.As4()
	return b[0] == 172 && b[1] >= 17 && b[1] <= 31 && b[2] == 0 && b[3] == 1
}

// proxyMachine is where a proxy runs: the host its connection names, else the
// machine of its API address, else the one the network map names as the proxy,
// else the only running Nginx Proxy Manager container.
func proxyMachine(ctx context.Context, conn models.NPMConnection, topology *models.NetworkTopologyConfig, hosts []models.Host, containers []models.DockerContainer, d *directory) (machineRef, bool) {
	byID := func(id string) (machineRef, bool) {
		for _, h := range hosts {
			if h.ID == id {
				return machineRef{kindHost, h.ID, displayHostName(h.Name, h.Hostname)}, true
			}
		}
		return machineRef{}, false
	}
	if conn.HostID != nil {
		if ref, ok := byID(*conn.HostID); ok {
			return ref, true
		}
	}
	if u, err := url.Parse(conn.APIURL); err == nil && u.Hostname() != "" && !isProxyItself(u.Hostname()) {
		if ref, _, ok := d.find(ctx, u.Hostname()); ok {
			return ref, true
		}
	}
	if topology != nil {
		if ref, ok := byID(topology.RootHostID); ok {
			return ref, true
		}
		// A guest chosen on the map is found by the address kept beside it.
		if ref, _, ok := d.find(ctx, topology.RootIP); ok {
			return ref, true
		}
	}
	found := map[string]bool{}
	for _, c := range containers {
		if c.State == "running" && strings.Contains(c.Image, "nginx-proxy-manager") {
			found[c.HostID] = true
		}
	}
	if len(found) == 1 {
		for id := range found {
			return byID(id)
		}
	}
	return machineRef{}, false
}
