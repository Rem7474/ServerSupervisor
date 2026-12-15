import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { setLocale } from '../../../i18n'

const getChanges = vi.fn()
vi.mock('../../../api', () => ({ default: { getPveFirewallChanges: (...a: unknown[]) => getChanges(...a) } }))

import PveFirewallHistoryPanel from './PveFirewallHistoryPanel.vue'

const connections = [{ connection_id: 'c1', name: 'lab', scopes: [], findings: [] }, { connection_id: 'c2', name: 'prod', scopes: [], findings: [] }]
const mountPanel = () => mount(PveFirewallHistoryPanel, { props: { connections } })

beforeEach(() => {
  setLocale('fr')
  getChanges.mockReset()
})

describe('PveFirewallHistoryPanel', () => {
  it('loads the first connection and labels known and unknown change kinds', async () => {
    getChanges.mockResolvedValue({ data: [{ id: 1, scope_kind: 'lxc', scope_ref: 'pve1/101', changed_at: '2026-01-01T10:00:00Z', changes: [{ kind: 'rule_added', ref: 'in/22', detail: 'ACCEPT' }, { kind: 'brand_new_kind', ref: 'x' }] }] })
    const w = mountPanel()
    await flushPromises()
    expect(getChanges).toHaveBeenCalledWith('c1')
    const text = w.get('[data-test="change"]').text()
    expect(text).toContain('Règle ajoutée')
    expect(text).toContain('ACCEPT')
    expect(text).toContain('brand_new_kind')
  })

  it('reloads for the selected connection and shows the empty state', async () => {
    getChanges.mockResolvedValue({ data: [] })
    const w = mountPanel()
    await flushPromises()
    await w.get('[data-test="history-connection"]').setValue('c2')
    await flushPromises()
    expect(getChanges).toHaveBeenLastCalledWith('c2')
    expect(w.text()).toContain('Aucune modification enregistrée')
  })

  it('shows the load error instead of an empty history', async () => {
    getChanges.mockImplementation(() => new Promise((_, reject) => setTimeout(() => reject({ response: { data: { error: 'boom' } } }), 0)))
    const w = mountPanel()
    await flushPromises()
    expect(w.get('[role="alert"]').text()).toBe('boom')
    expect(w.find('[data-test="change"]').exists()).toBe(false)
  })
})
