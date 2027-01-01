import { beforeEach, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import { setLocale } from '../../../i18n'
import { signIn } from '../../../shared/auth/testing'
import type { InventoryComponent, InventorySection } from '../../../types/generated'

const api = vi.hoisted(() => ({ getInventoryTarget: vi.fn(), getInventoryComponents: vi.fn() }))
vi.mock('../api', () => ({ inventoryApi: api }))
vi.mock('../../vulnwatch/api', () => ({ vulnwatchApi: { getTargets: async () => ({ data: [] }) } }))

import InventoryTargetPanel from './InventoryTargetPanel.vue'

const at = '2026-12-24T10:00:00Z'
const section = (o: Partial<InventorySection>): InventorySection =>
  ({ name: 'packages', status: 'ok', source: 'dpkg-query', details: {}, collected_at: at, received_at: at, components: 3, unknown: 0, ...o })
const item = (o: Partial<InventoryComponent>): InventoryComponent =>
  ({ id: 1, target_id: 't', section: 'packages', kind: 'package', name: 'openssl', version: '3.0', source: 's', collected_at: at, first_seen_at: at, changed_at: at, ...o })

async function mountPanel(url = '/') {
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', component: { template: '<div />' } }] })
  await router.push(url)
  const w = mount(InventoryTargetPanel, { props: { targetId: 't' }, global: { plugins: [router] } })
  await flushPromises()
  return { w, router }
}

beforeEach(() => {
  setLocale('fr')
  signIn('admin')
  vi.clearAllMocks()
  api.getInventoryTarget.mockResolvedValue({ data: {
    id: 't', kind: 'host', name: 'srv', status: 'incomplete', issues: [{ section: 'apps', problem: 'unknown' }], shared_kernel: false,
    packages: 3, containers: 0, sections: [section({ name: 'apps', status: 'unknown', reason: 'occ failed', last_ok_at: at }), section({})],
  } })
})

it('shows an unreadable value as unknown, with the last known one dated', async () => {
  api.getInventoryComponents.mockResolvedValue({ data: { items: [
    item({ id: 2, kind: 'app', name: 'mail', scope: 'nextcloud', version: undefined, last_known_version: '5.1', last_known_at: at }),
  ] } })
  const { w } = await mountPanel()
  expect(w.find('[data-test="section-apps"]').text()).toContain('Lecture impossible')
  expect(w.find('[data-test="section-apps"]').text()).toContain('Dernière lecture réussie le')
  expect(w.find('[data-test="section-packages"]').text()).toContain('3 éléments')
  const row = w.find('tbody tr').text()
  expect(row).toContain('Inconnue')
  expect(row).toMatch(/5\.1 le \d/)
})

it('appends the next page and drops the answer of an outdated search', async () => {
  api.getInventoryComponents.mockResolvedValueOnce({ data: { items: [item({})], next_cursor: 'c1' } })
  const { w } = await mountPanel()

  let answerLate!: (v: unknown) => void
  api.getInventoryComponents.mockReturnValueOnce(new Promise((r) => { answerLate = r }))
  await w.find('[data-test="list-more"]').trigger('click')
  expect(api.getInventoryComponents).toHaveBeenLastCalledWith('t', expect.objectContaining({ cursor: 'c1' }), expect.anything())

  api.getInventoryComponents.mockResolvedValueOnce({ data: { items: [item({ id: 9, name: 'web', kind: 'container' })] } })
  await w.find('select').setValue('container')
  await flushPromises()
  answerLate({ data: { items: [item({ id: 5, name: 'late' })] } })
  await flushPromises()
  expect(w.findAll('tbody tr').map((r) => r.find('.fw-medium').text())).toEqual(['web'])
})

it('keeps the search in the address, and shows the rows it had while the next ones load', async () => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
  try {
    api.getInventoryComponents.mockResolvedValue({ data: { items: [item({})] } })
    const { w, router } = await mountPanel('/?kind=package&q=ssl')
    expect(api.getInventoryComponents).toHaveBeenCalledWith('t', { kind: 'package', name: 'ssl', cursor: undefined }, expect.anything())

    api.getInventoryComponents.mockReturnValue(new Promise(() => {}))
    await w.find('[data-test="component-search"]').setValue('open')
    expect(api.getInventoryComponents).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(300)
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ kind: 'package', q: 'open' })
    expect(api.getInventoryComponents).toHaveBeenLastCalledWith('t', expect.objectContaining({ name: 'open' }), expect.anything())
    expect(w.find('tbody tr').text()).toContain('openssl')
  } finally {
    vi.useRealTimers()
  }
})

it('keeps the rows and offers to retry when the next ones cannot be read', async () => {
  api.getInventoryComponents.mockResolvedValueOnce({ data: { items: [item({})], next_cursor: 'c1' } })
  const { w } = await mountPanel()
  api.getInventoryComponents.mockRejectedValueOnce(new Error('down'))
  await w.get('[data-test="list-more"]').trigger('click')
  await flushPromises()
  expect(w.findAll('tbody tr')).toHaveLength(1)

  api.getInventoryComponents.mockResolvedValueOnce({ data: { items: [item({ id: 2, name: 'zlib' })] } })
  await w.get('[data-test="list-more"]').trigger('click')
  await flushPromises()
  expect(w.findAll('tbody tr')).toHaveLength(2)
  expect(w.find('[data-test="list-more"]').exists()).toBe(false)
})
