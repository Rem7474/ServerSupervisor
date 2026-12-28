import { describe, expect, it } from 'vitest'
import type { NetworkContainer, NetworkHost, NetworkNPMEntry, NetworkProxmoxGuestIP } from '../../../types/generated'
import { defaultPortSetting, newService, parseConfig, type MapConfig } from './config'
import { bind, container, guest, host, onHost, proxyHost } from './fixtures'
import { buildTopology, filterMachines, machineState, nextTraffic, type TopologyMachine, laneOf } from './topology'

function build(o: { hosts?: NetworkHost[]; containers?: NetworkContainer[]; guests?: NetworkProxmoxGuestIP[]; npm?: NetworkNPMEntry[]; config?: Partial<MapConfig> } = {}) {
  return buildTopology({
    hosts: o.hosts ?? [host('web')], containers: o.containers ?? [],
    inventory: { proxmox_guests: o.guests ?? [], npm_hosts: o.npm ?? [] }, config: { ...parseConfig(undefined), ...o.config },
  })
}
const setting = (o: object) => ({ ...defaultPortSetting(), ...o })
const only = (machines: TopologyMachine[]) => { expect(machines).toHaveLength(1); return machines[0]! }

describe('ports', () => {
  it('counts the IPv4 and IPv6 bindings of a port once', () => {
    const m = only(build({ containers: [container('web', 'app', [bind(80), bind(80, 80, '::')])] }).machines)
    expect(m.ports).toMatchObject([{ key: '80-tcp', scope: 'published', containers: ['app'] }])
  })
  it('keeps the port inside the container when it differs', () => {
    const m = only(build({ containers: [container('web', 'app', [bind(8080, 80), bind(443)])] }).machines)
    expect(m.ports.map((p) => p.inside)).toEqual([[], [80]])
  })
  it('tells a port open on the network from one kept on the machine or inside Docker', () => {
    const m = only(build({ containers: [
      container('web', 'admin', [bind(8080, 8080, '127.0.0.1')]), container('web', 'db', [bind(0, 5432)]), container('web', 'app', [bind(80)]),
    ] }).machines)
    expect(m.ports.map((p) => [p.port, p.scope])).toEqual([[80, 'published'], [8080, 'loopback'], [5432, 'internal']])
  })
  it('keeps a container port apart from the same number on the machine', () => {
    const m = only(build({ containers: [container('web', 'pg', [bind(5432)]), container('web', 'pg-internal', [bind(0, 5432)])] }).machines)
    expect(m.ports.map((p) => p.containers)).toEqual([['pg'], ['pg-internal']])
  })
})

describe('machines', () => {
  it('draws a Proxmox guest with an agent once, as its host', () => {
    const { machines } = build({ guests: [guest('g', { host_id: 'web', ip_addresses: ['10.9.9.9'] }), guest('alone')] })
    expect(machines.map((m) => m.id).sort()).toEqual(['guest:alone', 'host:web'])
    expect(machines.find((m) => m.id === 'host:web')).toMatchObject({ guest: { id: 'g', node: 'pve' }, ips: ['10.0.0.3', '10.9.9.9'] })
  })
  it('keeps the guest whose host is not visible to the account', () => {
    expect(build({ hosts: [], guests: [guest('g', { host_id: 'hidden' })] }).machines.map((m) => m.id)).toEqual(['guest:g'])
  })
  it('reads the states of hosts and guests alike', () => {
    expect(['online', 'running', 'warning', 'offline', 'stopped', 'x'].map((status) => machineState({ status }))).toEqual(['ok', 'ok', 'warning', 'down', 'down', 'unknown'])
  })
})

