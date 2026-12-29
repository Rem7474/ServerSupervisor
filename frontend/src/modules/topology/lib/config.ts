import type { NetworkTopologyConfig } from '../../../types/generated'

/** What an administrator says of the access to one domain, against what is detected. */
export interface AccessOverride {
  internet?: boolean
  auth?: boolean
}

/** What an administrator said about one port of a machine. */
export interface PortSetting {
  name: string
  domain: string
  path: string
  enabled: boolean
  linkToProxy: boolean
  linkToAuthelia: boolean
  exposedToInternet: boolean
  externalPort: number | null
  /** Reached without the proxy, beside what the proxy does. */
  direct: boolean
  /** By domain, in lower case. */
  access?: Record<string, AccessOverride>
}

/** A service declared by hand: the agent does not see it. */
export interface ManualService {
  id: string
  name: string
  domain: string
  path: string
  internalPort: number | null
  externalPort: number | null
  hostId: string
  tags: string
  linkToProxy: boolean
  linkToAuthelia: boolean
  exposedToInternet: boolean
  direct: boolean
}

/** Settings by host, then by port number. */
export type PortSettings = Record<string, Record<string, PortSetting>>

/** An entry point: the machine that plays the role, or a label alone. */
export interface EntryPoint {
  label: string
  ip: string
  hostId: string
  /** "443-tcp", or empty for the machine as a whole. */
  portId: string
}

/** The stored map in a form the page can read and edit. */
export interface MapConfig {
  proxy: EntryPoint
  auth: EntryPoint
  /** The reverse proxy is open to the Internet, and so is every domain it serves but those its access list keeps local. */
  proxyPublic: boolean
  internet: { label: string; ip: string }
  services: ManualService[]
  ports: PortSettings
  /** Part of what is stored could not be read: saving would drop it. */
  damaged: boolean
}

export const defaultPortSetting = (): PortSetting => ({
  name: '', domain: '', path: '/', enabled: true, linkToProxy: false, linkToAuthelia: false, exposedToInternet: false, externalPort: null, direct: false,
})

export const newService = (hostId = ''): ManualService => ({
  id: crypto.randomUUID?.() ?? `svc-${Date.now()}`,
  name: '', domain: '', path: '/', internalPort: null, externalPort: null, hostId, tags: '',
  linkToProxy: true, linkToAuthelia: false, exposedToInternet: false, direct: false,
})

/** Writes a port under the first key of its machine, and forgets what another key said of it. */
export function writePort(map: MapConfig, keys: string[], port: number, setting: PortSetting): void {
  for (const key of keys.slice(1)) delete map.ports[key]?.[port]
  map.ports[keys[0]!] = { ...map.ports[keys[0]!], [port]: setting }
}

export function writeService(map: MapConfig, service: ManualService): void {
  const index = map.services.findIndex((s) => s.id === service.id)
  if (index < 0) map.services.push(service)
  else map.services[index] = service
}

export function dropService(map: MapConfig, id: string): void {
  map.services = map.services.filter((s) => s.id !== id)
}

const isObject = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

/** A stored list; an empty object is how older versions wrote "nothing". */
function parseList(raw: string | undefined): { items: Record<string, unknown>[]; damaged: boolean } {
  if (!raw) return { items: [], damaged: false }
  try {
    const value: unknown = JSON.parse(raw)
    if (Array.isArray(value)) return { items: value.filter(isObject), damaged: false }
    return { items: [], damaged: value !== null && !(isObject(value) && !Object.keys(value).length) }
  } catch {
    return { items: [], damaged: true }
  }
}

/** The defaults when nothing is stored yet. */
export function parseConfig(config: NetworkTopologyConfig | undefined): MapConfig {
  const overrides = parseList(config?.host_overrides)
  const services = parseList(config?.manual_services)
  const ports: PortSettings = {}
  for (const { hostId, ports: list } of overrides.items) {
    if (typeof hostId !== 'string' || !isObject(list)) continue
    ports[hostId] = Object.fromEntries(
      Object.entries(list).filter(([, s]) => isObject(s)).map(([port, s]) => [port, { ...defaultPortSetting(), ...(s as Partial<PortSetting>) }]),
    )
  }
  return {
    proxy: { label: config?.root_label ?? '', ip: config?.root_ip ?? '', hostId: config?.root_host_id ?? '', portId: config?.root_port_id ?? '' },
    auth: { label: config?.authelia_label ?? '', ip: config?.authelia_ip ?? '', hostId: config?.authelia_host_id ?? '', portId: config?.authelia_port_id ?? '' },
    proxyPublic: config?.proxy_public ?? true,
    internet: { label: config?.internet_label ?? '', ip: config?.internet_ip ?? '' },
    services: services.items.map((s) => ({ ...newService(), linkToProxy: false, ...(s as Partial<ManualService>), id: String(s.id ?? '') })),
    ports,
    damaged: overrides.damaged || services.damaged,
  }
}

const isDefault = (setting: PortSetting): boolean => {
  const reference = defaultPortSetting() as unknown as Record<string, unknown>
  return Object.entries(setting).every(([key, value]) => (key === 'access' ? !Object.keys(value ?? {}).length : value === reference[key]))
}

/**
 * The stored form of `map`: what it does not cover (node positions, legacy
 * columns, date of the version read) goes back as it came. Ports left at their
 * defaults are not written.
 */
export function serializeConfig(map: MapConfig, loaded: NetworkTopologyConfig): NetworkTopologyConfig {
  const overrides = Object.entries(map.ports)
    .map(([hostId, ports]) => ({ hostId, ports: Object.fromEntries(Object.entries(ports).filter(([, s]) => !isDefault(s))) }))
    .filter(({ ports }) => Object.keys(ports).length)
  return {
    ...loaded,
    root_label: map.proxy.label.trim(),
    root_ip: map.proxy.ip.trim(),
    root_host_id: map.proxy.hostId,
    root_port_id: map.proxy.hostId ? map.proxy.portId : '',
    authelia_label: map.auth.label.trim(),
    authelia_ip: map.auth.ip.trim(),
    authelia_host_id: map.auth.hostId,
    authelia_port_id: map.auth.hostId ? map.auth.portId : '',
    proxy_public: map.proxyPublic,
    internet_label: map.internet.label.trim(),
    internet_ip: map.internet.ip.trim(),
    host_overrides: JSON.stringify(overrides),
    manual_services: JSON.stringify(map.services),
  }
}
