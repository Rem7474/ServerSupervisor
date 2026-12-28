package hostscope

import (
	"encoding/json"
	"strings"

	"github.com/serversupervisor/server/internal/models"
)

// Hosts keeps the visible hosts.
func (s Scope) Hosts(hosts []models.Host) []models.Host {
	return Filter(s, hosts, func(h models.Host) bool { return s.Allows(h.ID) })
}

// Containers keeps the containers of visible hosts.
func (s Scope) Containers(containers []models.DockerContainer) []models.DockerContainer {
	return Filter(s, containers, func(c models.DockerContainer) bool { return s.Allows(c.HostID) })
}

// ComposeProjects keeps the projects of visible hosts.
func (s Scope) ComposeProjects(projects []models.ComposeProject) []models.ComposeProject {
	return Filter(s, projects, func(p models.ComposeProject) bool { return s.Allows(p.HostID) })
}

// VersionComparisons keeps the rows of visible hosts and those tied to none.
func (s Scope) VersionComparisons(rows []models.VersionComparison) []models.VersionComparison {
	return Filter(s, rows, func(v models.VersionComparison) bool { return s.AllowsOptional(v.HostID) })
}

// ProxmoxLinks keeps the guest links of visible hosts.
func (s Scope) ProxmoxLinks(links []models.ProxmoxGuestLink) []models.ProxmoxGuestLink {
	return Filter(s, links, func(l models.ProxmoxGuestLink) bool { return s.Allows(l.HostID) })
}

// ProxmoxNode hides which host feeds the sensors of a node when it is not visible.
func (s Scope) ProxmoxNode(n models.ProxmoxNode) models.ProxmoxNode {
	if !s.AllowsOptional(n.CPUTempSourceHostID) {
		n.CPUTempSourceHostID, n.CPUTempSourceHostName = "", ""
	}
	if !s.AllowsOptional(n.FanRPMSourceHostID) {
		n.FanRPMSourceHostID, n.FanRPMSourceHostName = "", ""
	}
	return n
}

// ProxmoxNodes applies ProxmoxNode to a list.
func (s Scope) ProxmoxNodes(nodes []models.ProxmoxNode) []models.ProxmoxNode {
	if s.all {
		return nodes
	}
	out := make([]models.ProxmoxNode, len(nodes))
	for i, n := range nodes {
		out[i] = s.ProxmoxNode(n)
	}
	return out
}

// SensorHistory keeps the readings of a Proxmox node, which are the node's own,
// without naming the host that takes them when it is not visible.
func (s Scope) SensorHistory(readings []models.SystemMetrics) []models.SystemMetrics {
	if s.all {
		return readings
	}
	out := make([]models.SystemMetrics, len(readings))
	for i, m := range readings {
		if s.Allows(m.HostID) {
			out[i] = m
			continue
		}
		out[i] = models.SystemMetrics{Timestamp: m.Timestamp, CPUTemperature: m.CPUTemperature, FanRPM: m.FanRPM}
	}
	return out
}

// Network keeps the visible hosts of a network snapshot and their containers.
func (s Scope) Network(snapshot *models.NetworkSnapshot) *models.NetworkSnapshot {
	if s.all || snapshot == nil {
		return snapshot
	}
	return &models.NetworkSnapshot{
		Hosts:      Filter(s, snapshot.Hosts, func(h models.NetworkHost) bool { return s.Allows(h.ID) }),
		Containers: Filter(s, snapshot.Containers, func(c models.NetworkContainer) bool { return s.Allows(c.HostID) }),
		UpdatedAt:  snapshot.UpdatedAt,
	}
}

