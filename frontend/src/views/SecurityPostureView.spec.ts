import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import fr from '../locales/fr'

const api = vi.hoisted(() => ({
  getExposureSummary: vi.fn(),
  getPveFirewallOverview: vi.fn(),
  getNetworkPolicyCompliance: vi.fn(),
  getNetworkPolicy: vi.fn(),
  getWebLogsSummary: vi.fn(),
}))
vi.mock('../api', () => ({ default: api }))

import SecurityPostureView from './SecurityPostureView.vue'
import { signIn } from '../shared/auth/testing'
import { onPhone } from '../shared/ui/testing'

beforeEach(() => { signIn('admin') })

const i18n = createI18n({ legacy: false, locale: 'fr', messages: { fr } })
const mountView = () =>
  mount(SecurityPostureView, { global: { plugins: [i18n], stubs: { 'router-link': { template: '<a><slot /></a>' } } } })

beforeEach(() => {
  api.getExposureSummary.mockReset().mockResolvedValue({ data: { critical: 0, high: 0, medium: 0, low: 0 } })
  api.getPveFirewallOverview.mockReset().mockResolvedValue({ data: [{ connection_id: 'c', name: 'lab', scopes: [{ access_status: 'forbidden' }], findings: [{ severity: 'high' }] }] })
  api.getNetworkPolicyCompliance.mockReset().mockResolvedValue({ data: { open: 0, configured: false, findings: [] } })
  api.getNetworkPolicy.mockReset().mockResolvedValue({ data: { zones: [], flows: [] } })
  api.getWebLogsSummary.mockReset().mockResolvedValue({ data: { threats: { top_ips: [] } } })
})

describe('SecurityPostureView', () => {
  it('says all clear for exposure, flags unreadable firewall scopes and an unconfigured policy', async () => {
    const w = mountView()
    await flushPromises()
    expect(w.get('[data-test="card-exposure"]').text()).toContain('Aucun constat ouvert')
    expect(w.get('[data-test="card-firewall"]').text()).toContain('Élevée')
    expect(w.get('[data-test="firewall-unreadable"]').text()).toContain('1 portée non lisible')
    expect(w.find('[data-test="policy-unconfigured"]').exists()).toBe(true)
  })

  it('gathers the sources in one card on a phone, each row opening its page', async () => {
    onPhone()
    const w = mountView()
    await flushPromises()
    expect(w.findAll('.card')).toHaveLength(1)
    expect(w.findAll('[data-test^="card-"]').map((r) => r.get('a').text()))
      .toEqual(['Exposition réseau', 'Pare-feu Proxmox', 'Politique réseau', 'Menaces web'])
    vi.unstubAllGlobals()
  })

  it('never shows an unreadable source as clean', async () => {
    api.getExposureSummary.mockRejectedValue(new Error('x'))
    const w = mountView()
    await flushPromises()
    const card = w.get('[data-test="card-exposure"]')
    expect(card.find('[data-test="unavailable"]').exists()).toBe(true)
    expect(card.text()).not.toContain('Aucun constat ouvert')
  })

  it('lists the worst unblocked web threats', async () => {
    api.getWebLogsSummary.mockResolvedValue({ data: { threats: { top_ips: [
      { ip: '192.0.2.2', level: 'HIGH', hits: 900 },
      { ip: '192.0.2.1', level: 'CRITICAL', hits: 5 },
    ] } } })
    const w = mountView()
    await flushPromises()
    const card = w.get('[data-test="card-threats"]').text()
    expect(card).toContain('IP à risque non bloquées')
    expect(card.indexOf('192.0.2.1')).toBeLessThan(card.indexOf('192.0.2.2'))
  })

  it('reports unreadable web threats as unavailable', async () => {
    api.getWebLogsSummary.mockRejectedValue(new Error('x'))
    const w = mountView()
    await flushPromises()
    expect(w.get('[data-test="card-threats"]').text()).toContain('Indisponible')
  })

  it('links each address at risk to its review', async () => {
    api.getWebLogsSummary.mockResolvedValue({ data: { threats: { top_ips: [{ ip: '203.0.113.9', level: 'HIGH', hits: 10 }] } } })
    const w = mount(SecurityPostureView, {
      global: { plugins: [i18n], stubs: { 'router-link': { props: ['to'], template: '<a :data-to="JSON.stringify(to)"><slot /></a>' } } },
    })
    await flushPromises()
    const link = w.get('[data-test="card-threats"] li a')
    expect(JSON.parse(link.attributes('data-to')!)).toEqual({ path: '/security/threats', query: { ip: '203.0.113.9' } })
  })
})
