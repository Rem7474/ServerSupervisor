import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { setLocale } from '../../../i18n'
import { signIn } from '../../../shared/auth/testing'
import { useConfirmDialog } from '../../../composables/useConfirmDialog'
import type { InventoryAgent, InventoryChange, InventoryTarget } from '../../../types/generated'

const api = vi.hoisted(() => ({
  getInventoryTargets: vi.fn(),
  getInventoryChanges: vi.fn(),
  getInventoryAgents: vi.fn(),
  createInventoryAgent: vi.fn(),
  renewInventoryToken: vi.fn(),
  revokeInventoryToken: vi.fn(),
  deleteInventoryAgent: vi.fn(),
}))
vi.mock('../api', () => ({ inventoryApi: api }))
const getTargets = vi.hoisted(() => vi.fn())
vi.mock('../../vulnwatch/api', () => ({ vulnwatchApi: { getTargets } }))

import InventoryView from './InventoryView.vue'
import { searchItems } from '../search'

const target = (o: Partial<InventoryTarget>): InventoryTarget => ({
  id: 'x', kind: 'host', name: 'x', status: 'current', issues: [], shared_kernel: false, packages: 10, containers: 2,
  security_updates: 0, collected_at: new Date().toISOString(), ...o,
})
const agent = (o: Partial<InventoryAgent>): InventoryAgent =>
  ({ target_id: 'a1', kind: 'host', name: 'srv', token_prefix: 'ssi_ab', enroll_blocked: false, ...o })

async function mountView(url = '/inventory', role = 'admin') {
  setActivePinia(createPinia())
  signIn(role)
  const stub = { template: '<div />' }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/inventory', component: stub }, { path: '/inventory/:id', component: stub }, { path: '/hosts/:id', component: stub }],
  })
  await router.push(url)
  const w = mount(InventoryView, { global: { plugins: [router] } })
  await flushPromises()
  return w
}

beforeEach(() => {
  setLocale('fr')
  vi.clearAllMocks()
  api.getInventoryTargets.mockResolvedValue({ data: [
    target({ id: '1', name: 'ok', security_updates: 4 }),
    target({ id: '2', name: 'nextcloud', status: 'incomplete', security_updates: undefined, issues: [{ section: 'apps', problem: 'unknown', reason: 'occ failed' }] }),
    target({ id: '3', name: 'mute', status: 'silent', last_contact_at: new Date(Date.now() - 3 * 86400e3).toISOString() }),
  ] })
  getTargets.mockResolvedValue({ data: [] })
  api.getInventoryAgents.mockResolvedValue({ data: [agent({}), agent({ target_id: 'p', name: 'pbs', kind: 'standalone' })] })
})

describe('machines', () => {
  it('lists the machines in trouble first and says why', async () => {
    const w = await mountView()
    const rows = w.findAll('.list-group-item')
    expect(rows.map((r) => r.attributes('data-test'))).toEqual(['target-mute', 'target-nextcloud', 'target-ok'])
    expect(rows[0]!.find('[data-test="reason"]').text()).toBe('Dernier contact il y a 3 jours')
    expect(rows[1]!.find('[data-test="reason"]').text()).toBe('Lecture impossible : Applications')
    expect(rows[2]!.find('[data-test="reason"]').exists()).toBe(false)
  })

  it('does not count unread security updates as none', async () => {
    const w = await mountView()
    expect(w.find('[data-test="security-total"]').text()).toBe('4')
    expect(w.text()).toContain('1 machine non vérifiée')
    expect(w.find('[data-test="target-nextcloud"]').text()).toContain('Correctifs inconnus')
  })

  it('filters by state, and shows everything again on a second click', async () => {
    const w = await mountView()
    await w.find('[data-test="status-silent"]').trigger('click')
    expect(w.findAll('.list-group-item')).toHaveLength(1)
    await w.find('[data-test="status-silent"]').trigger('click')
    expect(w.findAll('.list-group-item')).toHaveLength(3)
  })

  it('reports a failed load instead of an empty fleet', async () => {
    api.getInventoryTargets.mockRejectedValue(Object.assign(new Error('x'), { isAxiosError: true }))
    const w = await mountView()
    expect(w.find('[role="alert"]').text()).toBe("Impossible de charger l'inventaire")
    expect(w.text()).not.toContain('Aucune machine à afficher')
  })
})

describe('vulnerabilities of a machine', () => {
  const badge = '[data-test="target-ok"] [data-test="vuln-badge"]'

  it('counts them, names the highest priority and leads to the watch on that machine', async () => {
    getTargets.mockResolvedValue({ data: [{ id: '1', counts: { p0: 0, p1: 1, p2: 1, p3: 0 } }] })
    const w = await mountView()
    expect(w.find(badge).attributes('aria-label')).toBe('2 vulnérabilités ouvertes, priorité la plus haute P1')
    expect(w.find(badge).attributes('href')).toBe('/security/watch?machine=ok')
    expect(w.findAll('[data-test="vuln-badge"]')).toHaveLength(1)
  })

  it('shows the machines without them when they cannot be read', async () => {
    getTargets.mockRejectedValue(new Error('offline'))
    const w = await mountView()
    expect(w.findAll('.list-group-item')).toHaveLength(3)
    expect(w.find('[data-test="vuln-badge"]').exists()).toBe(false)
    expect(w.find('[role="alert"]').exists()).toBe(false)
  })

  it('asks for nothing without the right', async () => {
    await mountView('/inventory', 'viewer')
    expect(getTargets).not.toHaveBeenCalled()
  })
})

