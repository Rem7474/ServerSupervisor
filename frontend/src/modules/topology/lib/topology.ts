import type {
  NetworkContainer, NetworkHost, NetworkIPInventory, NetworkNPMEntry, NetworkProxmoxGuestIP,
} from '../../../types/generated'
import type { EntryPoint, MapConfig, PortSetting } from './config'

/** Who can reach a port: the network, its machine only, or the containers of its Docker network. */
export type PortScope = 'published' | 'loopback' | 'internal' | 'declared'

export interface TopologyPort {
  key: string
  port: number
  protocol: string
  scope: PortScope
  name: string
  containers: string[]
  /** The same port inside the containers, where the number differs. */
  inside: number[]
  /** Hidden from the map by an administrator. */
  hidden: boolean
  route?: TopologyRoute
}

export type RouteSource = 'npm' | 'config' | 'manual'

/** A way into a service: what reaches which port of which machine. */
export interface TopologyRoute {
  id: string
  machineId: string
  port: number
  name: string
  domains: string[]
  path: string
  proxy: boolean
  auth: boolean
  internet: boolean
  externalPort: number | null
  sources: RouteSource[]
}

export interface TopologyMachine {
  /** "host:<id>" or "guest:<id>". */
  id: string
  kind: 'host' | 'guest'
  refId: string
  name: string
  status: string
  ips: string[]
  /** The keys its settings may be stored under; they are written under the first. */
  settingKeys: string[]
  /** The Proxmox guest it runs in, when known. */
  guest?: { id: string; node: string; type: string; vmid: number }
  lastSeen?: string
  containers: NetworkContainer[]
  ports: TopologyPort[]
  routes: TopologyRoute[]
  roles: ('proxy' | 'auth')[]
}

/** One line of the domain list: a proxy host, or a domain written in the configuration. */
export interface TopologyDomain {
  id: string
  domains: string[]
  target: string
  port: number
  enabled: boolean
  /** Undefined when no known machine answers at that address. */
  machineId?: string
  route?: TopologyRoute
  sources: RouteSource[]
}

export interface TopologyEntry {
  key: 'internet' | 'proxy' | 'auth'
  label: string
  detail: string
  machineId?: string
}

export interface Topology {
  machines: TopologyMachine[]
  domains: TopologyDomain[]
  entries: TopologyEntry[]
}

export interface TopologyInput {
  hosts: NetworkHost[]
  containers: NetworkContainer[]
  inventory?: NetworkIPInventory
  config: MapConfig
}

const SCOPE_RANK: Record<PortScope, number> = { published: 0, declared: 1, loopback: 2, internal: 3 }
const isLoopback = (ip: string): boolean => ip === '::1' || ip.startsWith('127.')
const same = (a: string, b: string): boolean => a.toLowerCase() === b.toLowerCase()
const byText = (a: string, b: string): number => a.localeCompare(b, undefined, { numeric: true })
const addMissing = <T>(list: T[], values: T[]): void => { for (const v of values) if (!list.includes(v)) list.push(v) }

/** Ports of the containers, IPv4 and IPv6 bindings of one port counted once. */
function containerPorts(containers: NetworkContainer[]): TopologyPort[] {
  const ports = new Map<string, TopologyPort>()
  for (const container of containers) {
    for (const m of container.port_mappings ?? []) {
      const port = m.host_port || m.container_port
      if (!port) continue
      const protocol = (m.protocol || 'tcp').toLowerCase()
      const scope: PortScope = !m.host_port ? 'internal' : isLoopback(m.host_ip) ? 'loopback' : 'published'
      // A port kept inside a container does not collide with the same number on the machine.
      const key = `${scope === 'internal' ? 'internal-' : ''}${port}-${protocol}`
      let entry = ports.get(key)
      if (!entry) ports.set(key, entry = { key, port, protocol, scope, name: '', containers: [], inside: [], hidden: false })
      if (SCOPE_RANK[scope] < SCOPE_RANK[entry.scope]) entry.scope = scope
      addMissing(entry.containers, [container.name])
      if (m.container_port && m.container_port !== port) addMissing(entry.inside, [m.container_port])
    }
  }
  return [...ports.values()]
}

const sortPorts = (ports: TopologyPort[]): TopologyPort[] =>
  ports.sort((a, b) => SCOPE_RANK[a.scope] - SCOPE_RANK[b.scope] || a.port - b.port || byText(a.protocol, b.protocol))

