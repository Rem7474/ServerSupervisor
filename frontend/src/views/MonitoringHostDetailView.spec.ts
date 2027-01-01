import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { setLocale } from '../i18n'
import type { NPMProxyHostEnriched } from '../types/npm'

const { getUptimeProbe, getUptimeHistory, getUptimeStats, getUptimeHistoryBuckets, getSSLCertificate, getSSLCertificateHistory } = vi.hoisted(() => ({
  getUptimeProbe: vi.fn(),
  getUptimeHistory: vi.fn(),
  getUptimeStats: vi.fn(),
  getUptimeHistoryBuckets: vi.fn(),
  getSSLCertificate: vi.fn(),
  getSSLCertificateHistory: vi.fn(),
}))

const route = vi.hoisted(() => ({ path: '/monitoring/host/proxy-1', params: { id: 'proxy-1' }, query: {} as Record<string, string>, hash: '' }))

const { listAllProxyHosts, updateProxyHost, addToast } = vi.hoisted(() => ({
  listAllProxyHosts: vi.fn(),
  updateProxyHost: vi.fn(),
  addToast: vi.fn(),
}))

vi.mock('../composables/useGlobalToast', () => ({ addToast }))

vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => ({ replace: vi.fn(async ({ query }) => { route.query = query }) }),
}))

vi.mock('../modules/monitoring/public', () => ({ useDownSince: () => ({ value: {} }) }))

vi.mock('../api/npm', () => ({
  npmApi: { listAllProxyHosts, updateProxyHost },
}))

vi.mock('../api', () => ({
  default: { getUptimeProbe, getUptimeHistory, getUptimeStats, getUptimeHistoryBuckets, getSSLCertificate, getSSLCertificateHistory },
  getApiErrorMessage: (e: unknown) => String(e),
  isApiAbort: () => false,
}))

import MonitoringHostDetailView from './MonitoringHostDetailView.vue'
import MonitoringSectionSkeleton from '../components/monitoring/MonitoringSectionSkeleton.vue'
import { signIn } from '../shared/auth/testing'

function makeHost(overrides: Partial<NPMProxyHostEnriched> = {}): NPMProxyHostEnriched {
  return {
    id: 'proxy-1',
    connection_id: 'conn-1',
    npm_id: 1,
    domain_names: ['app.example.com'],
    forward_host: '10.0.0.5',
    forward_port: 8080,
    ssl_enabled: false,
    npm_enabled: true,
    monitoring_enabled: true,
    uptime_monitoring_enabled: true,
    ssl_monitoring_enabled: false,
    last_seen_at: '2026-08-14T00:00:00Z',
    created_at: '2026-08-14T00:00:00Z',
    updated_at: '2026-08-14T00:00:00Z',
    connection_name: 'main',
    monitors: [{ domain: 'app.example.com', uptime_probe_id: overrides.uptime_probe_id, ssl_certificate_id: overrides.ssl_certificate_id }],
    ...overrides,
  } as NPMProxyHostEnriched
}

beforeEach(() => {
  setLocale('fr')
  signIn('admin')
})

describe('MonitoringHostDetailView — auto-refresh', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    listAllProxyHosts.mockResolvedValue({ data: { proxy_hosts: [makeHost({ uptime_probe_id: 'probe-1' })] } })
    getUptimeProbe.mockResolvedValue({ data: { id: 'probe-1', last_status: 'up', consecutive_failures: 0 } })
    getUptimeHistory.mockResolvedValue({ data: { results: [] } })
    getUptimeStats.mockResolvedValue({ data: { uptime_percent: 100, successful_checks: 1, total_checks: 1, avg_latency_ms: 10, p95_latency_ms: 10 } })
    getUptimeHistoryBuckets.mockResolvedValue({ data: { buckets: [] } })
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.clearAllMocks()
  })

  it('fetches the probe again on the next auto-refresh tick (PROBE_REFRESH_SEC)', async () => {
    const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {})
    const warnSpy = vi.spyOn(console, 'warn').mockImplementation(() => {})

    const wrapper = mount(MonitoringHostDetailView, {
      global: { stubs: { 'router-link': true } },
    })

    await flushPromises() // useMonitoringHostDetail's load()
    await flushPromises() // UptimeDetailSection's onMounted fetchAll()

    expect(getUptimeProbe).toHaveBeenCalledTimes(1)

    await vi.advanceTimersByTimeAsync(30_000) // PROBE_REFRESH_SEC
    await flushPromises()

    expect(getUptimeProbe).toHaveBeenCalledTimes(2)
    wrapper.unmount()
    errorSpy.mockRestore()
    warnSpy.mockRestore()
  })
})

