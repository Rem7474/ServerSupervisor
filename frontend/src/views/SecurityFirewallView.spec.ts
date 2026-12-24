import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import fr from '../locales/fr'

const getOverview = vi.fn()
const getGuests = vi.fn()
const getScope = vi.fn()
vi.mock('../api', () => ({
  default: {
    getPveFirewallOverview: (...a: unknown[]) => getOverview(...a),
    getProxmoxGuests: (...a: unknown[]) => getGuests(...a),
    getPveFirewallScope: (...a: unknown[]) => getScope(...a),
    getPveFirewallChanges: vi.fn().mockResolvedValue({ data: [] }),
    evaluatePveFirewall: vi.fn(),
  },
}))

import SecurityFirewallView from './SecurityFirewallView.vue'
import { signIn } from '../shared/auth/testing'

beforeEach(() => { signIn('viewer') })

const i18n = createI18n({ legacy: false, locale: 'fr', messages: { fr } })
const overview = [{
  connection_id: 'c1', name: 'lab',
  scopes: [{ kind: 'lxc', ref: 'pve1/101', access_status: 'ok', enabled: false, fetched_at: '', changed_at: '' }],
  findings: [{ code: 'guest_firewall_inactive', severity: 'medium', scope_kind: 'lxc', scope_ref: 'pve1/101' }],
}]

beforeEach(() => {
  getOverview.mockReset().mockResolvedValue({ data: overview })
  getGuests.mockReset().mockResolvedValue({ data: [] })
  getScope.mockReset().mockResolvedValue({ data: { kind: 'lxc', ref: 'pve1/101', access_status: 'ok', enabled: false, snapshot: { rules: [{ pos: 0, type: 'in', action: 'DROP', enable: 1 }] } } })
})

const mountView = () => mount(SecurityFirewallView, { global: { plugins: [i18n] } })

describe('SecurityFirewallView', () => {
  it('lists findings, filters them by severity and jumps to the scope configuration on click', async () => {
    const w = mountView()
    await flushPromises()
    expect(w.findAll('[data-test="finding-row"]')).toHaveLength(1)
    await w.get('[data-test="kpi-high"]').trigger('click')
    expect(w.findAll('[data-test="finding-row"]')).toHaveLength(0)
    await w.get('[data-test="kpi-high"]').trigger('click')
    await w.get('[data-test="finding-row"]').trigger('click')
    await flushPromises()
    expect(getScope).toHaveBeenCalledWith('c1', 'lxc', 'pve1/101')
    expect(w.findAll('[data-test="rule-row"]')).toHaveLength(1)
  })

  it('narrows to one connection', async () => {
    getOverview.mockResolvedValue({ data: [...overview, { connection_id: 'c2', name: 'prod', scopes: [], findings: [] }] })
    const w = mountView()
    await flushPromises()
    expect(w.findAll('[data-test="finding-row"]')).toHaveLength(1)
    await w.get('[data-test="connection-filter"]').setValue('c2')
    expect(w.findAll('[data-test="finding-row"]')).toHaveLength(0)
  })

  it('shows the load error', async () => {
    getOverview.mockRejectedValue(new Error('x'))
    const w = mountView()
    await flushPromises()
    expect(w.get('[role="alert"]').text()).toBeTruthy()
  })
})