/** The port `number` of a machine, the one the network reaches first; declared when no container has it. */
function portOf(machine: TopologyMachine, number: number): TopologyPort {
  const found = sortPorts(machine.ports.filter((p) => p.port === number))[0]
  if (found) return found
  const port: TopologyPort = { key: `${number}-tcp`, port: number, protocol: 'tcp', scope: 'declared', name: '', containers: [], inside: [], hidden: false }
  machine.ports.push(port)
  return port
}

interface Target { machine: TopologyMachine; port: number }

/** Finds the machine behind a proxy host: the server's match by address, else a container or a host of that name. */
function findTarget(entry: NetworkNPMEntry, machines: TopologyMachine[], proxyHostId: string): Target | undefined {
  if (entry.matched_id) {
    const machine = machines.find((m) => (entry.matched_type === 'host' ? m.kind === 'host' && m.refId === entry.matched_id : m.guest?.id === entry.matched_id))
    if (machine) return { machine, port: entry.forward_port }
  }
  const named = machines.filter((m) => m.kind === 'host' && same(m.name, entry.forward_host))
  if (named.length === 1) return { machine: named[0]!, port: entry.forward_port }
  // A container name only means something on the Docker network of the proxy: its machine goes first.
  const holders = machines.filter((m) => m.containers.some((c) => same(c.name, entry.forward_host)))
  const machine = holders.find((m) => m.settingKeys.includes(proxyHostId)) ?? (holders.length === 1 ? holders[0] : undefined)
  if (!machine) return undefined
  const mappings = machine.containers.find((c) => same(c.name, entry.forward_host))?.port_mappings ?? []
  // The proxy uses the port inside the container; the map shows the one of the machine.
  const mapping = mappings.find((m) => m.container_port === entry.forward_port && m.host_port) ?? mappings.find((m) => m.container_port === entry.forward_port)
  return { machine, port: mapping?.host_port || entry.forward_port }
}

/** A guest keeps its settings when it moves to another node, unlike its id. */
const guestKey = (g: NetworkProxmoxGuestIP): string => `guest:${g.connection_id}:${g.vmid}`

/** What the map says of the ports of a machine, whichever of its keys it was written under. */
export const portSettings = (config: MapConfig, machine: Pick<TopologyMachine, 'settingKeys'>): Record<string, PortSetting> =>
  Object.assign({}, ...[...machine.settingKeys].reverse().map((key) => config.ports[key] ?? {}))

function buildMachines(hosts: NetworkHost[], containers: NetworkContainer[], guests: NetworkProxmoxGuestIP[]): TopologyMachine[] {
  const byHost = new Map<string, NetworkContainer[]>()
  for (const c of containers) byHost.set(c.host_id, [...(byHost.get(c.host_id) ?? []), c])
  const guestRef = (g: NetworkProxmoxGuestIP) => ({ id: g.guest_id, node: g.node, type: g.guest_type, vmid: g.vmid })

  const machines = hosts.map((h): TopologyMachine => {
    const guest = guests.find((g) => g.host_id === h.id)
    const own = (byHost.get(h.id) ?? []).sort((a, b) => byText(a.name, b.name))
    const ips = h.ip_address ? [h.ip_address] : []
    addMissing(ips, guest?.ip_addresses ?? [])
    return {
      id: `host:${h.id}`, kind: 'host', refId: h.id, name: h.name || h.hostname || h.id, status: h.status, ips,
      settingKeys: guest ? [h.id, guestKey(guest)] : [h.id], guest: guest && guestRef(guest), lastSeen: h.last_seen, containers: own, ports: containerPorts(own), routes: [], roles: [],
    }
  })
  // A guest with an agent is already there, as its host.
  const known = new Set(hosts.map((h) => h.id))
  for (const g of guests) {
    if (g.host_id && known.has(g.host_id)) continue
    machines.push({
      id: `guest:${g.guest_id}`, kind: 'guest', refId: g.guest_id, name: g.name || String(g.vmid), status: g.status, ips: g.ip_addresses ?? [],
      settingKeys: [guestKey(g)], guest: guestRef(g), containers: [], ports: [], routes: [], roles: [],
    })
  }
  return machines
}

