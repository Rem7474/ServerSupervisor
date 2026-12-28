import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { setLocale } from '../../../i18n'
import { signIn } from '../../../shared/auth/testing'
import { queryClient } from '../../../shared/data/queryClient'
import type { GitOverview, GitPullRequest, GitRepository } from '../../../types/generated'

const api = vi.hoisted(() => ({
  getOverview: vi.fn(), getPulls: vi.fn(), getPull: vi.fn(), startConnection: vi.fn(), completeConnection: vi.fn(),
  completeInstallation: vi.fn(), getAccountRepositories: vi.fn(), selectRepositories: vi.fn(),
}))
vi.mock('../api', () => ({ pullRequestsApi: api }))

import PullRequestsView from './PullRequestsView.vue'

const repository = (o: Partial<GitRepository> = {}): GitRepository => ({
  id: 'r1', account_id: 'a1', full_name: 'octo/app', private: false, claude_visible: true,
  html_url: 'https://github.com/octo/app', alerts_state: 'active', alerts_settings_url: '', last_error_reason: '', ...o,
})
const overview = (o: Partial<GitOverview> = {}): GitOverview => ({
  accounts: [], repositories: [repository()], refreshing: false, public_url: window.location.origin, ...o,
})
const pull = (o: Partial<GitPullRequest>): GitPullRequest => ({
  id: 1, repository_id: 'r1', repository: 'octo/app', number: 1, title: 'x', author: 'octo', bot: false, draft: false,
  ci_state: 'success', mergeable: 'mergeable', state: 'open', base_ref: 'main', head_ref: 'x', html_url: '',
  created_at: '2026-12-01T00:00:00Z', updated_at: '2026-12-01T00:00:00Z', updates_read: 'not_applicable', updates: [], ...o,
})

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

beforeEach(() => {
  setLocale('fr')
  queryClient.clear()
  vi.resetAllMocks()
  api.getOverview.mockResolvedValue({ data: overview() })
  api.getPulls.mockResolvedValue({ data: [] })
})

describe('pull requests', () => {
  it('filters the list from the address', async () => {
    api.getPulls.mockResolvedValue({ data: [pull({ id: 1, title: 'by hand' }), pull({ id: 2, title: 'by a bot', bot: true })] })
    const { w } = await mountAt('/pull-requests?show=bots')
    expect(w.findAll('[data-test="pull"]').map((r) => r.text())).toHaveLength(1)
    expect(w.text()).toContain('by a bot')
    expect(w.text()).not.toContain('by hand')
  })

  it('shows the text of a pull request as text', async () => {
    api.getPulls.mockResolvedValue({ data: [pull({})] })
    api.getPull.mockResolvedValue({
      data: { pull_request: pull({}), body: '<img src=x onerror=alert(1)>', body_truncated: false, alerts: [] },
    })
    const { w } = await mountAt('/pull-requests?item=1')
    const body = w.get('[data-test="body"]')
    expect(body.text()).toBe('<img src=x onerror=alert(1)>')
    expect(body.find('img').exists()).toBe(false)
  })

  it('sends what GitHub returns once, and takes it out of the address', async () => {
    api.completeInstallation.mockResolvedValue({ data: { account_id: 'a1' } })
    api.getAccountRepositories.mockResolvedValue({ data: [] })
    const { router } = await mountAt('/pull-requests?installation_id=77&setup_action=install')
    expect(api.completeInstallation).toHaveBeenCalledExactlyOnceWith(77)
    expect(router.currentRoute.value.query).toEqual({ tab: 'repositories' })
  })

  it('does not offer to connect from another address than the public one', async () => {
    api.getOverview.mockResolvedValue({ data: overview({ repositories: [], public_url: 'https://elsewhere.example.com' }) })
    const { w } = await mountAt()
    expect(w.get('[data-test="connect"]').attributes('disabled')).toBeDefined()
    expect(w.text()).toContain('https://elsewhere.example.com')
  })

  it('sends only the repositories whose ticks changed', async () => {
    api.getOverview.mockResolvedValue({
      data: overview({
        accounts: [{ id: 'a1', name: 'octo', kind: 'token', installed: true, manage_url: '', last_error_reason: '' }],
      }),
    })
    api.getAccountRepositories.mockResolvedValue({ data: [
      { full_name: 'octo/app', private: false, tracked: true, claude_visible: true },
      { full_name: 'octo/secret', private: true, tracked: false, claude_visible: false },
    ] })
    api.selectRepositories.mockResolvedValue({})
    const { w } = await mountAt('/pull-requests?tab=repositories')
    await w.get('[data-test="choose"]').trigger('click')
    await flushPromises()
    await w.findAll('[data-test="option"] input')[2]!.setValue(true)
    await w.get('form.modal-dialog').trigger('submit')
    await flushPromises()
    expect(api.selectRepositories).toHaveBeenCalledExactlyOnceWith('a1', [
      { full_name: 'octo/secret', tracked: true, claude_visible: false },
    ])
  })

  it('shows why the repositories cannot be listed, not an empty list, and saves nothing', async () => {
    api.getOverview.mockResolvedValue({
      data: overview({
        accounts: [{ id: 'a1', name: 'octo', kind: 'token', installed: true, manage_url: '', last_error_reason: '' }],
      }),
    })
    api.getAccountRepositories.mockRejectedValue({ response: { status: 502, data: { error: 'GitHub refused' } } })
    const { w } = await mountAt('/pull-requests?tab=repositories')
    await w.get('[data-test="choose"]').trigger('click')
    await vi.waitFor(() => expect(w.get('form.modal-dialog').text()).toContain('GitHub refused'), { timeout: 5000 })
    const dialog = w.get('form.modal-dialog')
    expect(dialog.text()).not.toContain('Aucun dépôt accessible')
    expect(dialog.text()).not.toContain('suivi')
    expect(dialog.get('button[type="submit"]').attributes('disabled')).toBeDefined()
  })
})
