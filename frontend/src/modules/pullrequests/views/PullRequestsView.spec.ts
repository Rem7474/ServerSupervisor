import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { setLocale } from '../../../i18n'
import { signIn } from '../../../shared/auth/testing'
import { queryClient } from '../../../shared/data/queryClient'
import { overview, pull, repository } from '../testing'

const api = vi.hoisted(() => ({ getOverview: vi.fn(), getPulls: vi.fn(), getPull: vi.fn(), refresh: vi.fn() }))
vi.mock('../api', () => ({ pullRequestsApi: api }))

import PullRequestsView from './PullRequestsView.vue'

async function mountAt(url = '/pull-requests') {
  setActivePinia(createPinia())
  signIn('admin')
  const stub = { template: '<div />' }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: ['/pull-requests', '/settings'].map((path) => ({ path, component: stub })),
  })
  await router.push(url)
  const w = mount(PullRequestsView, { global: { plugins: [router] } })
  await flushPromises()
  return { w, router }
}

const detail = (o: Record<string, unknown> = {}) => ({
  data: { pull_request: pull(), body: 'text', body_truncated: false, alerts: [], vulnerabilities: [], ...o },
})

beforeEach(() => {
  setLocale('fr')
  queryClient.clear()
  vi.resetAllMocks()
  api.getOverview.mockResolvedValue({ data: overview() })
  api.getPulls.mockResolvedValue({ data: [pull()] })
})