/** The whole map, from what the agents, Proxmox and the proxy report and from what an administrator wrote. */
export function buildTopology({ hosts, containers, inventory, config }: TopologyInput): Topology {
  const machines = buildMachines(hosts, containers, inventory?.proxmox_guests ?? [])
  const domains: TopologyDomain[] = []
  const machineByKey = (key: string) => machines.find((m) => m.settingKeys.includes(key))

  function addRoute(machine: TopologyMachine, port: TopologyPort, id: string, s: PortSetting, source: RouteSource): TopologyRoute {
    const route: TopologyRoute = {
      id, machineId: machine.id, port: port.port, name: s.name, domains: s.domain ? [s.domain] : [], path: s.path || '/',
      // The sign-in page sits behind the proxy.
      proxy: s.linkToProxy || s.linkToAuthelia, auth: s.linkToAuthelia, internet: s.exposedToInternet, externalPort: s.externalPort || null,
      sources: [source],
    }
    machine.routes.push(route)
    port.route ??= route
    return route
  }

  // Written by hand first: it wins over what is detected on the same port.
  for (const service of config.services) {
    const machine = machineByKey(service.hostId)
    const number = Number(service.internalPort)
    if (!machine || !number) continue
    const port = portOf(machine, number)
    const setting: PortSetting = { ...service, enabled: true }
    port.name ||= service.name
    if (setting.linkToProxy || setting.linkToAuthelia || setting.exposedToInternet) addRoute(machine, port, `manual:${service.id}`, setting, 'manual')
  }
  for (const machine of machines) {
    for (const [number, setting] of Object.entries(portSettings(config, machine))) {
      if (!Number(number) || (!setting.enabled && !machine.ports.some((p) => p.port === Number(number)))) continue
      const linked = setting.linkToProxy || setting.linkToAuthelia || setting.exposedToInternet
      // A setting left on a port that is gone says nothing, unless it draws a route.
      if (!linked && !machine.ports.some((p) => p.port === Number(number))) continue
      const port = portOf(machine, Number(number))
      // A setting is about a number: TCP and UDP alike, but not a port kept inside a container beside it.
      for (const p of machine.ports) {
        if (p.port !== port.port || (p.scope === 'internal') !== (port.scope === 'internal')) continue
        p.name ||= setting.name
        p.hidden = !setting.enabled
      }
      if (linked && !port.hidden && !port.route) addRoute(machine, port, `port:${machine.id}:${number}`, setting, 'config')
    }
  }

  // A setting with a domain speaks for that domain alone; without one, for whatever reaches the port.
  const wholePort = new Set(machines.flatMap((m) => m.routes).filter((r) => !r.domains.length))
  for (const entry of inventory?.npm_hosts ?? []) {
    const names = entry.domain_names ?? []
    const target = findTarget(entry, machines, config.proxy.hostId)
    const line: TopologyDomain = {
      id: `npm:${entry.id}`, domains: names, target: entry.forward_host, port: entry.forward_port, enabled: entry.enabled, machineId: target?.machine.id, sources: ['npm'],
    }
    domains.push(line)
    if (!target || !entry.enabled) continue
    const port = portOf(target.machine, target.port)
    if (port.hidden) continue
    // A port open to the Internet without the proxy stays so when the proxy leads to it too.
    const onPort = target.machine.routes.filter((r) => r.port === port.port && (r.proxy || !r.internet))
    const named = onPort.find((r) => r.domains.some((d) => names.some((n) => same(d, n))))
    // The other names of the same proxy host lead to the same place, by the same way.
    let route = named ?? onPort.find((r) => wholePort.has(r))
    if (route) {
      addMissing(route.domains, names.filter((n) => !route!.domains.some((d) => same(d, n))))
      addMissing(route.sources, ['npm'])
    } else {
      route = addRoute(target.machine, port, `npm:${entry.id}`, { name: port.name, domain: '', path: '/', enabled: true, linkToProxy: true, linkToAuthelia: false, exposedToInternet: false, externalPort: null }, 'npm')
      route.domains = [...names]
      wholePort.add(route)
    }
    line.route = route
    line.sources = route.sources
  }

  for (const machine of machines) {
    sortPorts(machine.ports)
    machine.routes.sort((a, b) => a.port - b.port || byText(a.id, b.id))
    for (const route of machine.routes) {
      if (route.sources.includes('npm') || !route.domains.length) continue
      domains.push({ id: route.id, domains: route.domains, target: machine.name, port: route.port, enabled: true, machineId: machine.id, route, sources: route.sources })
    }
  }
  domains.sort((a, b) => byText(a.domains[0] ?? a.target, b.domains[0] ?? b.target))
  machines.sort((a, b) => b.routes.length - a.routes.length || byText(a.name, b.name))

  return { machines, domains, entries: buildEntries(machines, config, machineByKey) }
}