describe('routes of the proxy', () => {
  it('reaches a supervised host', () => {
    const { machines, entries } = build({ containers: [container('web', 'app', [bind(8080, 80)])], npm: [proxyHost('a.test', '10.0.0.3', 8080, onHost('web'))] })
    expect(only(machines).routes).toMatchObject([{ port: 8080, domains: ['a.test'], proxy: true, internet: true, sources: ['npm'] }])
    expect(only(machines).ports[0]!.route).toBe(only(machines).routes[0])
    expect(entries.map((e) => e.key)).toEqual(['internet', 'proxy'])
  })
  it('follows a guest to its host', () => {
    const { machines } = build({ guests: [guest('g', { host_id: 'web' })], npm: [proxyHost('a.test', '10.9.9.9', 80, { matched_type: 'proxmox_guest', matched_id: 'g' })] })
    expect(only(machines)).toMatchObject({ id: 'host:web', routes: [{ port: 80 }] })
  })
  it('finds a container by name and shows the port of the machine', () => {
    const { machines } = build({ containers: [container('web', 'Wiki', [bind(3001, 3000)])], npm: [proxyHost('w.test', 'wiki', 3000)] })
    expect(only(machines).routes).toMatchObject([{ port: 3001 }])
  })
  it('does not guess between two containers of the same name, unless one runs beside the proxy', () => {
    const o = { hosts: [host('a'), host('b')], containers: [container('a', 'app', [bind(80)]), container('b', 'app', [bind(80)])], npm: [proxyHost('x.test', 'app', 80)] }
    expect(build(o).domains[0]!.machineId).toBeUndefined()
    const proxy = { label: '', ip: '', hostId: 'b', portId: '' }
    expect(build({ ...o, config: { proxy } }).domains[0]!.machineId).toBe('host:b')
  })
  it('lists a domain that leads nowhere known, and a disabled one, without drawing them', () => {
    const { machines, domains } = build({ npm: [proxyHost('lost.test', '10.1.1.1', 80), proxyHost('off.test', '10.0.0.3', 80, { ...onHost('web'), enabled: false })] })
    expect(only(machines).routes).toEqual([])
    expect(domains).toMatchObject([{ domains: ['lost.test'], machineId: undefined }, { domains: ['off.test'], enabled: false, machineId: 'host:web' }])
  })
  it('keeps two proxy instances that number their hosts alike apart', () => {
    const { domains } = build({ npm: [proxyHost('a.test', '10.0.0.3', 80, onHost('web')), proxyHost('b.test', '10.0.0.3', 81, onHost('web'))] })
    expect(new Set(domains.map((d) => d.id)).size).toBe(2)
  })
})