describe('shared data', () => {
  it('does not ask again for a recent answer, and does once it is old', async () => {
    const first = await mountView()
    first.unmount()
    const second = await mountView()
    expect(second.findAll('.list-group-item')).toHaveLength(3)
    expect(api.getInventoryTargets).toHaveBeenCalledTimes(1)
    await searchItems()
    expect(api.getInventoryTargets).toHaveBeenCalledTimes(1)
    second.unmount()

    vi.useFakeTimers({ toFake: ['Date'], now: Date.now() + 31_000 })
    try {
      const later = await mountView()
      expect(later.findAll('.list-group-item')).toHaveLength(3)
      expect(api.getInventoryTargets).toHaveBeenCalledTimes(2)
    } finally {
      vi.useRealTimers()
    }
  })

  it('keeps the filter in the address and ignores one that means nothing', async () => {
    const filtered = await mountView('/inventory?status=silent')
    expect(filtered.findAll('.list-group-item')).toHaveLength(1)
    filtered.unmount()
    expect((await mountView('/inventory?status=nonsense')).findAll('.list-group-item')).toHaveLength(3)
  })

  it('offers every machine to the search, at the page that shows it', async () => {
    api.getInventoryTargets.mockResolvedValue({ data: [
      target({ id: '1', name: 'web', os: 'Debian 13' }), target({ id: 'n1', name: 'pve', kind: 'proxmox_node', status: 'silent' }),
    ] })
    expect((await searchItems()).map((x) => [x.label, x.sublabel, x.to])).toEqual([
      ['web', 'Debian 13 · À jour', '/hosts/1?tab=inventory'], ['pve', 'Muet', '/inventory/n1'],
    ])
  })
})

describe('changes', () => {
  const change = (id: number, o: Partial<InventoryChange> = {}): InventoryChange => ({
    id, target_id: '1', target_name: 'ok', change: 'updated', kind: 'package', name: `p${id}`,
    old_version: '1', new_version: '2', detected_at: '2026-12-24T10:00:00Z', ...o,
  })

  it('folds a large upgrade, shows hostile names as text and filters by type', async () => {
    api.getInventoryChanges.mockResolvedValue({ data: { items: [
      change(20, { name: '<img src=x>', new_version: '<b>2</b>' }), ...Array.from({ length: 9 }, (_, i) => change(19 - i)),
    ] } })
    const w = await mountView('/inventory?tab=changes')
    expect(w.findAll('[data-test^="change-"]')).toHaveLength(8)
    expect(w.find('[data-test="change-20"]').text()).toContain('<img src=x>')
    expect(w.find('[data-test="change-20"] img').exists()).toBe(false)
    await w.find('[data-test="expand"]').trigger('click')
    expect(w.findAll('[data-test^="change-"]')).toHaveLength(10)
    await w.find('[data-test="kind-filter"]').setValue('container')
    expect(api.getInventoryChanges).toHaveBeenLastCalledWith(expect.objectContaining({ kind: 'container', cursor: undefined }), expect.anything())
  })
})

describe('agents', () => {
  it('is for administrators only', async () => {
    const w = await mountView('/inventory?tab=agents', 'viewer')
    expect(w.text()).not.toContain('Agents')
    expect(api.getInventoryAgents).not.toHaveBeenCalled()
  })

  it('shows a new token once', async () => {
    api.createInventoryAgent.mockResolvedValue({ data: { target_id: 'n', token: 'ssi_new_secret' } })
    const w = await mountView('/inventory?tab=agents')
    await w.find('[data-test="add-agent"]').trigger('click')
    await w.find('.modal input').setValue('  pbs2 ')
    await w.find('.modal form').trigger('submit')
    await flushPromises()
    expect(api.createInventoryAgent).toHaveBeenCalledWith('pbs2')
    expect((w.find('[data-test="token-config"]').element as HTMLTextAreaElement).value).toContain('inventory_token: "ssi_new_secret"')
    await w.find('.modal-footer .btn-primary').trigger('click')
    expect(w.html()).not.toContain('ssi_new_secret')
  })

  it('revokes only after confirmation, and deletes only inventory-only machines', async () => {
    api.revokeInventoryToken.mockResolvedValue({})
    const w = await mountView('/inventory?tab=agents')
    const dialog = useConfirmDialog()
    const button = () => w.find('[aria-label="Révoquer l\'accès de srv"]')
    await button().trigger('click')
    dialog.onCancel()
    await flushPromises()
    expect(api.revokeInventoryToken).not.toHaveBeenCalled()
    await button().trigger('click')
    dialog.onConfirm()
    await flushPromises()
    expect(api.revokeInventoryToken).toHaveBeenCalledWith('a1')
    expect(w.find('[aria-label="Supprimer srv"]').exists()).toBe(false)
    expect(w.find('[aria-label="Supprimer pbs"]').exists()).toBe(true)
  })
})
