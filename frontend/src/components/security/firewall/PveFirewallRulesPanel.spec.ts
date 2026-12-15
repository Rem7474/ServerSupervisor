import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import fr from '../../../locales/fr'
import PveFirewallRulesPanel from './PveFirewallRulesPanel.vue'

const i18n = createI18n({ legacy: false, locale: 'fr', messages: { fr } })
const scope = (over: object) => ({ kind: 'lxc', ref: 'pve1/101', access_status: 'ok', fetched_at: '', changed_at: '', connectionId: 'c1', connectionName: 'lab', scopeLabel: 'web', ...over })
const props = { selectedKey: '', detail: null, detailLoading: false, detailError: '' }

describe('PveFirewallRulesPanel', () => {
  it('distinguishes disabled, enabled and unknown scopes', () => {
    const w = mount(PveFirewallRulesPanel, {
      global: { plugins: [i18n] },
      props: { ...props, scopes: [scope({ enabled: true }), scope({ ref: 'a', enabled: false }), scope({ ref: 'b' })] as never },
    })
    const states = w.findAll('[data-test="scope-row"]').map((r) => r.findAll('td')[2].text())
    expect(states).toEqual(['Activé', 'Désactivé', 'Inconnu'])
  })

  it('emits the clicked scope and shows the hint until one is selected', async () => {
    const w = mount(PveFirewallRulesPanel, { global: { plugins: [i18n] }, props: { ...props, scopes: [scope({})] as never } })
    expect(w.text()).toContain('Choisissez une portée')
    await w.get('[data-test="scope-row"]').trigger('click')
    expect(w.emitted('select')![0]).toEqual(['c1', 'lxc', 'pve1/101'])
  })

  it('shows the empty state without scopes', () => {
    const w = mount(PveFirewallRulesPanel, { global: { plugins: [i18n] }, props: { ...props, scopes: [] } })
    expect(w.text()).toContain('Aucune portée pare-feu')
  })
})
