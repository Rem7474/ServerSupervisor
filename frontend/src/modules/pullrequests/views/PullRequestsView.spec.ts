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
  data: { pull_request: pull(), body: 'text', body_truncated: false, alerts: [], ...o },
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
})
