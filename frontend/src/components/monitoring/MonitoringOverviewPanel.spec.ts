import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { setLocale } from '../../i18n'
import type { UptimeProbe, SSLCertificate } from '../../types/generated'
import { signIn } from '../../shared/auth/testing'
import { onPhone, openRowMenu } from '../../shared/ui/testing'
import api from '../../api'

vi.mock('vue-router', () => ({
  useRoute: () => ({ path: '/', query: {} }),
  useRouter: () => ({ replace: vi.fn() }),
}))

const RouterLinkStub = { props: ['to'], template: '<a :href="to"><slot /></a>' }

const probeFixture: UptimeProbe = {
  id: 'probe-1', name: 'API prod', type: 'http', target: 'https://api.example.com',
  interval_sec: 60, timeout_sec: 10, expected_status: 200, expected_body_regex: '',
  follow_redirects: true, verify_tls: true, enabled: true, slo_target: 99.9, last_status: 'up',
  consecutive_failures: 0, created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z',
  npm_proxy_host_id: 'npm-1', npm_proxy_host_domain: 'api.example.com',
}

const certFixture: SSLCertificate = {
  id: 'cert-1', name: 'api.example.com', host: 'api.example.com', port: 443,
  enabled: true, days_remaining: 42, created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z',
  npm_proxy_host_id: 'npm-1', npm_proxy_host_domain: 'api.example.com',
}

vi.mock('../../api', () => ({
  default: {
    getUptimeProbes: vi.fn(async () => ({ data: { probes: [probeFixture] } })),
    getUptimeStats: vi.fn(async () => ({ data: { uptime_percent: 99.9 } })),
    getUptimeHistory: vi.fn(async () => ({ data: { results: [] } })),
    getSSLCertificates: vi.fn(async () => ({ data: { certificates: [certFixture] } })),
  },
}))

vi.mock('../../modules/monitoring/public', () => ({ useDownSince: () => ({ value: {} }) }))

import MonitoringOverviewPanel from './MonitoringOverviewPanel.vue'

async function mountPanel() {
  setActivePinia(createPinia())
  signIn('admin')
  const wrapper = mount(MonitoringOverviewPanel, {
    global: { stubs: { 'router-link': RouterLinkStub, RouterLink: RouterLinkStub } },
  })
  await flushPromises()
  return wrapper
}

