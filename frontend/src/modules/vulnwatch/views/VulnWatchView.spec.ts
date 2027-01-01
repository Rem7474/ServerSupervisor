import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useConfirmDialog } from '../../../composables/useConfirmDialog'
import { visibleNavSections } from '../../../config/navigation'
import { setLocale } from '../../../i18n'
import { can } from '../../../shared/auth'
import { signIn } from '../../../shared/auth/testing'
import { queryClient } from '../../../shared/data/queryClient'
import type { Vulnerability, VulnContext, VulnDecision, VulnSummary } from '../../../types/generated'

const api = vi.hoisted(() => ({
  getSummary: vi.fn(), getItems: vi.fn(), getRuns: vi.fn(), acceptRisk: vi.fn(), revokeDecision: vi.fn(),
  saveComment: vi.fn(), deleteItem: vi.fn(), getContext: vi.fn(), saveContext: vi.fn(),
}))
vi.mock('../api', () => ({ vulnwatchApi: api }))

import manifest from '../manifest'
import { searchItems } from '../search'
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

async function mountAt(url = '/security/watch', role = 'admin') {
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
  return { w, router }
}

const mountView = async (url?: string, role?: string) => (await mountAt(url, role)).w
const products = (w: Awaited<ReturnType<typeof mountView>>) => w.findAll('[data-test=item] .fw-medium').map((x) => x.text())
const decision = (o: Partial<VulnDecision> = {}): VulnDecision => ({
  accepted_at: inHours(-48), accepted_by: 'remy', reason: 'réseau isolé', priority: 'P2',
  priority_raised: false, review_due: false, ...o,
})

beforeEach(() => {
  queryClient.clear()
  setLocale('fr')
  vi.resetAllMocks()
  api.getSummary.mockResolvedValue({ data: summary() })
  api.getItems.mockResolvedValue({ data: [] })
  api.getRuns.mockResolvedValue({ data: [] })
  api.getContext.mockResolvedValue({ data: context() })
})

