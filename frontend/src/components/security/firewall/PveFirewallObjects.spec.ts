import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import fr from '../../../locales/fr'

const setOptions = vi.fn()
const writeObject = vi.fn()
const getMacros = vi.fn()
const getScope = vi.fn()
const preview = vi.fn()
const createRule = vi.fn()
vi.mock('../../../api', () => ({
  default: {
    setPveFirewallOptions: (...a: unknown[]) => setOptions(...a),
    writePveFirewallObject: (...a: unknown[]) => writeObject(...a),
    getPveFirewallMacros: (...a: unknown[]) => getMacros(...a),
    getPveFirewallScope: (...a: unknown[]) => getScope(...a),
    previewPveFirewallRule: (...a: unknown[]) => preview(...a),
    createPveFirewallRule: (...a: unknown[]) => createRule(...a),
  },
}))
const confirmMock = vi.fn()
vi.mock('../../../composables/useConfirmDialog', () => ({ useConfirmDialog: () => ({ confirm: confirmMock }) }))

import PveFirewallScopeDetail from './PveFirewallScopeDetail.vue'
import type { PveFirewallTarget } from '../../../types/pveFirewall'

const i18n = createI18n({ legacy: false, locale: 'fr', messages: { fr } })
const cluster: PveFirewallTarget = { connection_id: 'c1', kind: 'cluster', ref: '' }
const guest: PveFirewallTarget = { connection_id: 'c1', kind: 'lxc', ref: 'pve/101' }

const clusterDetail = {
  kind: 'cluster',
  revision: 'r1',
  snapshot: {
    options: { enable: 0, policy_in: 'DROP' },
    rules: [],
    ipsets: [
      { name: 'empty', entries: [] },
      { name: 'trusted', entries: [{ cidr: '10.0.0.0/24', comment: 'lan', nomatch: 1 }] },
    ],
    aliases: [{ name: 'office', cidr: '192.0.2.0/24', comment: 'hq' }],
    groups: [{ group: 'web', rules: [{ pos: 0, type: 'in', action: 'ACCEPT', enable: 1, dport: '443', proto: 'tcp' }] }, { group: 'spare', rules: [] }],
  },
}
const guestDetail = {
  kind: 'lxc',
  revision: 'g1',
  snapshot: { options: { enable: 1 }, rules: [], ipsets: [{ name: 'own', entries: [] }], aliases: [{ name: 'me', cidr: '10.1.1.1' }], groups: [] },
}

async function build(detail: unknown, editTarget: PveFirewallTarget | null, guests: string[] = []): Promise<VueWrapper> {
  const w = mount(PveFirewallScopeDetail, {
    global: { plugins: [i18n] },
    props: { detail: detail as never, loading: false, error: '', editTarget, guests },
  })
  await flushPromises()
  return w
}
const submit = async (w: VueWrapper, selector: string): Promise<void> => {
  await w.get(selector).trigger('submit')
  await flushPromises()
}
const click = async (w: VueWrapper, selector: string, index = 0): Promise<void> => {
  await w.findAll(selector)[index].trigger('click')
  await flushPromises()
}

beforeEach(() => {
  for (const m of [setOptions, writeObject, createRule]) m.mockReset().mockResolvedValue({})
  getMacros.mockReset().mockResolvedValue({ data: [{ macro: 'HTTPS', descr: 'web' }] })
  getScope.mockReset().mockResolvedValue({ data: clusterDetail })
  preview.mockReset().mockResolvedValue({ data: { before: { result: 'denied' }, after: { result: 'allowed', rule: 'in ACCEPT' } } })
  confirmMock.mockReset().mockResolvedValue(true)
})

