import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import fr from '../../../locales/fr'
import PveFirewallFindingsPanel from './PveFirewallFindingsPanel.vue'
import PveFirewallScopeDetail from './PveFirewallScopeDetail.vue'

const i18n = createI18n({ legacy: false, locale: 'fr', messages: { fr } })

const row = {
  code: 'guest_policy_in_accept', severity: 'high' as const, scope_kind: 'lxc' as const, scope_ref: 'pve1/101',
  connectionId: 'c1', connectionName: 'lab', scopeLabel: 'web (pve1/101)',
}

describe('PveFirewallFindingsPanel', () => {
  it('emits the scope of a clicked finding and the severity of a clicked KPI', async () => {
    const w = mount(PveFirewallFindingsPanel, {
      global: { plugins: [i18n] },
      props: { findings: [row], counts: { high: 1, medium: 0, low: 0 }, severityFilter: '', unreadable: [] },
    })
    await w.get('[data-test="finding-row"]').trigger('click')
    expect(w.emitted('select-scope')![0]).toEqual(['c1', 'lxc', 'pve1/101'])
    await w.get('[data-test="kpi-high"]').trigger('click')
    expect(w.emitted('toggle-severity')![0]).toEqual(['high'])
  })

  it('warns about unreadable scopes only when there are some', () => {
    const base = { findings: [], counts: { high: 0, medium: 0, low: 0 }, severityFilter: '' as const }
    const none = mount(PveFirewallFindingsPanel, { global: { plugins: [i18n] }, props: { ...base, unreadable: [] } })
    expect(none.find('[data-test="unreadable"]').exists()).toBe(false)
    const some = mount(PveFirewallFindingsPanel, {
      global: { plugins: [i18n] },
      props: {
        ...base,
        unreadable: [{ kind: 'node', ref: 'pve1', access_status: 'forbidden', fetched_at: '', changed_at: '', connectionId: 'c1', connectionName: 'lab', scopeLabel: 'pve1' }],
      },
    })
    expect(some.get('[data-test="unreadable"]').text()).toContain('Droits insuffisants')
  })
})

describe('PveFirewallScopeDetail', () => {
  const detail = (snapshot?: object) =>
    ({ kind: 'lxc', ref: 'pve1/101', access_status: 'ok', fetched_at: '', changed_at: '', snapshot }) as never

  it('shows a readable explanation instead of an empty config when no snapshot exists', () => {
    const w = mount(PveFirewallScopeDetail, { global: { plugins: [i18n] }, props: { detail: detail(), loading: false, error: '' } })
    expect(w.find('[data-test="unreadable-scope"]').exists()).toBe(true)
    expect(w.find('[data-test="rule-row"]').exists()).toBe(false)
  })

  it('renders rules, flags ACCEPT policies and lists ip sets', () => {
    const w = mount(PveFirewallScopeDetail, {
      global: { plugins: [i18n] },
      props: {
        loading: false, error: '',
        detail: detail({
          options: { enable: 1, policy_in: 'ACCEPT' },
          rules: [{ pos: 0, type: 'in', action: 'DROP', enable: 0, dport: '22' }],
          ipsets: [{ name: 'lan', entries: [{ cidr: '10.0.0.0/24' }] }],
          aliases: null, groups: null,
        }),
      },
    })
    expect(w.text()).toContain('ACCEPT')
    expect(w.get('[data-test="rule-row"]').text()).toContain('règle désactivée')
    expect(w.get('[data-test="ipset"]').text()).toContain('10.0.0.0/24')
  })
})