describe('list', () => {
  it('keeps the colour of a priority for when something has it', async () => {
    const w = await mountView()
    expect(w.get('[data-test="count-P0"] .badge').classes()).toContain('text-secondary')
    expect(w.get('[data-test="count-P1"] .badge').classes()).toContain('text-danger')
  })

  it('puts the most urgent first and words each due date', async () => {
    api.getItems.mockResolvedValue({ data: [
      vuln({ id: 1, product: 'sans-echeance', priority: 'P3' }),
      vuln({ id: 2, product: 'plus-tard', priority: 'P1', due_at: inHours(49.5) }),
      vuln({ id: 3, product: 'retard', priority: 'P1', due_at: inHours(-50) }),
      vuln({ id: 4, product: 'urgent', priority: 'P0', due_at: inHours(14.2) }),
    ] })
    const rows = (await mountView()).findAll('[data-test=item]')
    expect(rows.map((r) => r.find('.fw-medium').text())).toEqual(['urgent', 'retard', 'plus-tard', 'sans-echeance'])
    expect(rows.map((r) => r.get('[data-test="cell-due"]').text())).toEqual(['dans 14 h', 'En retard de 2 j', 'dans 2 j', 'Aucune'])
    expect(rows[1]!.get('[data-test="cell-due"] span').classes()).toContain('text-danger')
  })

  it('shows what the watch wrote as text and links only https sources', async () => {
    api.getItems.mockResolvedValue({ data: [vuln({
      product: '<img src=x onerror=alert(1)>', identifiers: ['CVE-1', 'GHSA-2'], action: '<b>sudo</b>',
      status_reason: '<i>lu</i>',
      sources: ['https://example.org/avis', 'http://example.org/clair', 'javascript:alert(1)', 'https://u:p@example.org/'],
    })] })
    const w = await mountView()
    await w.get('[data-test=item] button').trigger('click')
    await flushPromises()

    expect(w.text()).toContain('CVE-1 +1')
    expect(w.get('[data-test=detail]').text()).toContain('CVE-1, GHSA-2')
    expect(w.text()).toContain('<img src=x onerror=alert(1)>')
    expect(w.get('[data-test=action]').text()).toBe('<b>sudo</b>')
    expect(w.get('[data-test=proof]').text()).toBe('<i>lu</i>')
    expect(w.text()).toContain('Aucun <b>P0</b>.')
    expect(w.text()).toContain('<script>x()</script>')
    expect(w.find('b, i, img, script').exists()).toBe(false)
    const links = w.findAll('[data-test=source] a')
    expect(links.map((a) => [a.text(), a.attributes('rel')])).toEqual([['example.org', 'noopener noreferrer']])
    expect(w.findAll('[data-test=source]')[2]!.text()).toBe('javascript:alert(1)')
  })

  it('links the pull requests of a line to GitHub, their titles as text', async () => {
    api.getItems.mockResolvedValue({ data: [vuln({ pull_requests: [
      { id: 1, repository: 'octo/app', number: 58, title: '<img src=x>', state: 'open', html_url: 'https://github.com/octo/app/pull/58' },
      { id: 2, repository: 'octo/app', number: 41, title: 'y', state: 'merged', html_url: 'https://github.com/octo/app/pull/41' },
    ] })] })
    const w = await mountView('/security/watch?item=1')
    const links = w.get('[data-test="detail"]').findAll('[data-test="pull-link"]')
    expect(links[0]!.get('a').attributes('href')).toBe('https://github.com/octo/app/pull/58')
    expect(links[0]!.text()).toContain('<img src=x>')
    expect(links[0]!.find('img').exists()).toBe(false)
    expect(links[0]!.text()).not.toContain('Fusionnée')
    expect(links[1]!.text()).toContain('Fusionnée')
    // The list names them too, without their titles.
    expect(w.get('[data-test="item"]').text()).toContain('octo/app #58')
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
    expect(w.get('[data-test="cell-versions"]').text()).toContain('inconnue → 4.2')
    expect(w.text()).toContain('À vérifier')
  })

  it('says that the version depends on the machine when they differ', async () => {
    const on = (name: string, installed_version: string) => ({ host_id: name, name, kind: 'host', installed_version })
    api.getItems.mockResolvedValue({ data: [
      vuln({ id: 1, machines: [on('a', '1.0'), on('b', '2.0')], fixed_version: '3.0' }),
      vuln({ id: 2, machines: [on('a', '1.0'), on('b', '1.0')], fixed_version: '3.0' }),
    ] })
    const cells = (await mountView()).findAll('[data-test="cell-versions"]').map((c) => c.text())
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

describe('filters', () => {
  const lines = () => [
    vuln({ id: 1, product: 'nginx', priority: 'P1', machines: [{ host_id: 'h1', name: 'web', kind: 'host', installed_version: '' }] }),
    vuln({ id: 2, product: 'redis', status: 'to_check', location: 'site.example' }),
    vuln({ id: 3, product: 'accepte', accepted: true, decision: decision() }),
    vuln({ id: 4, product: 'corrige', status: 'fixed' }),
  ]
  beforeEach(() => api.getItems.mockResolvedValue({ data: lines() }))

  it('lists by default what is still to handle, and reads the other statuses from the address', async () => {
    expect(products(await mountView())).toEqual(['nginx', 'redis'])
    expect(products(await mountView('/security/watch?status=accepted'))).toEqual(['accepte'])
    expect(products(await mountView('/security/watch?status=fixed'))).toEqual(['corrige'])
    expect(products(await mountView('/security/watch?machine=site.example'))).toEqual(['redis'])
    expect(products(await mountView('/security/watch?machine=web&product=nginx'))).toEqual(['nginx'])
  })

  it('keeps what is chosen in the address, and a counter toggles its priority', async () => {
    const { w, router } = await mountAt()
    await w.get('[data-test=count-P1]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ priority: 'P1' })
    expect(products(w)).toEqual(['nginx'])
    await w.get('[data-test=count-P1]').trigger('click')
    await flushPromises()
    await w.get('[data-test=filter-product]').setValue('redis')
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ product: 'redis' })
    expect(products(w)).toEqual(['redis'])
  })

  it('says that the filters hide everything, and clears them all at once', async () => {
    const { w, router } = await mountAt('/security/watch?priority=P0&product=nginx&status=all')
    expect(w.get('[data-test=no-match]').text()).toContain('Aucune vulnérabilité ne correspond aux filtres')
    await w.get('[data-test=no-match] button').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({})
    expect(products(w)).toEqual(['nginx', 'redis'])
  })
})

describe('decision', () => {
  const at = (url = '/security/watch?item=1', role = 'admin') => mountAt(url, role)
  const form = (w: Awaited<ReturnType<typeof mountView>>) => w.get('[data-test=decision-form]')

  it('brings an accepted risk back in the open list once the server says it no longer applies', async () => {
    api.getItems.mockResolvedValue({ data: [
      vuln({ id: 1, product: 'monte', priority: 'P1', decision: decision({ priority_raised: true }) }),
      vuln({ id: 2, product: 'echue', decision: decision({ review_due: true, review_on: '2026-03-05' }) }),
    ] })
    const notices = (await mountView()).findAll('[data-test=decision-notice]').map((n) => n.text())
    expect(notices).toEqual(['Risque accepté en P2, priorité relevée depuis', 'Décision à revoir depuis le 5 mars 2026'])
  })

  it('offers to accept from the foot of the window on a phone and brings the form into view', async () => {
    vi.stubGlobal('matchMedia', (query: string) => ({ matches: query.includes('max-width'), addEventListener: () => {}, removeEventListener: () => {} }))
    const scroll = vi.fn()
    Element.prototype.scrollIntoView = scroll
    api.getItems.mockResolvedValue({ data: [vuln({ priority: 'P2' })] })
    const { w } = await at()
    expect(w.find('[data-test=accept]').exists()).toBe(false)
    expect(w.get('[data-test=delete]').classes()).toContain('btn-ghost-danger')
    await w.get('.modal-footer [data-test=accept-footer]').trigger('click')
    await flushPromises()
    expect(w.find('[data-test=decision-form]').exists()).toBe(true)
    expect(scroll).toHaveBeenCalled()
    expect(w.find('[data-test=accept-footer]').exists()).toBe(false)
    vi.unstubAllGlobals()
  })

  it('accepts at the priority shown, and keeps what was typed when refused', async () => {
    api.getItems.mockResolvedValue({ data: [vuln({ priority: 'P2' })] })
    api.acceptRisk.mockRejectedValueOnce({ response: { status: 409, data: { error: 'priorité changée' } } })
    const { w } = await at()
    await w.get('[data-test=accept]').trigger('click')
    expect(form(w).get('input[type=date]').attributes('min')).toBe(day(0))
    await form(w).get('textarea').setValue('  service\ninterne  ')
    api.getItems.mockResolvedValue({ data: [vuln({ priority: 'P1' })] })
    await form(w).trigger('submit')
    await flushPromises()
    expect(api.acceptRisk).toHaveBeenCalledWith(1, { reason: 'service interne', priority: 'P2', review_on: undefined })
    expect(w.get('[data-test=decision-error]').text()).toBe('priorité changée')
    expect(form(w).get('textarea').element.value).toBe('  service\ninterne  ')
    expect(form(w).text()).toContain('en P1')

    api.acceptRisk.mockResolvedValue({ data: vuln({}) })
    api.getItems.mockResolvedValue({ data: [vuln({ priority: 'P1', accepted: true, decision: decision({ priority: 'P1' }) })] })
    await form(w).trigger('submit')
    await flushPromises()
    expect(api.acceptRisk).toHaveBeenLastCalledWith(1, { reason: 'service interne', priority: 'P1', review_on: undefined })
    expect(w.find('[data-test=decision-form]').exists()).toBe(false)
    expect(w.get('[data-test=decision]').text()).toContain('Risque accepté en P1')
  })

  it('withdraws a decision only once confirmed', async () => {
    api.getItems.mockResolvedValue({ data: [vuln({ accepted: true, decision: decision() })] })
    api.revokeDecision.mockResolvedValue({ data: vuln({}) })
    const { w } = await at()
    await w.get('[data-test=revoke]').trigger('click')
    useConfirmDialog().onCancel()
    await flushPromises()
    expect(api.revokeDecision).not.toHaveBeenCalled()
    await w.get('[data-test=revoke]').trigger('click')
    useConfirmDialog().onConfirm()
    await flushPromises()
    expect(api.revokeDecision).toHaveBeenCalledWith(1)
  })

  it('keeps a refused comment in its box', async () => {
    api.getItems.mockResolvedValue({ data: [vuln({})] })
    api.saveComment.mockRejectedValue(new Error('hors ligne'))
    const { w } = await at()
    const box = w.get('[data-test=comment-form] textarea')
    await box.setValue('à voir lundi')
    await w.get('[data-test=comment-form]').trigger('submit')
    await flushPromises()
    expect(api.saveComment).toHaveBeenCalledWith(1, 'à voir lundi')
    expect((box.element as HTMLTextAreaElement).value).toBe('à voir lundi')
    expect(w.get('[data-test=comment-form]').text()).toContain('hors ligne')
  })

  it('offers no action without the right to manage', async () => {
    api.getItems.mockResolvedValue({ data: [vuln({ decision: decision(), owner_comment: 'noté' })] })
    setActivePinia(createPinia())
    const { w } = await at('/security/watch?item=1', 'viewer')
    const detail = w.get('[data-test=detail]')
    expect(detail.text()).toContain('réseau isolé')
    expect(detail.get('[data-test=comment]').text()).toContain('noté')
    expect(detail.find('form, textarea').exists()).toBe(false)
    expect(detail.findAll('button').map((b) => b.text() || b.attributes('aria-label'))).toEqual(['Fermer', 'Fermer'])
  })
})

describe('detail', () => {
  it('says that the address names no line', async () => {
    api.getItems.mockResolvedValue({ data: [vuln({})] })
    const w = await mountView('/security/watch?item=99')
    expect(w.find('[data-test=unknown-item]').exists()).toBe(true)
    expect(w.find('[data-test=delete]').exists()).toBe(false)
  })

  it('deletes after a warning that the watch may add the line again', async () => {
    api.getItems.mockResolvedValue({ data: [vuln({ product: 'nginx' })] })
    api.deleteItem.mockResolvedValue({})
    const { w, router } = await mountAt('/security/watch?item=1')
    await w.get('[data-test=delete]').trigger('click')
    expect(useConfirmDialog().message.value).toContain('nginx (CVE-1)')
    expect(useConfirmDialog().message.value).toContain('Le prochain passage peut l\'ajouter à nouveau.')
    api.getItems.mockResolvedValue({ data: [] })
    useConfirmDialog().onConfirm()
    await flushPromises()
    expect(api.deleteItem).toHaveBeenCalledWith(1)
    expect(router.currentRoute.value.query).toEqual({})
  })

  it('opens a recently closed line from the head of the page', async () => {
    const closed = vuln({ id: 7, product: 'openssl', status: 'fixed', status_reason: '3.0.14 relevée' })
    api.getSummary.mockResolvedValue({ data: { ...summary(), recently_closed: [closed] } })
    api.getItems.mockResolvedValue({ data: [closed] })
    const { w, router } = await mountAt()
    const head = w.get('[data-test=recently-closed]')
    expect(head.get('summary').text()).toBe('1 vulnérabilité close récemment')
    expect(head.text()).toContain('3.0.14 relevée')
    await head.get('button').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ item: '7' })
    expect(w.get('[data-test=proof]').text()).toBe('3.0.14 relevée')
  })
})

describe('search', () => {
  it('finds a line by identifier, and reads nothing without the right', async () => {
    api.getItems.mockResolvedValue({ data: [vuln({ id: 5, product: 'nginx', identifiers: ['CVE-9', 'GHSA-z'] })] })
    setActivePinia(createPinia())
    signIn('viewer')
    expect(await searchItems()).toEqual([])
    expect(api.getItems).not.toHaveBeenCalled()
    signIn('admin')
    const [found] = await searchItems()
    expect(found).toMatchObject({ label: 'nginx', to: '/security/watch?item=5', keywords: ['CVE-9', 'GHSA-z'] })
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