describe('firewall options', () => {
  it('sends only the changed options with the revision', async () => {
    const w = await build(clusterDetail, cluster)
    await click(w, '[data-test="options-edit"]')
    expect(w.get('[data-test="options-save"]').attributes('disabled')).toBeDefined()
    await w.get('[data-test="option-enable"]').setValue('1')
    await w.get('[data-test="option-policy_out"]').setValue('ACCEPT')
    await submit(w, '[data-test="options-form"]')
    expect(setOptions).toHaveBeenCalledWith(cluster, { enable: true, policy_out: 'ACCEPT', revision: 'r1', confirm_lockout: false })
    expect(w.emitted('changed')).toHaveLength(1)
    expect(w.find('[data-test="options-form"]').exists()).toBe(false)
  })

  it('asks before a change that can cut access, then sends it confirmed', async () => {
    setOptions.mockRejectedValueOnce({ response: { status: 409, data: { code: 'confirmation_required', error: '8006' } } })
    const w = await build(clusterDetail, cluster)
    await click(w, '[data-test="options-edit"]')
    await w.get('[data-test="option-enable"]').setValue('1')
    await submit(w, '[data-test="options-form"]')
    expect(confirmMock).toHaveBeenCalledWith(expect.objectContaining({ message: '8006' }))
    expect(setOptions).toHaveBeenLastCalledWith(cluster, expect.objectContaining({ confirm_lockout: true }))
    expect(w.emitted('changed')).toHaveLength(1)
  })

  it('keeps the form open when the confirmation is declined or the write fails', async () => {
    setOptions.mockRejectedValueOnce({ response: { data: { code: 'confirmation_required' } } })
    confirmMock.mockResolvedValueOnce(false)
    const w = await build(clusterDetail, cluster)
    await click(w, '[data-test="options-edit"]')
    await w.get('[data-test="option-enable"]').setValue('1')
    await submit(w, '[data-test="options-form"]')
    expect(setOptions).toHaveBeenCalledTimes(1)
    setOptions.mockRejectedValueOnce({ response: { data: { error: 'refusé' } } })
    await submit(w, '[data-test="options-form"]')
    expect(w.get('[data-test="options-error"]').text()).toBe('refusé')
    expect(w.emitted('changed')).toBeUndefined()
  })
})

describe('firewall objects', () => {
  it('is read-only without an edit target', async () => {
    const w = await build(clusterDetail, null)
    expect(w.findAll('[data-test="ipset"]')).toHaveLength(2)
    expect(w.text()).toContain('!10.0.0.0/24')
    expect(w.find('[data-test="ipset-form"]').exists()).toBe(false)
    expect(w.find('[data-test="alias-delete"]').exists()).toBe(false)
    expect(getMacros).not.toHaveBeenCalled()
  })

  it('creates and deletes IP sets and their entries', async () => {
    const w = await build(clusterDetail, cluster)
    const deletes = w.findAll('[data-test="ipset-delete"]')
    expect(deletes[1].attributes('disabled')).toBeDefined()
    await click(w, '[data-test="ipset-delete"]', 0)
    expect(writeObject).toHaveBeenLastCalledWith('delete', 'ipsets', cluster, { name: 'empty', confirm_lockout: false })
    await click(w, '[data-test="entry-delete"]')
    expect(writeObject).toHaveBeenLastCalledWith('delete', 'ipsets/trusted/entries', cluster, { cidr: '10.0.0.0/24', confirm_lockout: false })

    const form = w.findAll('[data-test="entry-form"]')[0]
    await form.get('input[type="text"]').setValue('203.0.113.7')
    await form.get('input[type="checkbox"]').setValue(true)
    await form.trigger('submit')
    await flushPromises()
    expect(writeObject).toHaveBeenLastCalledWith('post', 'ipsets/empty/entries', cluster, expect.objectContaining({ cidr: '203.0.113.7', nomatch: true }))

    await w.get('[data-test="ipset-form"] input').setValue('blocked')
    await submit(w, '[data-test="ipset-form"]')
    expect(writeObject).toHaveBeenLastCalledWith('post', 'ipsets', cluster, expect.objectContaining({ name: 'blocked' }))
  })

  it('creates, edits and deletes aliases', async () => {
    const w = await build(clusterDetail, cluster)
    const inputs = () => w.findAll('[data-test="alias-form"] input')
    await inputs()[0].setValue('vpn')
    await inputs()[1].setValue('10.8.0.0/24')
    await submit(w, '[data-test="alias-form"]')
    expect(writeObject).toHaveBeenLastCalledWith('post', 'aliases', cluster, expect.objectContaining({ name: 'vpn', cidr: '10.8.0.0/24' }))

    await click(w, '[data-test="alias-edit"]')
    expect(inputs()[0].attributes('readonly')).toBeDefined()
    await inputs()[1].setValue('198.51.100.0/24')
    await submit(w, '[data-test="alias-form"]')
    expect(writeObject).toHaveBeenLastCalledWith('put', 'aliases', cluster, expect.objectContaining({ name: 'office', cidr: '198.51.100.0/24' }))

    await click(w, '[data-test="alias-edit"]')
    await click(w, '[data-test="alias-form"] button[type="button"]')
    expect((inputs()[0].element as HTMLInputElement).value).toBe('')
    await click(w, '[data-test="alias-delete"]')
    expect(writeObject).toHaveBeenLastCalledWith('delete', 'aliases', cluster, expect.objectContaining({ name: 'office' }))
  })

  it('manages security groups and leaves a declined removal alone', async () => {
    const w = await build(clusterDetail, cluster)
    expect(w.findAll('[data-test="group-delete"]')[0].attributes('disabled')).toBeDefined()
    confirmMock.mockResolvedValueOnce(false)
    await click(w, '[data-test="group-delete"]', 1)
    expect(writeObject).not.toHaveBeenCalled()
    await click(w, '[data-test="group-delete"]', 1)
    expect(writeObject).toHaveBeenLastCalledWith('delete', 'groups', cluster, expect.objectContaining({ name: 'spare' }))
    await w.get('[data-test="group-form"] input').setValue('db')
    await submit(w, '[data-test="group-form"]')
    expect(writeObject).toHaveBeenLastCalledWith('post', 'groups', cluster, expect.objectContaining({ name: 'db' }))
  })

  it('shows the refusal of a write', async () => {
    writeObject.mockRejectedValue({ response: { data: { error: 'still used' } } })
    const w = await build(clusterDetail, cluster)
    await click(w, '[data-test="alias-delete"]')
    expect(w.get('[data-test="object-error"]').text()).toBe('still used')
    expect(w.emitted('changed')).toBeUndefined()
  })
})

