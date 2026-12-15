import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import fr from '../locales/fr'

const api = vi.hoisted(() => ({
  getExposureSummary: vi.fn(),
  getPveFirewallOverview: vi.fn(),
  getNetworkPolicyCompliance: vi.fn(),
  getNetworkPolicy: vi.fn(),
}))
vi.mock('../api', () => ({ default: api }))

import SecurityPostureView from './SecurityPostureView.vue'

const i18n = createI18n({ legacy: false, locale: 'fr', messages: { fr } })
const mountView = () =>
  mount(SecurityPostureView, { global: { plugins: [i18n], stubs: { 'router-link': { template: '<a><slot /></a>' } } } })

beforeEach(() => {
  api.getExposureSummary.mockReset().mockResolvedValue({ data: { critical: 0, high: 0, medium: 0, low: 0 } })
  api.getPveFirewallOverview.mockReset().mockResolvedValue({ data: [{ connection_id: 'c', name: 'lab', scopes: [{ access_status: 'forbidden' }], findings: [{ severity: 'high' }] }] })
  api.getNetworkPolicyCompliance.mockReset().mockResolvedValue({ data: { open: 0, configured: false, findings: [] } })
  api.getNetworkPolicy.mockReset().mockResolvedValue({ data: { zones: [], flows: [] } })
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

  it('never shows an unreadable source as clean', async () => {
    api.getExposureSummary.mockRejectedValue(new Error('x'))
    const w = mountView()
    await flushPromises()
    const card = w.get('[data-test="card-exposure"]')
    expect(card.find('[data-test="unavailable"]').exists()).toBe(true)
    expect(card.text()).not.toContain('Aucun constat ouvert')
  })
})