describe('what an administrator wrote', () => {
  const npm = [proxyHost('a.test', '10.0.0.3', 80, onHost('web'))]
  const containers = [container('web', 'app', [bind(80)])]

  it('adds to what the proxy reports instead of drawing the port twice', () => {
    const { machines, domains } = build({ containers, npm, config: { ports: { web: { 80: setting({ name: 'Shop', domain: 'A.test', linkToAuthelia: true, exposedToInternet: true, externalPort: 443 }) } } } })
    expect(only(machines).routes).toMatchObject([{ name: 'Shop', proxy: true, auth: true, internet: true, externalPort: 443, sources: ['config', 'npm'] }])
    expect(domains).toHaveLength(1)
  })
  it('does not lend the sign-in page of one domain to another on the same port', () => {
    const { machines } = build({ containers, npm: [...npm, proxyHost('b.test', '10.0.0.3', 80, onHost('web'))], config: { ports: { web: { 80: setting({ domain: 'a.test', linkToAuthelia: true }) } } } })
    expect(only(machines).routes.map((r) => [r.domains, r.auth]).sort()).toEqual([[['a.test'], true], [['b.test'], false]])
  })
  it('applies a setting without a domain to all those that reach the port', () => {
    const { machines } = build({ containers, npm: [...npm, proxyHost('b.test', '10.0.0.3', 80, onHost('web'))], config: { ports: { web: { 80: setting({ linkToAuthelia: true }) } } } })
    expect(only(machines).routes).toMatchObject([{ domains: ['a.test', 'b.test'], auth: true }])
  })
  it('opens the route of the proxy to the Internet rather than drawing another', () => {
    const { machines } = build({ containers, npm, config: { ports: { web: { 80: setting({ exposedToInternet: true }) } } } })
    expect(only(machines).routes).toMatchObject([{ proxy: true, internet: true, domains: ['a.test'] }])
  })
  it('lets what is said of a domain win over what its port declares', () => {
    const both = [...npm, proxyHost('B.test', '10.0.0.3', 80, onHost('web'))]
    const { machines } = build({ containers, npm: both, config: { proxyPublic: false, ports: { web: { 80: setting({ linkToAuthelia: true, access: { 'b.test': { auth: false, internet: true } } }) } } } })
    expect(only(machines).routes.map((r) => [r.domains, r.auth, r.internet]).sort()).toEqual([[['B.test'], false, true], [['a.test'], true, false]])
  })
  it('keeps a direct access without a domain off the lanes of the graph', () => {
    const { machines, entries } = build({ containers, config: { ports: { web: { 80: setting({ direct: true }) } } } })
    expect(only(machines).routes).toMatchObject([{ proxy: false, internet: false }])
    expect(only(machines).routes.map(laneOf)).toEqual([undefined])
    expect(entries).toEqual([])
  })
  it('still shows a port as open without the proxy when the proxy leads to it too', () => {
    const { machines, entries } = build({ containers, npm, config: { ports: { web: { 80: setting({ direct: true, exposedToInternet: true }) } } } })
    expect(only(machines).routes.map((r) => [r.internet, r.proxy]).sort()).toEqual([[true, false], [true, true]])
    expect(entries.map((e) => e.key)).toEqual(['internet', 'proxy'])
  })
  it('hides a port, its domain staying in the list', () => {
    const { machines, domains } = build({ containers, npm, config: { ports: { web: { 80: setting({ enabled: false }) } } } })
    expect(only(machines)).toMatchObject({ routes: [], ports: [{ hidden: true }] })
    expect(domains).toMatchObject([{ machineId: 'host:web' }])
  })
  it('applies a setting to every protocol of the port, not to the same number inside a container', () => {
    const dns = [container('web', 'dns', [bind(53), bind(53, 53, '0.0.0.0', 'udp')]), container('web', 'other', [bind(0, 53)])]
    const { machines } = build({ containers: dns, config: { ports: { web: { 53: setting({ name: 'DNS', enabled: false }) } } } })
    expect(only(machines).ports.map((p) => [p.key, p.name, p.hidden])).toEqual([['53-tcp', 'DNS', true], ['53-udp', 'DNS', true], ['internal-53-tcp', '', false]])
  })
  it('draws a manual service on a port the agent does not see', () => {
    const service = { ...newService('web'), name: 'NAS', domain: 'nas.test', internalPort: 5001 }
    const { machines, domains } = build({ config: { services: [service] } })
    expect(only(machines)).toMatchObject({ ports: [{ port: 5001, scope: 'declared' }], routes: [{ name: 'NAS', sources: ['manual'] }] })
    expect(domains).toMatchObject([{ domains: ['nas.test'], sources: ['manual'] }])
  })
  it('ignores a plain setting left on a port that is gone', () => {
    expect(only(build({ config: { ports: { web: { 99: setting({ name: 'old' }) } } } }).machines).ports).toEqual([])
  })
  it('names the machine and the port of an entry point, or its label alone when the machine is gone', () => {
    const at = (hostId: string) => build({ npm, config: { proxy: { label: 'NPM', ip: '1.2.3.4', hostId, portId: '443-tcp' } } })
    const proxyEntry = (hostId: string) => at(hostId).entries.find((e) => e.key === 'proxy')
    expect(proxyEntry('web')).toMatchObject({ label: 'NPM', detail: 'web:443', machineId: 'host:web' })
    expect(at('web').machines[0]!.roles).toEqual(['proxy'])
    expect(proxyEntry('gone')).toMatchObject({ detail: '1.2.3.4', machineId: undefined })
  })
})

