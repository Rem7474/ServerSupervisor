import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import fr from '../../../locales/fr'

const getScope = vi.fn()
const getOverview = vi.fn()
vi.mock('../../../api', () => ({
  default: { getPveFirewallScope: (...a: unknown[]) => getScope(...a), getPveFirewallOverview: (...a: unknown[]) => getOverview(...a) },
}))

import PveFirewallScopeCard from './PveFirewallScopeCard.vue'

const i18n = createI18n({ legacy: false, locale: 'fr', messages: { fr } })
const mountCard = () =>
  mount(PveFirewallScopeCard, {
    global: { plugins: [i18n], stubs: { RouterLink: { template: '<a><slot /></a>' } } },
    props: { connectionId: 'c1', kind: 'lxc', scopeRef: 'pve1/101' },
  })

describe('PveFirewallScopeCard', () => {
  it('shows the scope state and its findings', async () => {
    getScope.mockResolvedValue({ data: { kind: 'lxc', ref: 'pve1/101', access_status: 'ok', enabled: false, snapshot: { rules: [] } } })
    getOverview.mockResolvedValue({ data: [{ connection_id: 'c1', name: 'lab', scopes: [], findings: [{ code: 'guest_firewall_inactive', severity: 'medium', scope_kind: 'lxc', scope_ref: 'pve1/101' }] }] })
    const w = mountCard()
    await flushPromises()
    expect(w.get('[data-test="state"]').text()).toBe('Désactivé')
    expect(w.get('[data-test="scope-findings"]').text()).toContain('Pare-feu inactif sur l\'invité')
  })

  it('says nothing is recorded when the scope is unknown', async () => {
    getScope.mockRejectedValue({ response: { status: 404 } })
    getOverview.mockResolvedValue({ data: [] })
    const w = mountCard()
    await flushPromises()
    expect(w.find('[data-test="not-recorded"]').exists()).toBe(true)
    expect(w.find('[data-test="state"]').exists()).toBe(false)
  })
})
