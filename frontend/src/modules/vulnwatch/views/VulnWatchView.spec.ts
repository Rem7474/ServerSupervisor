import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { visibleNavSections } from '../../../config/navigation'
import { setLocale } from '../../../i18n'
import { can } from '../../../shared/auth'
import { signIn } from '../../../shared/auth/testing'
import { queryClient } from '../../../shared/data/queryClient'
import type { Vulnerability, VulnContext, VulnSummary } from '../../../types/generated'

const api = vi.hoisted(() => ({ getSummary: vi.fn(), getItems: vi.fn(), getContext: vi.fn(), saveContext: vi.fn() }))
vi.mock('../api', () => ({ vulnwatchApi: api }))

import manifest from '../manifest'
import VulnWatchView from './VulnWatchView.vue'

const HOUR = 3_600_000
const inHours = (n: number) => new Date(Date.now() + n * HOUR).toISOString()
const day = (ago: number) => {
  const d = new Date(Date.now() - ago * 24 * HOUR)
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

const vuln = (o: Partial<Vulnerability>): Vulnerability => ({
  id: 1, identifiers: ['CVE-1'], product: 'x', location: '', machines: [], priority: 'P2', status: 'open', status_reason: '',
  installed_version: '', fixed_version: '', action: '', sources: [], first_seen_at: inHours(-30), updated_at: inHours(-3),
  last_checked_at: inHours(-3), accepted: false, owner_comment: '', ...o,
})
const summary = (o: { age?: number; p3?: number } = {}): VulnSummary => ({
  counts: { p0: 0, p1: 1, p2: 1, p3: o.p3 ?? 0 },
  accepted: 0,
  recently_closed: [],
  last_run: {
    run_date: day(o.age ?? 0), verdict: 'Aucun <b>P0</b>.', not_verified: ['<script>x()</script>'],
    counts: { p0: 0, p1: 1, p2: 1, p3: 0 }, recorded_at: inHours(-1), recorded_by: 'remy',
  },
})
const context = (o: Partial<VulnContext> = {}): VulnContext => ({ body: 'rien d\'exposé', version: 3, updated_by: '', ...o })

async function mountView(url = '/security/watch', role = 'admin') {
  setActivePinia(createPinia())
  signIn(role)
  const stub = { template: '<div />' }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: ['/security/watch', '/hosts/:id', '/inventory/:id', '/connected-apps'].map((path) => ({ path, component: stub })),
  })
  await router.push(url)
  const w = mount(VulnWatchView, { global: { plugins: [router] } })
  await flushPromises()
  return w
}

beforeEach(() => {
  queryClient.clear()
  setLocale('fr')
  vi.resetAllMocks()
  api.getSummary.mockResolvedValue({ data: summary() })
  api.getItems.mockResolvedValue({ data: [] })
  api.getContext.mockResolvedValue({ data: context() })
})

describe('list', () => {
  it('puts the most urgent first and words each due date', async () => {
    api.getItems.mockResolvedValue({ data: [
      vuln({ id: 1, product: 'sans-echeance', priority: 'P3' }),
      vuln({ id: 2, product: 'plus-tard', priority: 'P1', due_at: inHours(49.5) }),
      vuln({ id: 3, product: 'retard', priority: 'P1', due_at: inHours(-50) }),
      vuln({ id: 4, product: 'urgent', priority: 'P0', due_at: inHours(14.2) }),
    ] })
    const rows = (await mountView()).findAll('[data-test=item]')
    expect(rows.map((r) => r.find('.fw-medium').text())).toEqual(['urgent', 'retard', 'plus-tard', 'sans-echeance'])
    expect(rows.map((r) => r.get('.cell-due').text())).toEqual(['dans 14 h', 'En retard de 2 j', 'dans 2 j', 'Aucune'])
    expect(rows[1]!.get('.cell-due span').classes()).toContain('text-danger')
  })

  it('shows what the watch wrote as text and links only https sources', async () => {
    api.getItems.mockResolvedValue({ data: [vuln({
      product: '<img src=x onerror=alert(1)>', identifiers: ['CVE-1', 'GHSA-2'], action: '<b>sudo</b>',
      sources: ['https://example.org/avis', 'http://example.org/clair', 'javascript:alert(1)', 'https://u:p@example.org/'],
    })] })
    const w = await mountView()
    const expand = w.get('button[aria-expanded]')
    expect(expand.attributes('aria-expanded')).toBe('false')
    await expand.trigger('click')

    expect(expand.attributes('aria-expanded')).toBe('true')
    expect(w.text()).toContain('CVE-1 +1')
    expect(w.text()).toContain('<img src=x onerror=alert(1)>')
    expect(w.get('[data-test=action]').text()).toBe('<b>sudo</b>')
    expect(w.text()).toContain('Aucun <b>P0</b>.')
    expect(w.text()).toContain('<script>x()</script>')
    expect(w.find('b, img, script').exists()).toBe(false)
    const links = w.findAll('[data-test=source] a')
    expect(links.map((a) => [a.text(), a.attributes('rel')])).toEqual([['example.org', 'noopener noreferrer']])
    expect(w.findAll('[data-test=source]')[2]!.text()).toBe('javascript:alert(1)')
  })

  it('links a machine to its page and says when a version is unknown', async () => {
    api.getItems.mockResolvedValue({ data: [vuln({
      status: 'to_check', fixed_version: '4.2',
      machines: [
        { host_id: 'h1', name: 'web', kind: 'host', installed_version: '' },
        { host_id: 'pve:n1', name: 'pve', kind: 'proxmox_node', installed_version: '' },
        { name: 'partie', kind: '', installed_version: '' },
      ],
    })] })
    const w = await mountView()
    const machines = w.findAll('[data-test=machine]')
    expect(machines.map((m) => m.find('a').exists() && m.get('a').attributes('href')))
      .toEqual(['/hosts/h1', '/inventory/pve%3An1', false])
    expect(w.get('.cell-versions').text()).toContain('inconnue → 4.2')
    expect(w.text()).toContain('À vérifier')
  })

  it('says that the version depends on the machine when they differ', async () => {
    const on = (name: string, installed_version: string) => ({ host_id: name, name, kind: 'host', installed_version })
    api.getItems.mockResolvedValue({ data: [
      vuln({ id: 1, machines: [on('a', '1.0'), on('b', '2.0')], fixed_version: '3.0' }),
      vuln({ id: 2, machines: [on('a', '1.0'), on('b', '1.0')], fixed_version: '3.0' }),
    ] })
    const cells = (await mountView()).findAll('.cell-versions').map((c) => c.text())
    expect(cells[0]).toContain('selon la machine → 3.0')
    expect(cells[1]).toContain('1.0 → 3.0')
  })

  it('tells how many P3 have no line of their own', async () => {
    api.getSummary.mockResolvedValue({ data: summary({ p3: 5 }) })
    api.getItems.mockResolvedValue({ data: [vuln({ priority: 'P3' })] })
    const w = await mountView()
    expect(w.get('[data-test=uncounted-p3]').text()).toBe('4 vulnérabilités P3 sont seulement comptées, sans détail.')
  })
})