function buildEntries(machines: TopologyMachine[], config: MapConfig, machineByKey: (key: string) => TopologyMachine | undefined): TopologyEntry[] {
  const routes = machines.flatMap((m) => m.routes)
  const entry = (key: 'proxy' | 'auth', point: EntryPoint): TopologyEntry => {
    const machine = machineByKey(point.hostId)
    machine?.roles.push(key)
    const port = machine && point.portId ? `:${point.portId.split('-')[0]}` : ''
    return { key, label: point.label, detail: machine ? machine.name + port : point.ip, machineId: machine?.id }
  }
  // Roles are set whether or not something goes through them today.
  const proxy = entry('proxy', config.proxy)
  const auth = entry('auth', config.auth)
  return [
    ...(routes.some((r) => r.internet) ? [{ key: 'internet' as const, label: config.internet.label, detail: config.internet.ip }] : []),
    ...(routes.some((r) => r.proxy) ? [proxy] : []),
    ...(routes.some((r) => r.auth) ? [auth] : []),
  ]
}

export type MachineState = 'ok' | 'warning' | 'down' | 'unknown'

/** Hosts and Proxmox guests do not use the same words. */
export function machineState(machine: Pick<TopologyMachine, 'status'>): MachineState {
  switch (machine.status) {
    case 'online': case 'running': return 'ok'
    case 'warning': case 'paused': return 'warning'
    case 'offline': case 'stopped': return 'down'
    default: return 'unknown'
  }
}

export const MACHINE_FILTERS = ['routed', 'internet', 'down'] as const
export type MachineFilter = (typeof MACHINE_FILTERS)[number] | ''

export function filterMachines(machines: TopologyMachine[], search: string, filter: MachineFilter): TopologyMachine[] {
  const words = search.toLowerCase().split(/\s+/).filter(Boolean)
  return machines.filter((m) => {
    if (filter === 'routed' && !m.routes.length) return false
    if (filter === 'internet' && !m.routes.some((r) => r.internet)) return false
    if (filter === 'down' && !['down', 'warning'].includes(machineState(m))) return false
    if (!words.length) return true
    const text = [
      m.name, ...m.ips, m.guest?.node, ...m.containers.flatMap((c) => [c.name, `${c.image}:${c.image_tag}`]),
      ...m.ports.flatMap((p) => [`:${p.port}/${p.protocol}`, p.name]), ...m.routes.flatMap((r) => [r.name, ...r.domains]),
    ].join('\n').toLowerCase()
    return words.every((w) => text.includes(w))
  })
}

/** The lane a route comes in by, in the graph. */
export const laneOf = (route: Pick<TopologyRoute, 'proxy' | 'auth'>): TopologyEntry['key'] => (route.auth ? 'auth' : route.proxy ? 'proxy' : 'internet')

export interface TrafficSample {
  at: number
  rx: number
  tx: number
  /** Bytes per second between the last two measures; null when it cannot be known. */
  rate: { rx: number; tx: number } | null
}

/** Turns the counters of the hosts into rates, one measure after the other. */
export function nextTraffic(previous: Record<string, TrafficSample>, hosts: NetworkHost[]): Record<string, TrafficSample> {
  const next: Record<string, TrafficSample> = {}
  for (const h of hosts) {
    if (!h.network_measured_at) continue
    const before = previous[h.id]
    const at = Date.parse(h.network_measured_at)
    if (before && at <= before.at) {
      // The last rate of a machine that stopped answering says nothing of now.
      next[h.id] = h.status === 'offline' && before.rate ? { ...before, rate: null } : before
      continue
    }
    const [rx, tx] = [h.network_rx_bytes, h.network_tx_bytes]
    // Counters start again from zero when the machine reboots.
    const rate = before && h.status !== 'offline' && rx >= before.rx && tx >= before.tx
      ? { rx: ((rx - before.rx) * 1000) / (at - before.at), tx: ((tx - before.tx) * 1000) / (at - before.at) }
      : null
    next[h.id] = { at, rx, tx, rate }
  }
  return next
}
