package networkview

import (
	"context"
	"net"
	"regexp"
	"strings"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/proxmoxclient"
)

// noiseInterfaceName matches virtual/overlay interfaces the guest agent
// reports that are never useful correlation targets on the Network page:
// container/VPN/bridge interfaces created *inside* the guest (Docker, LXC
// veth pairs, libvirt, Tailscale/WireGuard, Kubernetes CNI overlays) rather
// than its real, routable NIC.
//
// This used to be an allowlist of literal "ethX" names, which silently
// dropped every guest whose primary NIC uses systemd's predictable network
// interface naming (ens18, enp0s3, eno1, ...) instead of the legacy
// eth0/eth1 scheme — ens18 in particular is Proxmox's own default interface
// name for most Debian/Ubuntu cloud-init templates, so that allowlist
// silently excluded a large share of real guests. A denylist of known-noise
// names generalizes correctly across every real NIC naming convention
// instead of trying to enumerate them all.
var noiseInterfaceName = regexp.MustCompile(`^(lo|docker\d*|br-[0-9a-f]+|veth.*|virbr\d*|tailscale\d*|wg\d*|tun\d*|tap\d*|cni\d*|flannel.*|cali.*|zt[a-z0-9]*)$`)

// GuestNetworksProvider is the subset of proxmox.Service's live-fetch
// capability BuildIPInventory needs. Defined here (consumer side) so it can
// be satisfied structurally by *proxmox.Service without networkview
// importing the proxmox service package for anything else, and so tests can
// pass a fake.
type GuestNetworksProvider interface {
	AllGuestNetworks(ctx context.Context) (map[string]map[int][]proxmoxclient.GuestNetworkIface, error)
}

// ProxyHostLister is the subset of npm.Service BuildIPInventory needs.
type ProxyHostLister interface {
	ListConnections(ctx context.Context) ([]models.NPMConnection, error)
	ListAllProxyHosts(ctx context.Context) ([]models.NPMProxyHostEnriched, error)
}