describe('what is found without being told', () => {
  const containers = [container('web', 'app', [bind(80)])]
  const onProxy: Partial<NetworkNPMEntry> = { ...onHost('web'), proxy_type: 'host', proxy_id: 'edge' }
  const two = [host('web'), host('edge')]

  it('takes the authentication the proxy asks for, unless said otherwise for the domain', () => {
    const npm = [proxyHost('a.test', '10.0.0.3', 80, { ...onHost('web'), forward_auth: true })]
    expect(only(build({ containers, npm }).machines).routes[0]).toMatchObject({ auth: true })
    const said = build({ containers, npm, config: { ports: { web: { 80: setting({ access: { 'a.test': { auth: false } } }) } } } })
    expect(only(said.machines).routes[0]).toMatchObject({ auth: false })
  })
  it('opens every domain of a public proxy, and nothing it does not serve', () => {
    const npm = [proxyHost('a.test', '10.0.0.3', 80, onHost('web'))]
    const { machines, entries } = build({ containers: [container('web', 'app', [bind(80), bind(81)])], npm, config: { proxyPublic: true, ports: { web: { 81: setting({ linkToProxy: true }) } } } })
    expect(only(machines).routes.map((r) => [r.port, r.internet])).toEqual([[80, true], [81, false]])
    expect(entries.map((e) => e.key)).toEqual(['internet', 'proxy'])
  })
  it('opens an active domain to the Internet with nothing set, unless the proxy or an administrator says otherwise', () => {
    const active = proxyHost('a.test', '10.0.0.3', 80, onHost('web'))
    const route = (o: Partial<NetworkNPMEntry> = {}, config: Partial<MapConfig> = {}) => build({ containers, npm: [{ ...active, ...o }], config }).machines[0]!.routes[0]
    const said = (internet: boolean): Partial<MapConfig> => ({ ports: { web: { 80: setting({ access: { 'a.test': { internet } } }) } } })

    expect(route()).toMatchObject({ proxy: true, internet: true })
    expect(route({ enabled: false })).toBeUndefined()
    expect(route({}, said(false))).toMatchObject({ internet: false })
    expect(route({}, { proxyPublic: false })).toMatchObject({ internet: false })
    // An access list that only lets local addresses in: still through the proxy.
    expect(route({ local_only: true })).toMatchObject({ proxy: true, internet: false })
    expect(route({ local_only: true }, said(true))).toMatchObject({ internet: true })
  })
  it('shows the proxy where it was found, a choice or an address written by hand winning', () => {
    const npm = [proxyHost('a.test', '10.0.0.3', 80, onProxy)]
    const found = build({ hosts: two, containers, npm })
    expect(found.entries.find((e) => e.key === 'proxy')).toMatchObject({ detail: 'edge', machineId: 'host:edge' })
    expect(found.machines.find((m) => m.name === 'edge')!.roles).toEqual(['proxy'])
    const chosen = build({ hosts: two, containers, npm, config: { proxy: { label: '', ip: '', hostId: 'web', portId: '' } } })
    expect(chosen.entries.find((e) => e.key === 'proxy')).toMatchObject({ machineId: 'host:web' })
    const written = build({ hosts: two, containers, npm, config: { proxy: { label: '', ip: '192.0.2.1', hostId: '', portId: '' } } })
    expect(written.entries.find((e) => e.key === 'proxy')).toMatchObject({ detail: '192.0.2.1', machineId: undefined })
  })
  it('reads a name the DNS answered as the container of the proxy that carries it', () => {
    const inside = [container('edge', 'app', [bind(8080, 80)]), container('web', 'other', [bind(80)])]
    const npm = [proxyHost('a.test', 'app', 80, { ...onProxy, matched_by: 'dns' })]
    const { domains } = build({ hosts: two, containers: inside, npm })
    expect(domains[0]).toMatchObject({ machineId: 'host:edge', route: { port: 8080 } })
    // An address or a host name leaves no such doubt.
    const sure = build({ hosts: two, containers: inside, npm: [proxyHost('a.test', 'app', 80, { ...onProxy, matched_by: 'name' })] })
    expect(sure.domains[0]).toMatchObject({ machineId: 'host:web' })
  })
})

