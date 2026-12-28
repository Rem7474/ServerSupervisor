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
export interface ProxyBase { domain: string; internet: boolean; auth: boolean }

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
  /** For a route of the proxy: the domain each proxy host is known by, and its access with nothing set for it. */
  npm?: ProxyBase[]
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
  /** Where the proxy was found to run. */
  detectedProxy?: TopologyMachine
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

/** The machine the server designates; a linked guest is its host. */
const referred = (machines: TopologyMachine[], type: string | undefined, id: string | undefined): TopologyMachine | undefined =>
  (id ? machines.find((m) => (type === 'host' ? m.kind === 'host' && m.refId === id : m.guest?.id === id)) : undefined)

const holds = (machine: TopologyMachine, name: string): boolean => machine.containers.some((c) => same(c.name, name))

/** Finds the machine behind a proxy host: the server's match, else a container or a host of that name. */
function findTarget(entry: NetworkNPMEntry, machines: TopologyMachine[], proxy: TopologyMachine | undefined): Target | undefined {
  const matched = referred(machines, entry.matched_type, entry.matched_id)
  // A name the DNS answered can also be that of a container: on the Docker network of the proxy, it means the container.
  if (matched && !(entry.matched_by === 'dns' && proxy && holds(proxy, entry.forward_host))) return { machine: matched, port: entry.forward_port }
  const named = machines.filter((m) => m.kind === 'host' && same(m.name, entry.forward_host))
  if (named.length === 1) return { machine: named[0]!, port: entry.forward_port }
  // A container name only means something on the Docker network of the proxy: its machine goes first.
  const holders = machines.filter((m) => holds(m, entry.forward_host))
  const machine = holders.find((m) => m === proxy) ?? (holders.length === 1 ? holders[0] : undefined)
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

/** A way in that a setting or an added port describes. */
interface Declaration {
  id: string
  machine: TopologyMachine
  port: TopologyPort
  setting: PortSetting
  source: RouteSource
  /** Said of what the proxy does. */
  used: boolean
}

/** Null when the setting says nothing of how the port is reached. */
function accessOf(s: PortSetting): Pick<TopologyRoute, 'proxy' | 'auth' | 'internet'> | null {
  // The sign-in page sits behind the proxy. A published domain is reached through it, unless said open without.
  const proxy = !s.direct && (s.linkToProxy || s.linkToAuthelia || (Boolean(s.domain) && !s.exposedToInternet))
  return proxy || s.direct || s.exposedToInternet ? { proxy, auth: !s.direct && s.linkToAuthelia, internet: s.exposedToInternet } : null
}

/** The whole map, from what the agents, Proxmox and the proxy report and from what an administrator wrote. */
export function buildTopology({ hosts, containers, inventory, config }: TopologyInput): Topology {
  const machines = buildMachines(hosts, containers, inventory?.proxmox_guests ?? [])
  const domains: TopologyDomain[] = []
  const declarations: Declaration[] = []
  const machineByKey = (key: string) => machines.find((m) => m.settingKeys.includes(key))

  function addRoute(machine: TopologyMachine, port: TopologyPort, route: Omit<TopologyRoute, 'machineId' | 'port'>): TopologyRoute {
    const added: TopologyRoute = { machineId: machine.id, port: port.port, ...route }
    machine.routes.push(added)
    port.route ??= added
    return added
  }

  // Added by hand first: it wins over a setting left on the same port.
  for (const service of config.services) {
    const machine = machineByKey(service.hostId)
    const number = Number(service.internalPort)
    if (!machine || !number) continue
    const port = portOf(machine, number)
    port.name ||= service.name
    declarations.push({ id: `manual:${service.id}`, machine, port, setting: { ...service, enabled: true }, source: 'manual', used: false })
  }
  const chosenProxy = machineByKey(config.proxy.hostId)
  // Named by nobody, the proxy is where the server finds it: one machine, or none to show.
  const found = [...new Set((inventory?.npm_hosts ?? []).map((e) => referred(machines, e.proxy_type, e.proxy_id)).filter((m) => m !== undefined))]
  const detectedProxy = found.length === 1 ? found[0] : undefined
  // The ports the proxy leads to exist before anything is said of them: a machine without an agent has no other.
  const published = (inventory?.npm_hosts ?? []).map((entry) => {
    const target = findTarget(entry, machines, referred(machines, entry.proxy_type, entry.proxy_id) ?? chosenProxy)
    if (target && entry.enabled) portOf(target.machine, target.port)
    return { entry, target }
  })
  for (const machine of machines) {
    for (const [number, setting] of Object.entries(portSettings(config, machine))) {
      if (!Number(number) || (!setting.enabled && !machine.ports.some((p) => p.port === Number(number)))) continue
      const says = Boolean(accessOf(setting))
      // A setting left on a port that is gone says nothing, unless it draws a route.
      if (!says && !machine.ports.some((p) => p.port === Number(number))) continue
      const port = portOf(machine, Number(number))
      // A setting is about a number: TCP and UDP alike, but not a port kept inside a container beside it.
      for (const p of machine.ports) {
        if (p.port !== port.port || (p.scope === 'internal') !== (port.scope === 'internal')) continue
        p.name ||= setting.name
        p.hidden = !setting.enabled
      }
      if (says && !port.hidden && !declarations.some((d) => d.port === port)) {
        declarations.push({ id: `port:${machine.id}:${number}`, machine, port, setting, source: 'config', used: false })
      }
    }
  }

  for (const { entry, target } of published) {
    const names = entry.domain_names ?? []
    const line: TopologyDomain = {
      id: `npm:${entry.id}`, domains: names, target: entry.forward_host, port: entry.forward_port, enabled: entry.enabled, machineId: target?.machine.id, sources: ['npm'],
    }
    domains.push(line)
    if (!target || !entry.enabled) continue
    const port = portOf(target.machine, target.port)
    if (port.hidden) continue

    // What is said of the port without the proxy left aside; a setting with a domain speaks for that domain alone.
    const said = declarations.filter((d) => d.machine === target.machine && d.port.port === port.port && !d.setting.direct
      && (!d.setting.domain || names.some((n) => same(d.setting.domain, n))))
    const base = { auth: Boolean(entry.forward_auth), internet: config.proxyPublic && !entry.local_only }
    let name = ''
    let externalPort: number | null = null
    const sources: RouteSource[] = []
    for (const d of said) {
      d.used = true
      const access = accessOf(d.setting)
      base.auth ||= Boolean(access?.auth)
      base.internet ||= Boolean(access?.internet)
      name ||= d.setting.name
      externalPort ||= d.setting.externalPort || null
      addMissing(sources, [d.source])
    }
    addMissing(sources, ['npm'])

    const override = portSettings(config, target.machine)[port.port]?.access?.[names[0]?.toLowerCase() ?? '']
    const access = { proxy: true, auth: override?.auth ?? base.auth, internet: override?.internet ?? base.internet }
    name ||= port.name

    // The other names that lead to the same place, by the same way, share the route.
    let route = target.machine.routes.find((r) => r.npm && r.port === port.port && r.auth === access.auth && r.internet === access.internet && r.externalPort === externalPort)
    if (route) {
      addMissing(route.domains, names.filter((n) => !route!.domains.some((d) => same(d, n))))
      route.npm!.push({ domain: names[0] ?? '', ...base })
      addMissing(route.sources, sources)
    } else {
      route = addRoute(target.machine, port, {
        id: `npm:${entry.id}`, name, domains: [...names], path: said[0]?.setting.path || '/', ...access, externalPort, sources, npm: [{ domain: names[0] ?? '', ...base }],
      })
    }
    line.route = route
    line.sources = route.sources
  }

  // What the proxy does not do: a way of its own.
  for (const d of declarations) {
    const access = accessOf(d.setting)
    if (d.used || !access || d.port.hidden) continue
    addRoute(d.machine, d.port, {
      id: d.id, name: d.setting.name, domains: d.setting.domain ? [d.setting.domain] : [], path: d.setting.path || '/', ...access,
      externalPort: d.setting.externalPort || null, sources: [d.source],
    })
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

  return { machines, domains, entries: buildEntries(machines, config, machineByKey, detectedProxy), detectedProxy }
}

function buildEntries(
  machines: TopologyMachine[], config: MapConfig, machineByKey: (key: string) => TopologyMachine | undefined, detectedProxy?: TopologyMachine,
): TopologyEntry[] {
  const routes = machines.flatMap((m) => m.routes)
  const entry = (key: 'proxy' | 'auth', point: EntryPoint): TopologyEntry => {
    // An address written by hand says the proxy is not one of the machines.
    const machine = machineByKey(point.hostId) ?? (key === 'proxy' && !point.hostId && !point.ip ? detectedProxy : undefined)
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

/** The entry point a route comes in by, in the graph; none for one that stays on the network. */
export const laneOf = (route: Pick<TopologyRoute, 'proxy' | 'auth' | 'internet'>): TopologyEntry['key'] | undefined =>
  (route.auth ? 'auth' : route.proxy ? 'proxy' : route.internet ? 'internet' : undefined)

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