// BuildIPInventory assembles a real-time, non-persisted view of every known
// IP address coming from Proxmox guests (correlated with a ServerSupervisor
// Host when a confirmed proxmox_guest_links entry exists) and every Nginx
// Proxy Manager proxy host (correlated with a Host or a Proxmox guest by the
// address or the name it forwards to, when possible). Nothing here is cached or
// written to the database — every call re-fetches guest network interfaces live
// from Proxmox.
func BuildIPInventory(ctx context.Context, db *database.DB, proxmoxSvc GuestNetworksProvider, npmSvc ProxyHostLister, resolve NameResolver) (*models.NetworkIPInventory, error) {
	guests, err := db.ListProxmoxGuests(ctx, "", "", "")
	if err != nil {
		return nil, err
	}
	links, err := db.ListProxmoxGuestLinks(ctx, "confirmed")
	if err != nil {
		return nil, err
	}
	hosts, err := db.GetAllHosts(ctx)
	if err != nil {
		return nil, err
	}
	nodes, err := db.ListProxmoxNodes(ctx)
	if err != nil {
		return nil, err
	}
	netsByNode, err := proxmoxSvc.AllGuestNetworks(ctx)
	if err != nil {
		return nil, err
	}

	hostIDToName := make(map[string]string, len(hosts))
	for _, h := range hosts {
		hostIDToName[h.ID] = displayHostName(h.Name, h.Hostname)
	}

	linkByGuestID := make(map[string]models.ProxmoxGuestLink, len(links))
	for _, l := range links {
		linkByGuestID[l.GuestID] = l
	}

	// Composite key (connection + node name) rather than node name alone,
	// since two different Proxmox connections could coincidentally use the
	// same node name.
	nodeKeyByID := make(map[string]string, len(nodes))
	for _, n := range nodes {
		nodeKeyByID[n.ID] = n.ConnectionID + "|" + n.NodeName
	}

	proxmoxGuests := make([]models.NetworkProxmoxGuestIP, 0, len(guests))
	for _, g := range guests {
		entry := models.NetworkProxmoxGuestIP{
			GuestID:      g.ID,
			ConnectionID: g.ConnectionID,
			Name:         g.Name,
			Node:         g.NodeName,
			GuestType:    g.GuestType,
			VMID:         g.VMID,
			Status:       g.Status,
			IPAddresses:  []string{},
		}
		if link, ok := linkByGuestID[g.ID]; ok {
			entry.HostID = link.HostID
			entry.HostName = hostIDToName[link.HostID]
		}
		guestNodeKey := g.ConnectionID + "|" + g.NodeName
		for nodeID, nodeNets := range netsByNode {
			if nodeKeyByID[nodeID] != guestNodeKey {
				continue
			}
			ifaces, ok := nodeNets[g.VMID]
			if !ok {
				continue
			}
			entry.IPAddresses = extractRoutableIPs(ifaces)
		}
		proxmoxGuests = append(proxmoxGuests, entry)
	}

	npmProxyHosts, err := npmSvc.ListAllProxyHosts(ctx)
	if err != nil {
		return nil, err
	}
	connections, err := npmSvc.ListConnections(ctx)
	if err != nil {
		return nil, err
	}
	containers, err := db.GetAllDockerContainers(ctx)
	if err != nil {
		return nil, err
	}

	topology, err := db.GetNetworkTopologyConfig(ctx)
	if err != nil {
		return nil, err
	}

	lookups, cancel := context.WithTimeout(ctx, lookupBudget)
	defer cancel()
	machines := newDirectory(hosts, proxmoxGuests, resolve)
	proxies := make(map[string]machineRef, len(connections))
	if len(npmProxyHosts) > 0 {
		for _, c := range connections {
			if ref, ok := proxyMachine(lookups, c, topology, hosts, containers, machines); ok {
				proxies[c.ID] = ref
			}
		}
	}

	npmEntries := make([]models.NetworkNPMEntry, 0, len(npmProxyHosts))
	for _, p := range npmProxyHosts {
		entry := models.NetworkNPMEntry{
			ID:          p.ID,
			ProxyHostID: p.NPMID,
			DomainNames: p.DomainNames,
			ForwardHost: p.ForwardHost,
			ForwardPort: p.ForwardPort,
			Enabled:     p.NPMEnabled,
			ForwardAuth: p.ForwardAuth,
			LocalOnly:   p.LocalOnly,
		}
		proxy, known := proxies[p.ConnectionID]
		if known {
			entry.ProxyType, entry.ProxyID = proxy.kind, proxy.id
		}
		ref, how, ok := machines.find(lookups, p.ForwardHost)
		if !ok && known && isProxyItself(p.ForwardHost) {
			ref, how, ok = proxy, "proxy", true
		}
		if ok {
			entry.MatchedType, entry.MatchedID, entry.MatchedName, entry.MatchedBy = ref.kind, ref.id, ref.name, how
		}
		npmEntries = append(npmEntries, entry)
	}

	return &models.NetworkIPInventory{
		ProxmoxGuests: proxmoxGuests,
		NPMHosts:      npmEntries,
	}, nil
}

// extractRoutableIPs excludes known-noise interfaces (see noiseInterfaceName),
// strips the CIDR mask from the remaining IPs, and drops loopback/link-local
// addresses — none of which are useful correlation targets on the Network
// page.
func extractRoutableIPs(ifaces []proxmoxclient.GuestNetworkIface) []string {
	var ips []string
	for _, iface := range ifaces {
		if noiseInterfaceName.MatchString(iface.Name) {
			continue
		}
		for _, cidr := range iface.IPs {
			addr := cidr
			if idx := strings.IndexByte(cidr, '/'); idx >= 0 {
				addr = cidr[:idx]
			}
			ip := net.ParseIP(addr)
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			ips = append(ips, addr)
		}
	}
	return ips
}

func displayHostName(name, hostname string) string {
	if name != "" {
		return name
	}
	return hostname
}
