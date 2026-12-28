import type {
  NetworkContainer, NetworkHost, NetworkNPMEntry, NetworkProxmoxGuestIP, NetworkTopologyConfig, PortMapping,
} from '../../../types/generated'

/** Data for the specs of the module. */
export const host = (id: string, o: Partial<NetworkHost> = {}): NetworkHost => ({
  id, name: id, hostname: id, ip_address: `10.0.0.${id.length}`, status: 'online', network_rx_bytes: 0, network_tx_bytes: 0, last_seen: '2026-12-01T00:00:00Z', ...o,
})
export const bind = (host_port: number, container_port = host_port, host_ip = '0.0.0.0', protocol = 'tcp'): PortMapping => ({ host_ip, host_port, container_port, protocol, raw: '' })
export const container = (host_id: string, name: string, port_mappings: PortMapping[] = [], o: Partial<NetworkContainer> = {}): NetworkContainer => ({
  id: `${host_id}-${name}`, host_id, hostname: host_id, name, image: name, image_tag: 'latest', state: 'running', status: 'Up', ports: '', port_mappings, net_rx_bytes: 0, net_tx_bytes: 0, ...o,
})
export const guest = (guest_id: string, o: Partial<NetworkProxmoxGuestIP> = {}): NetworkProxmoxGuestIP => ({
  guest_id, connection_id: 'c', name: guest_id, node: 'pve', guest_type: 'lxc', vmid: 100, status: 'running', ip_addresses: [], ...o,
})
export const proxyHost = (domain: string, forward_host: string, forward_port: number, o: Partial<NetworkNPMEntry> = {}): NetworkNPMEntry => ({
  id: domain, proxy_host_id: 1, domain_names: [domain], forward_host, forward_port, enabled: true, ...o,
})
export const onHost = (id: string): Partial<NetworkNPMEntry> => ({ matched_type: 'host', matched_id: id, matched_name: id })
export const storedConfig = (o: Partial<NetworkTopologyConfig> = {}): NetworkTopologyConfig => ({
  id: 1, root_label: 'NPM', root_ip: '', excluded_ports: [7], service_map: '{"1":"x"}', host_overrides: '[]', manual_services: '[]', authelia_label: 'Authelia', authelia_ip: '',
  internet_label: 'Internet', internet_ip: '', node_positions: '{"host-a":{"x":1,"y":2}}', root_host_id: '', authelia_host_id: '', root_port_id: '', authelia_port_id: '', proxy_public: false,
  updated_at: '2026-12-20T10:00:00.123456Z', ...o,
})
