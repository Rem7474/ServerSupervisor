package models

import "time"

// ========== Network Snapshot ==========

type PortMapping struct {
	HostIP        string `json:"host_ip"`
	HostPort      int    `json:"host_port"`
	ContainerPort int    `json:"container_port"`
	Protocol      string `json:"protocol"`
	Raw           string `json:"raw"`
}

type NetworkContainer struct {
	ID           string            `json:"id"`
	HostID       string            `json:"host_id"`
	Hostname     string            `json:"hostname"`
	Name         string            `json:"name"`
	Image        string            `json:"image"`
	ImageTag     string            `json:"image_tag"`
	State        string            `json:"state"`
	Status       string            `json:"status"`
	Ports        string            `json:"ports"`
	PortMappings []PortMapping     `json:"port_mappings"`
	Labels       map[string]string `json:"labels,omitempty" db:"-"`
	NetRxBytes   uint64            `json:"net_rx_bytes"`
	NetTxBytes   uint64            `json:"net_tx_bytes"`
}

type NetworkHost struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Hostname       string `json:"hostname"`
	IPAddress      string `json:"ip_address"`
	Status         string `json:"status"`
	NetworkRxBytes uint64 `json:"network_rx_bytes"`
	NetworkTxBytes uint64 `json:"network_tx_bytes"`
	// NetworkMeasuredAt dates the two counters above; absent when the host has
	// sent no recent measure, in which case they mean nothing.
	NetworkMeasuredAt *time.Time `json:"network_measured_at,omitempty"`
	LastSeen          time.Time  `json:"last_seen"`
}

type NetworkSnapshot struct {
	Hosts      []NetworkHost      `json:"hosts"`
	Containers []NetworkContainer `json:"containers"`
	UpdatedAt  time.Time          `json:"updated_at"` // latest contact with one of the hosts
}

// ========== Network Topology (Persistent Configuration) ==========

// NetworkTopologyConfig stores persisted configuration (replaces localStorage)
type NetworkTopologyConfig struct {
	ID             int64     `json:"id" db:"id"`
	RootLabel      string    `json:"root_label" db:"root_label"`
	RootIP         string    `json:"root_ip" db:"root_ip"`
	ExcludedPorts  []int     `json:"excluded_ports" db:"-"`                // Stored as JSONB
	ServiceMap     string    `json:"service_map" db:"service_map"`         // JSON {port: name}
	HostOverrides  string    `json:"host_overrides" db:"host_overrides"`   // JSON array of {hostId, ports} entries
	ManualServices string    `json:"manual_services" db:"manual_services"` // JSON
	AutheliaLabel  string    `json:"authelia_label" db:"authelia_label"`
	AutheliaIP     string    `json:"authelia_ip" db:"authelia_ip"`
	InternetLabel  string    `json:"internet_label" db:"internet_label"`
	InternetIP     string    `json:"internet_ip" db:"internet_ip"`
	NodePositions  string    `json:"node_positions"   db:"node_positions"` // JSON {nodeId: {x, y}}
	RootHostID     string    `json:"root_host_id"      db:"root_host_id"`
	AutheliaHostID string    `json:"authelia_host_id"  db:"authelia_host_id"`
	RootPortID     string    `json:"root_port_id"      db:"root_port_id"`     // e.g. "80-tcp"
	AutheliaPortID string    `json:"authelia_port_id"  db:"authelia_port_id"` // e.g. "9091-tcp"
	ProxyPublic    bool      `json:"proxy_public"`                            // the reverse proxy is open to the Internet
	UpdatedAt      time.Time `json:"updated_at"        db:"updated_at"`
}

// TopologySnapshot is the complete network state sent via WebSocket
type TopologySnapshot struct {
	Hosts      []NetworkHost          `json:"hosts"`
	Containers []NetworkContainer     `json:"containers"`
	Config     *NetworkTopologyConfig `json:"config,omitempty"`
	UpdatedAt  time.Time              `json:"updated_at"`
}

// ========== Network IP Inventory (Proxmox guests + NPM domains) ==========

// NetworkProxmoxGuestIP is a Proxmox VM/LXC guest with its live-fetched IP
// addresses, correlated with a ServerSupervisor Host when a confirmed
// proxmox_guest_links entry exists.
type NetworkProxmoxGuestIP struct {
	GuestID      string   `json:"guest_id"`
	ConnectionID string   `json:"connection_id"`
	Name         string   `json:"name"`
	Node         string   `json:"node"`
	GuestType    string   `json:"guest_type"` // "vm" | "lxc"
	VMID         int      `json:"vmid"`
	Status       string   `json:"status"`
	IPAddresses  []string `json:"ip_addresses"`
	HostID       string   `json:"host_id,omitempty"`
	HostName     string   `json:"host_name,omitempty"`
}

// NetworkNPMEntry is an Nginx Proxy Manager proxy host entry, correlated by
// IP with a ServerSupervisor Host or a Proxmox guest when possible.
type NetworkNPMEntry struct {
	ID          string   `json:"id"`
	ProxyHostID int      `json:"proxy_host_id"` // number given by the NPM instance: unique within it only
	DomainNames []string `json:"domain_names"`
	ForwardHost string   `json:"forward_host"`
	ForwardPort int      `json:"forward_port"`
	Enabled     bool     `json:"enabled"`
	MatchedType string   `json:"matched_type,omitempty"` // "host" | "proxmox_guest"
	MatchedID   string   `json:"matched_id,omitempty"`
	MatchedName string   `json:"matched_name,omitempty"`
	MatchedBy   string   `json:"matched_by,omitempty"` // "address" | "name" | "dns" | "proxy" (the proxy's own machine)
	ForwardAuth bool     `json:"forward_auth,omitempty"`
	LocalOnly   bool     `json:"local_only,omitempty"` // the access list only lets local addresses in
	ProxyType   string   `json:"proxy_type,omitempty"` // machine the proxy itself runs on: "host" | "proxmox_guest"
	ProxyID     string   `json:"proxy_id,omitempty"`
}

// NetworkIPInventory is the combined, real-time (non-persisted) IP inventory
// shown on the Network page's cards view.
type NetworkIPInventory struct {
	ProxmoxGuests []NetworkProxmoxGuestIP `json:"proxmox_guests"`
	NPMHosts      []NetworkNPMEntry       `json:"npm_hosts"`
}