describe('a guest without an agent', () => {
  it('names and hides a port that only the proxy knows', () => {
    const npm = [proxyHost('shop.test', '10.0.7.70', 3000, { matched_type: 'proxmox_guest', matched_id: 'g' })]
    const guests = [guest('g', { vmid: 700, ip_addresses: ['10.0.7.70'] })]
    const named = build({ hosts: [], guests, npm, config: { ports: { 'guest:c:700': { 3000: setting({ name: 'Shop' }) } } } })
    expect(only(named.machines).routes).toMatchObject([{ name: 'Shop', domains: ['shop.test'], sources: ['npm'] }])
    const hidden = build({ hosts: [], guests, npm, config: { ports: { 'guest:c:700': { 3000: setting({ enabled: false }) } } } })
    expect(only(hidden.machines)).toMatchObject({ routes: [], ports: [{ port: 3000, hidden: true }] })
  })

  const guests = [guest('g', { vmid: 700, ip_addresses: ['10.0.7.70'] })]
  const key = 'guest:c:700'

  it('takes its port settings, its added ports and the roles', () => {
    const { machines } = build({
      hosts: [], guests,
      config: { ports: { [key]: { 3000: setting({ name: 'Site', linkToProxy: true, exposedToInternet: true }) } }, services: [{ ...newService(key), name: 'SSH', internalPort: 22, linkToProxy: false }], proxy: { label: '', ip: '', hostId: key, portId: '' } },
    })
    expect(only(machines).ports.map((p) => [p.port, p.name])).toEqual([[22, 'SSH'], [3000, 'Site']])
    expect(only(machines)).toMatchObject({ routes: [{ port: 3000, internet: true }], roles: ['proxy'] })
  })
  it('keeps them once it has an agent, the settings of the host winning', () => {
    const { machines } = build({
      guests: [guest('g', { vmid: 700, host_id: 'web' })], containers: [container('web', 'app', [bind(80), bind(81)])],
      config: { ports: { [key]: { 80: setting({ name: 'old' }), 81: setting({ name: 'kept' }) }, web: { 80: setting({ name: 'new' }) } } },
    })
    expect(only(machines).ports.map((p) => p.name)).toEqual(['new', 'kept'])
  })
})

describe('filterMachines', () => {
  const { machines } = build({
    hosts: [host('web', { ip_address: '10.0.0.3' }), host('db', { status: 'offline', ip_address: '10.0.7.2' })],
    containers: [container('web', 'app', [bind(8080)], { image: 'ghcr.io/x/shop' }), container('db', 'pg', [bind(5432)])],
    npm: [proxyHost('shop.test', '10.0.0.3', 8080, onHost('web'))],
    config: { ports: { db: { 5432: setting({ exposedToInternet: true }) } } },
  })
  const names = (search: string, filter: Parameters<typeof filterMachines>[2] = '') => filterMachines(machines, search, filter).map((m) => m.name)
  it.each([['shop.test', ['web']], ['x/shop', ['web']], [':5432', ['db']], ['10.0.7', ['db']], ['WEB 8080', ['web']], ['web pg', []]])('finds %j', (search, found) => {
    expect(names(search)).toEqual(found)
  })
  it('filters by exposure and by state', () => {
    expect(names('', 'internet')).toEqual(['db', 'web'])
    expect(names('', 'down')).toEqual(['db'])
    expect(names('', 'routed')).toEqual(['db', 'web'])
  })
})

describe('nextTraffic', () => {
  const at = (seconds: number, rx: number) => [host('web', { network_measured_at: new Date(seconds * 1000).toISOString(), network_rx_bytes: rx, network_tx_bytes: 0 })]
  it('gives a rate from the second measure on, whatever is pushed in between', () => {
    const first = nextTraffic({}, at(100, 1000))
    expect(first.web!.rate).toBeNull()
    const second = nextTraffic(first, at(130, 4000))
    expect(second.web!.rate).toEqual({ rx: 100, tx: 0 })
    expect(nextTraffic(second, at(130, 4000)).web).toBe(second.web)
  })
  it('forgets the rate of a host that went offline', () => {
    const known = nextTraffic(nextTraffic({}, at(100, 0)), at(130, 3000))
    expect(nextTraffic(known, at(130, 3000).map((h) => ({ ...h, status: 'offline' }))).web!.rate).toBeNull()
  })
  it('gives none when the counters went back, or without a dated measure', () => {
    expect(nextTraffic(nextTraffic({}, at(100, 1000)), at(130, 5)).web!.rate).toBeNull()
    expect(nextTraffic({}, [host('web')])).toEqual({})
  })
})
