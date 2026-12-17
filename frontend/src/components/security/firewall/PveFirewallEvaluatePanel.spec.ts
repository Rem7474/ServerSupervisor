import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import fr from '../../../locales/fr'

const evaluatePveFirewall = vi.fn()
vi.mock('../../../api', () => ({ default: { evaluatePveFirewall: (...a: unknown[]) => evaluatePveFirewall(...a) } }))

import PveFirewallEvaluatePanel from './PveFirewallEvaluatePanel.vue'

const i18n = createI18n({ legacy: false, locale: 'fr', messages: { fr } })
const connections = [{ connection_id: 'c1', name: 'lab', scopes: [], findings: [] }, { connection_id: 'c2', name: 'prod', scopes: [], findings: [] }]
const guests = [
  { connection_id: 'c1', node_name: 'pve1', vmid: 101, name: 'web' },
  { connection_id: 'c2', node_name: 'pve9', vmid: 5, name: 'db' },
] as never

describe('PveFirewallEvaluatePanel', () => {
  it('only offers guests of the chosen connection and keeps submit disabled until complete', async () => {
    const w = mount(PveFirewallEvaluatePanel, { global: { plugins: [i18n] }, props: { connections, guests } })
    expect(w.get('[data-test="eval-guest"]').text()).toContain('web')
    expect(w.get('[data-test="eval-guest"]').text()).not.toContain('db')
    expect((w.get('[data-test="eval-submit"]').element as HTMLButtonElement).disabled).toBe(true)
    await w.get('[data-test="eval-connection"]').setValue('c2')
    expect(w.get('[data-test="eval-guest"]').text()).toContain('db')
  })

  it('sends the query and shows the verdict', async () => {
    evaluatePveFirewall.mockResolvedValue({ data: { guest: 'pve1/101', query: {}, verdict: { result: 'denied', rule: 'DROP in', reason: 'r' } } })
    const w = mount(PveFirewallEvaluatePanel, { global: { plugins: [i18n] }, props: { connections, guests } })
    await w.get('[data-test="eval-src"]').setValue('203.0.113.10')
    await w.get('[data-test="eval-port"]').setValue('22')
    await w.get('[data-test="evaluate-form"]').trigger('submit')
    await flushPromises()
    expect(evaluatePveFirewall).toHaveBeenCalledWith({ connection_id: 'c1', guest: 'pve1/101', src: '203.0.113.10', proto: 'tcp', dport: 22 })
    expect(w.get('[data-test="eval-result"]').text()).toContain('Bloqué')
    expect(w.get('[data-test="eval-result"]').text()).toContain('DROP in')
  })
})
