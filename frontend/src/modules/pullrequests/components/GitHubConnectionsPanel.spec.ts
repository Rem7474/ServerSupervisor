import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useConfirmDialog } from '../../../composables/useConfirmDialog'
import { setLocale } from '../../../i18n'
import { signIn } from '../../../shared/auth/testing'
import { queryClient } from '../../../shared/data/queryClient'
import { account, overview, repository } from '../testing'

const api = vi.hoisted(() => ({
  getOverview: vi.fn(), startConnection: vi.fn(), completeConnection: vi.fn(), completeInstallation: vi.fn(),
  getAccountRepositories: vi.fn(), selectRepositories: vi.fn(), setToken: vi.fn(), deleteAccount: vi.fn(),
  addRepository: vi.fn(), setVisibility: vi.fn(), removeRepository: vi.fn(),
}))
vi.mock('../api', () => ({ pullRequestsApi: api }))

import GitHubConnectionsPanel from './GitHubConnectionsPanel.vue'

async function mountAt(query = '') {
  setActivePinia(createPinia())
  signIn('admin')
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/settings', component: { template: '<div />' } }],
  })
  await router.push(`/settings?tab=integrations${query}`)
  const w = mount(GitHubConnectionsPanel, { global: { plugins: [router] } })
  await flushPromises()
  return { w, router }
}

const refused = (error: string) => ({ response: { status: 502, data: { error } } })

