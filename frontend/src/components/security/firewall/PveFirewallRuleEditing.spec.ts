import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import fr from '../../../locales/fr'

const createApi = vi.fn()
const updateApi = vi.fn()
const deleteApi = vi.fn()
vi.mock('../../../api', () => ({
  default: {
    getPveFirewallMacros: () => Promise.resolve({ data: [] }),
    createPveFirewallRule: (...a: unknown[]) => createApi(...a),
    updatePveFirewallRule: (...a: unknown[]) => updateApi(...a),
    deletePveFirewallRule: (...a: unknown[]) => deleteApi(...a),
  },
}))
const confirmMock = vi.fn()
vi.mock('../../../composables/useConfirmDialog', () => ({ useConfirmDialog: () => ({ confirm: confirmMock }) }))

import PveFirewallScopeDetail from './PveFirewallScopeDetail.vue'

const i18n = createI18n({ legacy: false, locale: 'fr', messages: { fr } })
const target = { connection_id: 'c1', kind: 'lxc', ref: 'pve1/101' }
const detail = {
  revision: 'rev1',
  snapshot: { options: { enable: true }, rules: [
    { pos: 0, type: 'in', action: 'ACCEPT', enable: 1, dport: '80', proto: 'tcp' },
    { pos: 1, type: 'in', action: 'DROP', enable: 1 },
  ] },
}
function build(editTarget: unknown) {
  return mount(PveFirewallScopeDetail, {
    global: { plugins: [i18n] },
    props: { detail: detail as never, loading: false, error: '', editTarget: editTarget as never },
  })
}

beforeEach(() => { createApi.mockReset(); updateApi.mockReset(); deleteApi.mockReset(); confirmMock.mockReset() })

describe('firewall rule editing', () => {
  it('stays read-only without an edit target', () => {
    const w = build(null)
    expect(w.find('[data-test="rule-add"]').exists()).toBe(false)
    expect(w.find('[data-test="rule-edit"]').exists()).toBe(false)
  })

  it('creates a rule from the modal and emits changed', async () => {
    createApi.mockResolvedValue({})
    const w = build(target)
    await w.get('[data-test="rule-add"]').trigger('click')
    await w.get('input[id$="-comment"]').setValue('ssh')
    await w.get('[data-test="rule-save"]').element.closest('form')!.dispatchEvent(new Event('submit'))
    await flushPromises()
    expect(createApi).toHaveBeenCalledWith(target, expect.objectContaining({ type: 'in', action: 'ACCEPT', comment: 'ssh' }))
    expect(w.emitted('changed')).toHaveLength(1)
  })

  it('keeps the modal open and shows the error when the write fails', async () => {
    createApi.mockRejectedValue({ response: { data: { error: 'refused' } } })
    const w = build(target)
    await w.get('[data-test="rule-add"]').trigger('click')
    await w.get('[data-test="rule-save"]').element.closest('form')!.dispatchEvent(new Event('submit'))
    await flushPromises()
    expect(w.find('[data-test="rule-error"]').exists()).toBe(true)
    expect(w.emitted('changed')).toBeUndefined()
  })

  it('updates the edited rule at its position', async () => {
    updateApi.mockResolvedValue({})
    const w = build(target)
    await w.findAll('[data-test="rule-edit"]')[1].trigger('click')
    await w.get('[data-test="rule-save"]').element.closest('form')!.dispatchEvent(new Event('submit'))
    await flushPromises()
    expect(updateApi).toHaveBeenCalledWith(target, 1, expect.objectContaining({ action: 'DROP', revision: 'rev1' }))
  })

  it('deletes only after confirmation', async () => {
    deleteApi.mockResolvedValue({})
    const w = build(target)
    confirmMock.mockResolvedValueOnce(false)
    await w.findAll('[data-test="rule-delete"]')[0].trigger('click')
    await flushPromises()
    expect(deleteApi).not.toHaveBeenCalled()
    confirmMock.mockResolvedValueOnce(true)
    await w.findAll('[data-test="rule-delete"]')[0].trigger('click')
    await flushPromises()
    expect(deleteApi).toHaveBeenCalledWith(target, 0, 'rev1')
    expect(w.emitted('changed')).toHaveLength(1)
  })

  it('moves a rule down and disables the impossible directions', async () => {
    updateApi.mockResolvedValue({})
    const w = build(target)
    expect(w.findAll('[data-test="rule-up"]')[0].attributes('disabled')).toBeDefined()
    expect(w.findAll('[data-test="rule-down"]')[1].attributes('disabled')).toBeDefined()
    await w.findAll('[data-test="rule-down"]')[0].trigger('click')
    await flushPromises()
    expect(updateApi).toHaveBeenCalledWith(target, 0, expect.objectContaining({ move_to: 1, revision: 'rev1' }))
  })

  it('shows a failed delete next to the table', async () => {
    deleteApi.mockRejectedValue(new Error('x'))
    confirmMock.mockResolvedValue(true)
    const w = build(target)
    await w.findAll('[data-test="rule-delete"]')[0].trigger('click')
    await flushPromises()
    expect(w.find('[data-test="rule-action-error"]').exists()).toBe(true)
  })

  it('closes the modal, explains and reloads when the firewall changed', async () => {
    updateApi.mockRejectedValue({ response: { status: 409, data: { error: 'changed' } } })
    const w = build(target)
    await w.findAll('[data-test="rule-edit"]')[0].trigger('click')
    await w.get('[data-test="rule-save"]').element.closest('form')!.dispatchEvent(new Event('submit'))
    await flushPromises()
    expect(w.find('[data-test="rule-save"]').exists()).toBe(false)
    expect(w.get('[data-test="rule-action-error"]').text()).toContain('a changé')
    expect(w.emitted('changed')).toHaveLength(1)
  })

  it.each([
    ['delete', '[data-test="rule-delete"]', () => deleteApi],
    ['move', '[data-test="rule-down"]', () => updateApi],
  ])('reloads after a refused %s on a changed firewall', async (_name, button, api) => {
    api().mockRejectedValue({ response: { status: 409 } })
    confirmMock.mockResolvedValue(true)
    const w = build(target)
    await w.findAll(button)[0].trigger('click')
    await flushPromises()
    expect(w.get('[data-test="rule-action-error"]').text()).toContain('a changé')
    expect(w.emitted('changed')).toHaveLength(1)
  })
})