describe('MonitoringOverviewPanel (characterization)', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setLocale('fr')
  })
  afterEach(() => vi.unstubAllGlobals())

  it('merges the probe and cert sharing an npm_proxy_host_id into one row', async () => {
    const wrapper = await mountPanel()
    expect(wrapper.text()).toContain('api.example.com')
  })

  it('shows figures equal to the rows their click lists, counting nothing switched off', async () => {
    const probeOf = (id: string, over: Partial<UptimeProbe>): UptimeProbe =>
      ({ ...probeFixture, id, name: id, npm_proxy_host_id: undefined, npm_proxy_host_domain: undefined, ...over })
    const certOf = (id: string, over: Partial<SSLCertificate>): SSLCertificate =>
      ({ ...certFixture, id, name: id, npm_proxy_host_id: undefined, npm_proxy_host_domain: undefined, ...over })
    vi.mocked(api.getUptimeProbes).mockResolvedValueOnce({ data: { probes: [
      probeOf('down-on', { last_status: 'down' }),
      probeOf('down-off', { last_status: 'down', enabled: false }),
    ] } } as never)
    vi.mocked(api.getSSLCertificates).mockResolvedValueOnce({ data: { certificates: [
      certOf('thirty', { days_remaining: 30 }),
      certOf('broken', { days_remaining: 200, last_error: 'mismatch' }),
      certOf('later', { days_remaining: 31 }),
      certOf('expired-off', { days_remaining: -3, enabled: false }),
    ] } } as never)
    const wrapper = await mountPanel()
    const figure = (index: number) => wrapper.findAll('a.card-link')[index]!
    const listed = () => wrapper.findAll('tbody tr router-link, tbody tr a').map((a) => a.text())

    expect(figure(0).get('.h2').text()).toBe('1')
    await figure(0).trigger('click')
    expect(listed()).toEqual(['down-on'])

    expect(figure(1).get('.h2').text()).toBe('2')
    await figure(1).trigger('click')
    expect(listed().sort()).toEqual(['broken', 'thirty'])
  })

  it('editing the probe opens the probe form (incl. HTTP-only fields) with associated labels', async () => {
    const wrapper = await mountPanel()
    ;(await openRowMenu(wrapper, 'api.example.com')).get('Modifier la sonde')!.click()
    await flushPromises()

    for (const id of [
      'monitoring-edit-probe-name',
      'monitoring-edit-probe-type',
      'monitoring-edit-probe-target',
      'monitoring-edit-probe-interval',
      'monitoring-edit-probe-timeout',
      'monitoring-edit-probe-expected-status',
      'monitoring-edit-probe-expected-body-regex',
    ]) {
      expect(wrapper.find(`#${id}`).exists(), `#${id}`).toBe(true)
      expect(wrapper.find(`label[for="${id}"]`).exists(), `label for #${id}`).toBe(true)
    }
  })

  it('editing the cert opens the cert form with associated labels', async () => {
    const wrapper = await mountPanel()
    ;(await openRowMenu(wrapper, 'api.example.com')).get('Modifier le certificat')!.click()
    await flushPromises()

    for (const id of ['monitoring-edit-cert-name', 'monitoring-edit-cert-host', 'monitoring-edit-cert-port', 'monitoring-edit-cert-sni']) {
      expect(wrapper.find(`#${id}`).exists(), `#${id}`).toBe(true)
      expect(wrapper.find(`label[for="${id}"]`).exists(), `label for #${id}`).toBe(true)
    }
  })

  it('the shared "create" modal renders probe fields, and cert fields once toggled on', async () => {
    const wrapper = await mountPanel()
    // Only openCreateProbe is exposed (see the component's own defineExpose
    // comment) — it's the single real entry point (MonitoringView's button).
    await (wrapper.vm as unknown as { openCreateProbe: () => void }).openCreateProbe()
    await flushPromises()

    for (const id of [
      'monitoring-create-name',
      'monitoring-create-probe-type',
      'monitoring-create-probe-target',
      'monitoring-create-probe-interval',
      'monitoring-create-probe-timeout',
      'monitoring-create-probe-expected-status',
      'monitoring-create-probe-expected-body-regex',
    ]) {
      expect(wrapper.find(`#${id}`).exists(), `#${id}`).toBe(true)
    }
    // Cert fields not shown yet (probe-only by default).
    expect(wrapper.find('#monitoring-create-cert-host').exists()).toBe(false)

    // Toggle cert on, probe off, to reach the cert-only Host/Port fields
    // (with both toggled on, the cert target is derived from the probe's
    // instead, per the "Certificat SSL vérifié sur ..." branch).
    const buttons = wrapper.findAll('button')
    const certToggle = buttons.find((b) => b.text() === 'Certificat SSL')
    const probeToggle = buttons.find((b) => b.text() === 'Sonde uptime')
    expect(certToggle && probeToggle).toBeTruthy()
    await certToggle!.trigger('click')
    await probeToggle!.trigger('click')

    for (const id of ['monitoring-create-cert-host', 'monitoring-create-cert-port', 'monitoring-create-cert-sni']) {
      expect(wrapper.find(`#${id}`).exists(), `#${id}`).toBe(true)
    }
  })

  it('filters on the problems a figure counts, and shows all again on a second tap', async () => {
    const wrapper = await mountPanel()
    const figure = () => wrapper.findAll('a[role="button"]')[0]
    await figure().trigger('click')
    // The only probe is up and the certificate has 42 days left: no problem to list.
    expect(figure().attributes('aria-pressed')).toBe('true')
    expect(wrapper.text()).toContain('Aucun résultat')

    await figure().trigger('click')
    expect(figure().attributes('aria-pressed')).toBe('false')
    expect(wrapper.text()).not.toContain('Aucun résultat')
  })

  it('adds rows on a phone and applies the quick filters to the whole list, not the loaded rows', async () => {
    onPhone()
    const probes = Array.from({ length: 60 }, (_, i) => ({
      ...probeFixture, id: `p${i}`, name: `probe-${String(i).padStart(2, '0')}`, npm_proxy_host_id: undefined,
      last_status: i >= 58 ? 'down' : 'up',
    }))
    vi.mocked(api.getUptimeProbes).mockResolvedValueOnce({ data: { probes } } as never)
    const wrapper = await mountPanel()
    // By name, the two probes that are down come last.
    await wrapper.findAll('thead button').find((b) => b.text() === 'Nom / Cible')!.trigger('click')
    const rows = () => wrapper.findAll('tbody tr')
    expect(rows()).toHaveLength(25)
    await wrapper.get('[data-test="list-more"]').trigger('click')
    expect(rows()).toHaveLength(50)

    await wrapper.findAll('button').find((b) => b.text() === 'Problèmes')!.trigger('click')
    expect(rows()).toHaveLength(2)
    expect(wrapper.find('[data-test="list-footer"]').exists()).toBe(false)

    await wrapper.findAll('button').filter((b) => b.text() === 'Tous')[1].trigger('click')
    expect(rows()).toHaveLength(25)
  })

  it('sorts from the menu a phone shows instead of the headers', async () => {
    const wrapper = await mountPanel()
    await wrapper.get('[data-test="sort-menu"]').trigger('click')
    const option = Array.from(document.body.querySelectorAll<HTMLButtonElement>('.dropdown-item'))
      .find((e) => e.textContent?.trim() === 'SSL')!
    option.click()
    await flushPromises()
    expect(wrapper.findAll('thead button.asc').map((b) => b.text())).toEqual(['SSL'])
    wrapper.unmount()
  })
})