beforeEach(() => {
  setLocale('fr')
  queryClient.clear()
  vi.resetAllMocks()
  api.getOverview.mockResolvedValue({ data: overview({ accounts: [account()] }) })
  api.getAccountRepositories.mockResolvedValue({ data: [] })
})

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe('GitHub connections', () => {
  it('shows what is stored without asking GitHub', async () => {
    api.getOverview.mockResolvedValue({
      data: overview({
        accounts: [account({ last_error_reason: 'unauthorized' })],
        repositories: [repository({ alerts_state: 'disabled', alerts_settings_url: 'https://github.com/s' })],
      }),
    })
    const { w } = await mountAt()
    expect(w.get('[data-test="account"]').text()).toContain('GitHub refuse l\'accès')
    expect(w.get('[data-test="repository"]').text()).toContain('Alertes Dependabot désactivées')
    expect(w.find('a[href="https://github.com/s"]').exists()).toBe(true)
    expect(api.getAccountRepositories).not.toHaveBeenCalled()
  })

  it('has nothing to list before the first connection', async () => {
    api.getOverview.mockResolvedValue({ data: overview({ repositories: [] }) })
    const { w } = await mountAt()
    expect(w.text()).toContain('Aucune connexion à GitHub')
    expect(w.find('[data-test="repository"]').exists()).toBe(false)
  })

  it.each([
    ['', 'adresse publique'],
    ['https://elsewhere.example.com', 'https://elsewhere.example.com'],
  ])('does not offer to connect when the public address is %j', async (public_url, text) => {
    api.getOverview.mockResolvedValue({ data: overview({ public_url }) })
    const { w } = await mountAt()
    expect(w.get('[data-test="connect"]').attributes('disabled')).toBeDefined()
    expect(w.text()).toContain(text)
  })

  it('posts the manifest to GitHub, and says when that cannot start', async () => {
    const submit = vi.spyOn(HTMLFormElement.prototype, 'submit').mockImplementation(function (this: HTMLFormElement) {
      expect(this.action).toBe('https://github.com/settings/apps/new?state=s')
      expect((this.elements.namedItem('manifest') as HTMLInputElement).value).toBe('{}')
    })
    api.startConnection.mockRejectedValueOnce({}).mockResolvedValue({
      data: { action_url: 'https://github.com/settings/apps/new?state=s', manifest: '{}' },
    })
    const { w } = await mountAt()
    await w.get('[data-test="connect"]').trigger('click')
    await flushPromises()
    expect(w.text()).toContain('La connexion à GitHub a échoué')
    await w.get('[data-test="connect"]').trigger('click')
    await flushPromises()
    expect(submit).toHaveBeenCalledOnce()
  })

  it('finishes the creation of the application, then goes to install it', async () => {
    const assign = vi.fn()
    vi.stubGlobal('location', { origin: window.location.origin, assign })
    api.completeConnection.mockResolvedValue({ data: { install_url: 'https://github.com/apps/x/installations/new' } })
    const { router } = await mountAt('&code=abc&state=xyz')
    expect(api.completeConnection).toHaveBeenCalledExactlyOnceWith('abc', 'xyz')
    expect(assign).toHaveBeenCalledExactlyOnceWith('https://github.com/apps/x/installations/new')
    expect(router.currentRoute.value.query).toEqual({ tab: 'integrations' })
  })

  it('opens the choice of repositories after an installation', async () => {
    api.completeInstallation.mockResolvedValue({ data: { account_id: 'a1' } })
    const { w, router } = await mountAt('&installation_id=77&setup_action=install')
    expect(api.completeInstallation).toHaveBeenCalledExactlyOnceWith(77)
    expect(router.currentRoute.value.query).toEqual({ tab: 'integrations' })
    expect(w.get('form.modal-dialog').text()).toContain('Dépôts du compte octo')
  })

  it('shows why GitHub was not connected, with a clean address', async () => {
    api.completeConnection.mockRejectedValue(refused('ce lien a expiré'))
    const { w, router } = await mountAt('&code=abc&state=old')
    expect(w.get('[role="alert"]').text()).toBe('ce lien a expiré')
    expect(router.currentRoute.value.query).toEqual({ tab: 'integrations' })
  })

  it('sends only the repositories whose ticks changed', async () => {
    api.getAccountRepositories.mockResolvedValue({ data: [
      { full_name: 'octo/app', private: false, tracked: true, claude_visible: true },
      { full_name: 'octo/secret', private: true, tracked: false, claude_visible: false },
    ] })
    api.selectRepositories.mockResolvedValue({})
    const { w } = await mountAt()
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
    api.getAccountRepositories.mockRejectedValue(refused('GitHub refused'))
    const { w } = await mountAt()
    await w.get('[data-test="choose"]').trigger('click')
    await vi.waitFor(() => expect(w.get('form.modal-dialog').text()).toContain('GitHub refused'), { timeout: 5000 })
    const dialog = w.get('form.modal-dialog')
    expect(dialog.text()).not.toContain('Aucun dépôt accessible')
    expect(dialog.text()).not.toContain('suivi')
    expect(dialog.get('button[type="submit"]').attributes('disabled')).toBeDefined()
  })

  it('keeps the form and shows the answer of the server when an address is refused', async () => {
    api.addRepository.mockRejectedValueOnce(refused('ce dépôt est déjà suivi')).mockResolvedValue({})
    const { w } = await mountAt()
    await w.get('[data-test="add-by-address"]').trigger('click')
    const form = w.get('form.modal-dialog')
    await form.get('input[inputmode="url"]').setValue('https://github.com/other/lib')
    await form.get('select').setValue('token')
    await form.get('input[type="password"]').setValue('ghp_x')
    await form.trigger('submit')
    await flushPromises()
    expect(form.text()).toContain('ce dépôt est déjà suivi')
    expect((form.get('input[inputmode="url"]').element as HTMLInputElement).value).toBe('https://github.com/other/lib')

    await form.trigger('submit')
    await flushPromises()
    expect(api.addRepository).toHaveBeenLastCalledWith({ url: 'https://github.com/other/lib', account_id: '', token: 'ghp_x' })
    expect(w.find('form.modal-dialog').exists()).toBe(false)
  })

  it('reads an added repository with a saved account, without a token', async () => {
    api.addRepository.mockResolvedValue({})
    const { w } = await mountAt()
    await w.get('[data-test="add-by-address"]').trigger('click')
    const form = w.get('form.modal-dialog')
    await form.get('input[inputmode="url"]').setValue('https://github.com/other/lib')
    await form.get('select').setValue('a1')
    await form.trigger('submit')
    await flushPromises()
    expect(api.addRepository).toHaveBeenCalledExactlyOnceWith({ url: 'https://github.com/other/lib', account_id: 'a1', token: '' })
  })

  it('replaces a token, keeping the dialog while it is refused', async () => {
    api.setToken.mockRejectedValueOnce(refused('jeton refusé')).mockResolvedValue({})
    const { w } = await mountAt()
    await w.get('[data-test="replace-token"]').trigger('click')
    const form = w.get('form.modal-dialog')
    await form.get('input[type="password"]').setValue('ghp_new')
    await form.trigger('submit')
    await flushPromises()
    expect(form.text()).toContain('jeton refusé')
    await form.trigger('submit')
    await flushPromises()
    expect(api.setToken).toHaveBeenLastCalledWith('a1', 'ghp_new')
    expect(w.find('form.modal-dialog').exists()).toBe(false)
  })

  it.each([
    ['delete-account', () => api.deleteAccount, 'a1'],
    ['remove', () => api.removeRepository, 'r1'],
  ])('asks before %s, and shows a failure', async (button, call, id) => {
    call().mockRejectedValue(refused('échec du serveur'))
    const { w } = await mountAt()
    const dialog = useConfirmDialog()

    await w.get(`[data-test="${button}"]`).trigger('click')
    dialog.onCancel()
    await flushPromises()
    expect(call()).not.toHaveBeenCalled()

    await w.get(`[data-test="${button}"]`).trigger('click')
    dialog.onConfirm()
    await flushPromises()
    expect(call()).toHaveBeenCalledExactlyOnceWith(id)
    expect(w.text()).toContain('échec du serveur')
  })

  it('shows Claude a repository or not', async () => {
    api.setVisibility.mockResolvedValueOnce({}).mockRejectedValue({})
    const { w } = await mountAt()
    const toggle = w.get('[data-test="repository"] input[type="checkbox"]')
    await toggle.setValue(false)
    await flushPromises()
    expect(api.setVisibility).toHaveBeenLastCalledWith('r1', false)
    await toggle.setValue(true)
    await flushPromises()
    expect(w.text()).toContain('L\'enregistrement a échoué')
  })
})
