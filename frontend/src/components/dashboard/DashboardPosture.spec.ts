import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { setLocale } from '../../i18n'

const api = vi.hoisted(() => ({
  getExposureSummary: vi.fn(),
  getPveFirewallOverview: vi.fn(),
  getNetworkPolicyCompliance: vi.fn(),
  getNetworkPolicy: vi.fn(),
}))
vi.mock('../../api', () => ({ default: api }))

import DashboardPosture from './DashboardPosture.vue'

const mountCard = () => mount(DashboardPosture, { global: { stubs: { RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } } } })

beforeEach(() => {
  setLocale('fr')
  api.getExposureSummary.mockReset().mockResolvedValue({ data: { critical: 0, high: 0, medium: 0, low: 0 } })
  api.getPveFirewallOverview.mockReset().mockResolvedValue({ data: [] })
  api.getNetworkPolicyCompliance.mockReset().mockResolvedValue({ data: { open: 0, configured: true, findings: [] } })
  api.getNetworkPolicy.mockReset().mockResolvedValue({ data: { zones: [], flows: [] } })
})

describe('DashboardPosture', () => {
  it('shows every source as clear, each linking to its own page', async () => {
    const w = mountCard()
    await flushPromises()
    for (const k of ['exposure', 'firewall', 'policy']) expect(w.get(`[data-test="posture-${k}"]`).text()).toContain('Aucun constat ouvert')
    expect(w.get('[data-test="posture-firewall"]').attributes('href')).toBe('/security/firewall')
  })

  it('counts open findings with the colour of the worst severity', async () => {
    api.getExposureSummary.mockResolvedValue({ data: { critical: 1, high: 0, medium: 2, low: 0 } })
    api.getPveFirewallOverview.mockResolvedValue({ data: [{ connection_id: 'c', name: 'x', scopes: [], findings: [{ severity: 'medium' }, { severity: 'low' }] }] })
    const w = mountCard()
    await flushPromises()
    const exposure = w.get('[data-test="posture-exposure"] .badge')
    expect(exposure.text()).toBe('3')
    expect(exposure.classes()).toContain('bg-danger-lt')
    const firewall = w.get('[data-test="posture-firewall"] .badge')
    expect(firewall.text()).toBe('2')
    expect(firewall.classes()).toContain('bg-primary-lt')
  })

  it('shows a failing source as unavailable, not clear', async () => {
    api.getNetworkPolicy.mockRejectedValue(new Error('x'))
    const w = mountCard()
    await flushPromises()
    expect(w.get('[data-test="posture-policy"]').text()).toContain('Indisponible')
  })
})