describe('head', () => {
  it('warns once a pass is more than 8 days old', async () => {
    api.getSummary.mockResolvedValue({ data: summary({ age: 8 }) })
    expect((await mountView()).find('[data-test=stale-run]').exists()).toBe(false)
    queryClient.clear()
    api.getSummary.mockResolvedValue({ data: summary({ age: 12 }) })
    expect((await mountView()).get('[data-test=stale-run]').text()).toBe('Dernier passage il y a 12 jours')
  })

  it('says that no pass was recorded, without counters', async () => {
    api.getSummary.mockResolvedValue({ data: { counts: { p0: 0, p1: 0, p2: 0, p3: 0 } } })
    const w = await mountView()
    expect(w.text()).toContain('Aucun passage enregistré')
    expect(w.find('[data-test=count-P0]').exists()).toBe(false)
  })
})

describe('context', () => {
  const open = () => mountView('/security/watch?tab=context')
  const box = (w: Awaited<ReturnType<typeof open>>) => w.get<HTMLTextAreaElement>('textarea')

  it('keeps what is being typed through a refresh and sends the version it started from', async () => {
    const w = await open()
    await box(w).setValue('mon texte')
    api.getContext.mockResolvedValue({ data: context({ body: 'autre', version: 4 }) })
    await queryClient.refetchQueries({ queryKey: ['vulnwatch', 'context'] })
    await flushPromises()
    expect(box(w).element.value).toBe('mon texte')
    expect(api.saveContext).not.toHaveBeenCalled()

    api.saveContext.mockRejectedValue({ response: { status: 409 } })
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(api.saveContext).toHaveBeenCalledExactlyOnceWith({ body: 'mon texte', version: 3 })
    expect(box(w).element.value).toBe('mon texte')
    expect(w.find('[data-test=conflict]').exists()).toBe(true)

    api.getContext.mockRejectedValueOnce(new Error('offline'))
    await w.get('[data-test=conflict] button').trigger('click')
    await flushPromises()
    expect(box(w).element.value).toBe('mon texte')

    await w.get('[data-test=conflict] button').trigger('click')
    await flushPromises()
    expect(box(w).element.value).toBe('autre')
    expect(w.find('[data-test=conflict]').exists()).toBe(false)
  })

  it('saves only on request and then shows the saved version', async () => {
    api.saveContext.mockResolvedValue({ data: context({ body: 'neuf', version: 4, updated_by: 'remy', updated_at: inHours(0) }) })
    const w = await open()
    const save = w.get('[data-test=save-context]')
    expect(save.attributes('disabled')).toBeDefined()
    await box(w).setValue('neuf')
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(box(w).element.value).toBe('neuf')
    expect(w.get('[data-test=context-updated]').text()).toContain('par remy')
    expect(save.attributes('disabled')).toBeDefined()
  })
})

describe('rights', () => {
  it('keeps the page and its menu entry from a viewer', () => {
    setActivePinia(createPinia())
    signIn('viewer')
    expect(can(manifest.routes![0]!.meta!.action as Parameters<typeof can>[0])).toBe(false)
    const menu = visibleNavSections(can, (k) => k).flatMap((s) => s.items.map((i) => i.to))
    expect(menu).not.toContain('/security/watch')
  })
})