describe('pull requests', () => {
  it('filters the list from the address', async () => {
    // Claude sees no repository: the list narrows by who opened.
    api.getOverview.mockResolvedValue({ data: overview({ repositories: [repository({ claude_visible: false })] }) })
    api.getPulls.mockResolvedValue({ data: [pull({ id: 1, title: 'by hand' }), pull({ id: 2, title: 'by a bot', bot: true })] })
    const { w } = await mountAt('/pull-requests?show=bots')
    expect(w.findAll('[data-test="pull"]').map((r) => r.text())).toHaveLength(1)
    expect(w.text()).toContain('by a bot')
    expect(w.text()).not.toContain('by hand')
  })

  it('leads to the settings while no repository is tracked, and after a failed read', async () => {
    api.getOverview.mockResolvedValue({ data: overview({ repositories: [] }) })
    const empty = await mountAt()
    expect(empty.w.get('a[href="/settings?tab=integrations"]').text()).toContain('Ouvrir les intégrations')

    queryClient.clear()
    api.getOverview.mockResolvedValue({ data: overview({ repositories: [repository({ last_error_reason: 'not_found' })] }) })
    const { w } = await mountAt()
    expect(w.get('[data-test="unread"]').text()).toContain('1 dépôt n\'a pas pu être lu')
    expect(w.get('[data-test="unread"] a').attributes('href')).toBe('/settings?tab=integrations')
    // What was read before stays listed.
    expect(w.findAll('[data-test="pull"]')).toHaveLength(1)
  })

  it('tells why a refresh failed', async () => {
    api.refresh.mockRejectedValue({ response: { status: 500 } })
    const { w } = await mountAt()
    await w.get('[data-test="refresh"]').trigger('click')
    await flushPromises()
    expect(w.text()).toContain('L\'actualisation a échoué')
  })

  it('shows the text of a pull request as text', async () => {
    api.getPull.mockResolvedValue(detail({ body: '<img src=x onerror=alert(1)>' }))
    const { w } = await mountAt('/pull-requests?item=1')
    const body = w.get('[data-test="body"]')
    expect(body.text()).toBe('<img src=x onerror=alert(1)>')
    expect(body.find('img').exists()).toBe(false)
    expect(w.text()).not.toContain('Lisez la suite')
  })

  it.each([
    ['disabled', 'désactivées'],
    ['refused', 'ne permet pas de lire les alertes'],
    ['unknown', 'ne sont pas lues'],
    ['active', 'Aucune alerte ouverte'],
  ])('says why no alert is listed when the alerts are %s', async (alerts_state, text) => {
    api.getOverview.mockResolvedValue({ data: overview({ repositories: [repository({ alerts_state })] }) })
    api.getPull.mockResolvedValue(detail())
    const { w } = await mountAt('/pull-requests?item=1')
    expect(w.get('[data-test="no-alert"]').text()).toContain(text)
  })

  it('warns when packages or the end of the text are missing', async () => {
    api.getPull.mockResolvedValue(detail({
      pull_request: pull({
        updates_read: 'not_read',
        updates: [{ package: 'vite', ecosystem: 'npm', from_version: '', to_version: '6.0.1', scope: 'development' }],
      }),
      body_truncated: true,
    }))
    const { w } = await mountAt('/pull-requests?item=1')
    expect(w.text()).toContain('Tous les paquets n\'ont pas pu être lus')
    expect(w.get('[data-test="update"]').text()).toContain('→ 6.0.1')
    expect(w.text()).toContain('sur GitHub')
  })

  it('shows why a pull request cannot be opened', async () => {
    api.getPull.mockRejectedValue({ response: { status: 404, data: { error: 'pull request inconnue' } } })
    const { w } = await mountAt('/pull-requests?item=9')
    await vi.waitFor(() => expect(w.get('[role="dialog"]').text()).toContain('pull request inconnue'), { timeout: 5000 })
  })

  const check = (result: string, o: Record<string, unknown> = {}) => ({
    head_sha: 'abc', result, reason: `<b>${result}</b>`, checked_at: '2026-12-02T10:00:00Z', checked_by: 'claude', outdated: false, ...o,
  })
  const bot = (id: number, o: Record<string, unknown> = {}) =>
    pull({ id, title: `pull ${id}`, bot: true, updates_read: 'read', ...o })
  const examined = [
    bot(1, { check: check('fixes'), priority: 'P1' }),
    bot(2, { check: check('fixes_partly', { outdated: true }), to_examine: true }),
    bot(3, { check: check('none_found') }),
    bot(4, { check: check('not_verifiable') }),
    bot(5, { to_examine: true }),
    bot(6, { claude_visible: false }),
    pull({ id: 7, title: 'pull 7' }),
  ]

  it('tells each examination apart, and never shows a missing one as safe', async () => {
    api.getPulls.mockResolvedValue({ data: examined })
    const { w } = await mountAt()
    const rows = w.findAll('[data-test="pull"]').map((r) => r.text())
    expect(rows[0]).toContain('P1')
    expect(rows[0]).toContain('Corrige une faille')
    expect(rows[1]).toContain('Corrige en partie')
    expect(rows[1]).toContain('Modifiée depuis l\'examen')
    expect(rows[2]).toContain('Aucune faille trouvée')
    expect(rows[3]).toContain('Non vérifiable')
    expect(rows[4]).toContain('Pas encore examinée')
    expect(rows[5]).toContain('Non visible par Claude')
    expect(rows[6]).not.toContain('examinée')
    for (const row of rows.slice(3)) expect(row).not.toContain('Aucune faille')
  })

  it('filters by examination, with counts, from the address', async () => {
    api.getPulls.mockResolvedValue({ data: examined })
    const { w, router } = await mountAt('/pull-requests?show=fixes')
    expect(w.findAll('[data-test="pull"]')).toHaveLength(2)
    expect(w.findAll('[data-test="count"]').map((c) => c.text())).toEqual(['2', '2', '7'])
    await w.findAll('[data-test="scopes"] button')[1]!.trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.show).toBe('examine')
    expect(w.findAll('[data-test="pull"]').map((r) => r.text().match(/pull \d/)?.[0])).toEqual(['pull 2', 'pull 5'])
  })

  it('puts the most urgent first, and leaves the others in their order', async () => {
    api.getPulls.mockResolvedValue({ data: [bot(1), bot(2, { priority: 'P2' }), bot(3), bot(4, { priority: 'P0' })] })
    const { w } = await mountAt()
    expect(w.findAll('[data-test="pull"]').map((r) => r.text().match(/pull \d/)?.[0])).toEqual(['pull 4', 'pull 2', 'pull 1', 'pull 3'])
  })

  it('shows nothing about examinations while Claude sees no repository', async () => {
    api.getOverview.mockResolvedValue({ data: overview({ repositories: [repository({ claude_visible: false })], waiting: 2 }) })
    api.getPulls.mockResolvedValue({ data: [bot(1, { claude_visible: false })] })
    const { w } = await mountAt('/pull-requests?show=examine')
    expect(w.findAll('[data-test="pull"]')).toHaveLength(1)
    expect(w.text()).not.toContain('À examiner')
    expect(w.text()).not.toContain('Non visible par Claude')
    expect(w.find('[data-test="waiting"]').exists()).toBe(false)
  })

  it('warns about pull requests waiting for an examination', async () => {
    expect((await mountAt()).w.find('[data-test="waiting"]').exists()).toBe(false)
    queryClient.clear()
    api.getOverview.mockResolvedValue({ data: overview({ waiting: 1 }) })
    const { w } = await mountAt()
    expect(w.get('[data-test="waiting"]').text()).toContain('1 pull request attend un examen depuis plus de 2 jours')
  })

  it('details the examination and the linked lines of the watch', async () => {
    api.getPull.mockResolvedValue(detail({
      pull_request: examined[1],
      vulnerabilities: [{ id: 4, product: 'Axios', identifiers: ['CVE-1'], priority: 'P1', status: 'open', accepted: false }],
    }))
    const { w } = await mountAt('/pull-requests?item=2')
    const exam = w.get('[data-test="exam"]')
    expect(exam.text()).toContain('<b>fixes_partly</b>')
    expect(exam.find('b').exists()).toBe(false)
    expect(exam.text()).toContain('Examinée le')
    expect(exam.text()).toContain('Modifiée depuis l\'examen')
    expect(w.get('[data-test="linked"] a').attributes('href')).toBe('/security/watch?item=4')
  })
})