function mountView() {
  return mount(MonitoringHostDetailView, { global: { stubs: { RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' }, UptimeDetailSection: true, SslDetailSection: true } } })
}

async function mountWith(overrides: Partial<NPMProxyHostEnriched>) {
  listAllProxyHosts.mockResolvedValue({ data: { proxy_hosts: [makeHost(overrides)] } })
  const wrapper = mountView()
  await flushPromises()
  return wrapper
}

const part = (wrapper: ReturnType<typeof mountView>, kind: 'probe' | 'cert') => wrapper.find(`[data-test="part-${kind}"]`)
const switchOf = (wrapper: ReturnType<typeof mountView>, kind: 'probe' | 'cert') =>
  part(wrapper, kind).find<HTMLInputElement>('input[role="switch"]')

const neverTracked: Partial<NPMProxyHostEnriched> = {
  ssl_enabled: true,
  monitoring_enabled: false,
  uptime_monitoring_enabled: false,
}

describe('MonitoringHostDetailView — both parts', () => {
  afterEach(() => {
    vi.clearAllMocks()
  })

  it('offers to turn on each part that was never monitored', async () => {
    const wrapper = await mountWith(neverTracked)

    expect(part(wrapper, 'probe').text()).toContain('Disponibilité non suivie')
    expect(part(wrapper, 'cert').text()).toContain('Certificat non suivi')
    expect(wrapper.findAll('button').filter((b) => b.text() === 'Activer le suivi')).toHaveLength(2)
    expect(switchOf(wrapper, 'probe').element.checked).toBe(false)
    expect(switchOf(wrapper, 'probe').element.disabled).toBe(false)
    expect(wrapper.find('[data-test="refresh-bar"]').exists()).toBe(false)
  })

  it('keeps the section of a part that is switched off but has a record', async () => {
    const wrapper = await mountWith({ ssl_enabled: true, uptime_monitoring_enabled: false, uptime_probe_id: 'probe-1' })

    expect(part(wrapper, 'probe').find('uptime-detail-section-stub').exists()).toBe(true)
    expect(switchOf(wrapper, 'probe').element.checked).toBe(false)
    expect(wrapper.findAll('[data-test="refresh-bar"]')).toHaveLength(1)
  })

  it('says an HTTP domain has no certificate and locks its switch', async () => {
    const wrapper = await mountWith({ ssl_enabled: false })

    expect(part(wrapper, 'cert').text()).toContain('Pas de certificat')
    expect(part(wrapper, 'cert').find('button').exists()).toBe(false)
    expect(switchOf(wrapper, 'cert').element.disabled).toBe(true)
    expect(switchOf(wrapper, 'probe').element.disabled).toBe(false)
  })

  it('locks everything and says why when the domain is disabled in NPM', async () => {
    const wrapper = await mountWith({ ...neverTracked, npm_enabled: false })

    expect(wrapper.find('[data-test="npm-disabled"]').exists()).toBe(true)
    expect(switchOf(wrapper, 'probe').element.disabled).toBe(true)
    expect(switchOf(wrapper, 'cert').element.disabled).toBe(true)
    expect(wrapper.findAll('button').filter((b) => b.text() === 'Activer le suivi')).toHaveLength(0)
  })

  it('offers no change to an account without the NPM right', async () => {
    signIn('viewer')
    const wrapper = await mountWith(neverTracked)

    expect(switchOf(wrapper, 'probe').element.disabled).toBe(true)
    expect(wrapper.findAll('button').filter((b) => b.text() === 'Activer le suivi')).toHaveLength(0)
    expect(wrapper.find('[data-test="npm-disabled"]').exists()).toBe(false)
  })

  it('turns a part on from its empty state and shows the new record', async () => {
    const wrapper = await mountWith(neverTracked)
    updateProxyHost.mockResolvedValue({
      data: makeHost({ ssl_enabled: true, uptime_monitoring_enabled: true, uptime_probe_id: 'probe-new' }),
    })

    await part(wrapper, 'probe').find('button').trigger('click')
    await flushPromises()

    expect(updateProxyHost).toHaveBeenCalledWith('proxy-1', { uptime_monitoring_enabled: true })
    expect(part(wrapper, 'probe').find('uptime-detail-section-stub').attributes('probe-id') ?? part(wrapper, 'probe').find('uptime-detail-section-stub').attributes('probeid')).toBe('probe-new')
    expect(switchOf(wrapper, 'probe').element.checked).toBe(true)
  })

  it('puts the switch back and says why when saving fails', async () => {
    const wrapper = await mountWith({ uptime_probe_id: 'probe-1' })
    let fail: (e: Error) => void = () => {}
    updateProxyHost.mockReturnValue(new Promise((_, reject) => { fail = reject }))

    await switchOf(wrapper, 'probe').setValue(false)

    // While saving: nothing else can be switched.
    expect(switchOf(wrapper, 'probe').element.disabled).toBe(true)
    expect(part(wrapper, 'probe').find('.spinner-border').exists()).toBe(true)

    fail(new Error('refused'))
    await flushPromises()

    expect(switchOf(wrapper, 'probe').element.checked).toBe(true)
    expect(switchOf(wrapper, 'probe').element.disabled).toBe(false)
    expect(addToast).toHaveBeenCalledWith(expect.any(String), 'error')
  })

  describe('with several domains', () => {
    afterEach(() => { route.query = {} })

    const domains = ['app.example.com', 'example.org', 'new.example.com', '*.example.net']
    const several = (over: Partial<NPMProxyHostEnriched> = {}) => mountWith({
      domain_names: domains,
      ssl_enabled: true,
      ssl_monitoring_enabled: true,
      monitors: [
        { domain: domains[0], uptime_probe_id: 'probe-1', uptime_status: 'up', ssl_certificate_id: 'cert-1', ssl_days_remaining: 60 },
        { domain: domains[1], uptime_probe_id: 'probe-2', uptime_status: 'down', ssl_certificate_id: 'cert-2', ssl_error: 'mismatch' },
        { domain: domains[2] },
        { domain: domains[3] },
      ],
      ...over,
    })
    const others = (wrapper: ReturnType<typeof mountView>) => wrapper.findAll('[data-test="other-domains"] a').map((a) => [a.text(), a.attributes('title'), a.attributes('href')])
    const openOn = (domain: string, over = {}) => { route.query = { domain }; return several(over) }
    const shown = (wrapper: ReturnType<typeof mountView>) => ['uptime', 'ssl'].map((kind) => {
      const stub = wrapper.find(`${kind}-detail-section-stub`)
      return stub.exists() ? stub.attributes(kind === 'uptime' ? 'probeid' : 'certid') ?? stub.attributes(kind === 'uptime' ? 'probe-id' : 'cert-id') : ''
    })

    it('is the page of the domain of the address, and leads to the others with their state', async () => {
      const wrapper = await openOn('app.example.com')

      expect(wrapper.find('h1').text()).toBe('app.example.com')
      expect(shown(wrapper)).toEqual(['probe-1', 'cert-1'])
      expect(others(wrapper)).toEqual([
        ['example.org', 'En panne', '/monitoring/host/proxy-1?domain=example.org'],
        ['new.example.com', 'Non suivi', '/monitoring/host/proxy-1?domain=new.example.com'],
        ['*.example.net', 'Non suivi', '/monitoring/host/proxy-1?domain=*.example.net'],
      ])
      expect(part(wrapper, 'probe').text()).toContain('Commun aux 4 domaines')
    })

    it('opens on the domain with a problem when the address names none, and stays there once switched off', async () => {
      const wrapper = await several()
      expect(wrapper.find('h1').text()).toBe('example.org')
      expect(others(wrapper)[0]!.slice(0, 2)).toEqual(['app.example.com', 'Tout va bien'])

      const off = wrapper.vm as unknown as { host: NPMProxyHostEnriched }
      updateProxyHost.mockResolvedValue({ data: { ...off.host, uptime_monitoring_enabled: false, ssl_monitoring_enabled: false } })
      await switchOf(wrapper, 'probe').setValue(false)
      await flushPromises()

      expect(wrapper.find('h1').text()).toBe('example.org')
      expect(others(wrapper)[0]!.slice(0, 2)).toEqual(['app.example.com', 'Non suivi'])
    })

    it('tells a certificate to check from an outage', async () => {
      const wrapper = await openOn('app.example.com', { uptime_monitoring_enabled: false })
      expect(others(wrapper)[0]!.slice(0, 2)).toEqual(['example.org', 'Certificat à vérifier'])
    })

    it('says why a domain has no details, without a button that would do nothing', async () => {
      expect(part(await openOn('new.example.com'), 'probe').text()).toContain('Première vérification à venir')
      const wildcard = await openOn('*.example.net')
      expect(part(wildcard, 'cert').text()).toContain('*.example.net couvre plusieurs adresses')
      expect(wildcard.findAll('button').filter((b) => b.text() === 'Activer le suivi')).toHaveLength(0)
    })
  })

  it('mentions no other domain when there is none', async () => {
    const wrapper = await mountWith({ uptime_probe_id: 'probe-1' })
    expect(wrapper.find('[data-test="other-domains"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="shared-switch"]').exists()).toBe(false)
  })

  it('shows a translated error when the host is not found', async () => {
    listAllProxyHosts.mockResolvedValue({ data: { proxy_hosts: [] } })
    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.find('.alert-danger').exists()).toBe(true)
  })
})

describe('MonitoringHostDetailView — loading', () => {
  it('shows the shape of both sections until the host is known', () => {
    listAllProxyHosts.mockReturnValue(new Promise(() => {}))
    const wrapper = mount(MonitoringHostDetailView, { global: { stubs: { RouterLink: true } } })

    const sections = wrapper.findAllComponents(MonitoringSectionSkeleton)
    expect(sections.map((c) => [c.props('kind'), c.props('compact')])).toEqual([['probe', true], ['cert', true]])
    expect(wrapper.find('h1').text()).toBe('')
  })
})