// TopologyConfig drops what the saved network map says about other hosts. The
// result is incomplete on purpose: a limited account cannot save the map.
func (s Scope) TopologyConfig(cfg *models.NetworkTopologyConfig) *models.NetworkTopologyConfig {
	if s.all || cfg == nil {
		return cfg
	}
	out := *cfg
	out.HostOverrides = s.filterEntries(cfg.HostOverrides)
	out.ManualServices = s.filterEntries(cfg.ManualServices)
	out.NodePositions = s.filterPositions(cfg.NodePositions)
	if !s.AllowsOptional(cfg.RootHostID) {
		out.RootHostID, out.RootPortID, out.RootLabel, out.RootIP = "", "", "", ""
	}
	if !s.AllowsOptional(cfg.AutheliaHostID) {
		out.AutheliaHostID, out.AutheliaPortID, out.AutheliaLabel, out.AutheliaIP = "", "", "", ""
	}
	return &out
}

// filterEntries filters a JSON array of {hostId, …}. What cannot be read is dropped.
func (s Scope) filterEntries(raw string) string {
	var entries []json.RawMessage
	if json.Unmarshal([]byte(raw), &entries) != nil {
		return "[]"
	}
	kept := Filter(s, entries, func(e json.RawMessage) bool {
		var ref struct {
			HostID string `json:"hostId"`
		}
		return json.Unmarshal(e, &ref) == nil && s.Allows(ref.HostID)
	})
	out, err := json.Marshal(kept)
	if err != nil {
		return "[]"
	}
	return string(out)
}

// filterPositions filters a JSON object keyed by map node: the id of a host's
// node, and of its ports, contains the host id.
func (s Scope) filterPositions(raw string) string {
	var positions map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &positions) != nil {
		return "{}"
	}
	for node := range positions {
		visible := node == "root" || node == "internet" || node == "authelia"
		for id := range s.hosts {
			visible = visible || strings.Contains(node, id)
		}
		if !visible {
			delete(positions, node)
		}
	}
	out, err := json.Marshal(positions)
	if err != nil {
		return "{}"
	}
	return string(out)
}

// IPInventory keeps the guests linked to a visible host and the domains that
// lead to one.
func (s Scope) IPInventory(inv *models.NetworkIPInventory) *models.NetworkIPInventory {
	if s.all || inv == nil {
		return inv
	}
	guests := map[string]bool{}
	out := &models.NetworkIPInventory{
		ProxmoxGuests: Filter(s, inv.ProxmoxGuests, func(g models.NetworkProxmoxGuestIP) bool {
			guests[g.GuestID] = s.Allows(g.HostID)
			return guests[g.GuestID]
		}),
	}
	allowed := func(kind, id string) bool {
		if kind == "host" {
			return s.Allows(id)
		}
		return guests[id]
	}
	out.NPMHosts = Filter(s, inv.NPMHosts, func(e models.NetworkNPMEntry) bool { return allowed(e.MatchedType, e.MatchedID) })
	// The machine of the proxy is another one: it is named only to who may see it.
	for i := range out.NPMHosts {
		if e := &out.NPMHosts[i]; e.ProxyID != "" && !allowed(e.ProxyType, e.ProxyID) {
			e.ProxyType, e.ProxyID = "", ""
		}
	}
	return out
}

// Dashboard restricts the shared dashboard snapshot, which is left untouched.
func (s Scope) Dashboard(d *models.WSDashboardSnapshot) *models.WSDashboardSnapshot {
	if s.all || d == nil {
		return d
	}
	out := *d
	out.Hosts = s.Hosts(d.Hosts)
	out.HostMetrics = FilterMap(s, d.HostMetrics)
	out.VersionComparisons = s.VersionComparisons(d.VersionComparisons)
	out.AptPendingHosts = FilterMap(s, d.AptPendingHosts)
	out.AptPending = 0
	for _, n := range out.AptPendingHosts {
		out.AptPending += n
	}
	out.DiskUsage = FilterMap(s, d.DiskUsage)
	out.ProxmoxNodes = s.ProxmoxNodes(d.ProxmoxNodes)
	out.ProxmoxLinks = s.ProxmoxLinks(d.ProxmoxLinks)
	return &out
}