describe('firewall rule form', () => {
  // The first "add" button is the scope's own rules, the next ones the groups'.
  const openRule = async (w: VueWrapper, index = 0) => click(w, '[data-test="rule-add"]', index)
  const save = async (w: VueWrapper) => {
    w.get('[data-test="rule-save"]').element.closest('form')!.dispatchEvent(new Event('submit'))
    await flushPromises()
  }

  it('offers macros and the names a guest can refer to', async () => {
    const w = await build(guestDetail, guest)
    await openRule(w)
    expect(w.get('select[data-test="rule-macro"]').text()).toContain('HTTPS — web')
    const names = w.findAll('datalist option').map((o) => o.attributes('value'))
    expect(names).toEqual(expect.arrayContaining(['me', '+own', 'dc/office', '+dc/trusted']))
    await w.get('[data-test="rule-macro"]').setValue('HTTPS')
    await save(w)
    expect(createRule).toHaveBeenCalledWith(guest, expect.objectContaining({ macro: 'HTTPS', dport: '' }))
  })

  it('falls back to free text when the suggestions cannot be read', async () => {
    getMacros.mockRejectedValue(new Error('x'))
    getScope.mockRejectedValue(new Error('x'))
    const w = await build(guestDetail, guest)
    await openRule(w)
    expect(w.find('input[data-test="rule-macro"]').exists()).toBe(true)
  })

  it('includes a security group at the top, with the revision', async () => {
    const w = await build(clusterDetail, cluster)
    await openRule(w)
    await w.get('[data-test="rule-type"]').setValue('group')
    expect(w.find('[data-test="rule-macro"]').exists()).toBe(false)
    await w.get('[data-test="rule-position"]').setValue('top')
    await save(w)
    expect(createRule).toHaveBeenCalledWith(cluster, expect.objectContaining({ type: 'group', action: 'web', pos: 0, revision: 'r1' }))
  })

  it('adds a rule inside a group, to the group target', async () => {
    const w = await build(clusterDetail, cluster)
    await openRule(w, 1)
    await save(w)
    expect(createRule).toHaveBeenCalledWith({ ...cluster, group: 'web' }, expect.objectContaining({ type: 'in' }))
  })

  it('previews the verdict of a guest rule and forgets it when the rule changes', async () => {
    const w = await build(guestDetail, guest)
    await openRule(w)
    expect(w.get('[data-test="preview-run"]').attributes('disabled')).toBeDefined()
    await w.get('[data-test="preview-src"]').setValue('192.0.2.1')
    await w.get('[data-test="preview-port"]').setValue('443')
    await click(w, '[data-test="preview-run"]')
    expect(preview).toHaveBeenCalledWith(guest, expect.objectContaining({ src: '192.0.2.1', dport: 443, proto: 'tcp', edit_pos: undefined }))
    expect(w.get('[data-test="preview-result"]').text()).toContain('in ACCEPT')
    await w.get('input[id$="-comment"]').setValue('x')
    expect(w.find('[data-test="preview-result"]').exists()).toBe(false)
    preview.mockRejectedValueOnce({ response: { data: { error: 'bad src' } } })
    await click(w, '[data-test="preview-run"]')
    expect(w.get('[data-test="rule-preview"] [role="alert"]').text()).toBe('bad src')
  })

  it('lets a group rule be tried on a guest, and not a datacenter rule', async () => {
    const w = await build(clusterDetail, cluster, ['pve/101'])
    await openRule(w)
    expect(w.find('[data-test="rule-preview"]').exists()).toBe(false)
    await openRule(w, 1)
    expect(w.get('[data-test="preview-guest"]').text()).toContain('pve/101')
  })
})
