import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { setLocale } from '../i18n'

const { getProfile, getCommandsHistory, changePassword, getMFAStatus, getLoginEvents, listWebAuthnCredentials, listMyApiKeys } = vi.hoisted(() => ({
  listMyApiKeys: vi.fn(),
  getMFAStatus: vi.fn(),
  getLoginEvents: vi.fn(),
  listWebAuthnCredentials: vi.fn(),
  getProfile: vi.fn(),
  getCommandsHistory: vi.fn(),
  changePassword: vi.fn(),
}))

vi.mock('../api', () => ({
  default: { getProfile, getCommandsHistory, changePassword, getMFAStatus, getLoginEvents, listWebAuthnCredentials, listMyApiKeys },
  getApiErrorMessage: (e: unknown, fallback?: string) =>
    (e as { response?: { data?: { error?: string } } })?.response?.data?.error || fallback || String(e),
}))

vi.mock('../modules/mcp/api', () => ({ mcpApi: { access: vi.fn().mockResolvedValue({ data: { enabled: false, grants: [] } }) } }))

// The address of the test page stands for the router's.
vi.mock('vue-router', () => {
  const router = { replace: vi.fn() }
  return {
    useRoute: () => ({ path: '/account', get query() { return Object.fromEntries(new URLSearchParams(window.location.search)) } }),
    useRouter: () => router,
  }
})

import AccountView from './AccountView.vue'
import { signIn } from '../shared/auth/testing'

const mountOpts = {
  global: {
    stubs: { 'router-link': { props: ['to'], template: '<a :href="to"><slot /></a>' } },
  },
}

describe('AccountView', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setLocale('fr')
    setActivePinia(createPinia())
    signIn('admin')
    getProfile.mockResolvedValue({ data: { username: 'admin', role: 'admin', mfa_enabled: false, created_at: '2026-01-01T00:00:00Z' } })
    getCommandsHistory.mockResolvedValue({ data: { commands: [] } })
    getMFAStatus.mockResolvedValue({ data: { mfa_enabled: false } })
    getLoginEvents.mockResolvedValue({ data: { events: [] } })
    listWebAuthnCredentials.mockResolvedValue({ data: { credentials: [] } })
    listMyApiKeys.mockResolvedValue({ data: [] })
  })

  it('renders the translated header, tabs and profile card', async () => {
    const wrapper = mount(AccountView, mountOpts)
    await flushPromises()

    expect(wrapper.text()).toContain('Mon compte')
    expect(wrapper.text()).toContain('Dashboard')
    expect(wrapper.text()).toContain('Gérez vos informations personnelles')
    expect(wrapper.text()).toContain('Profil')
    expect(wrapper.text()).toContain('Historique')
    expect(wrapper.text()).toContain('Connexions')
    expect(wrapper.text()).toContain('Membre depuis')
    expect(wrapper.text()).toContain('Désactivé')
    expect(wrapper.text()).toContain('Actif')
  })

  it('renders the translated MFA card and password form', async () => {
    const wrapper = mount(AccountView, mountOpts)
    await flushPromises()

    expect(wrapper.text()).toContain('Authentification à deux facteurs')
    expect(wrapper.text()).toContain('Inactif')
    expect(wrapper.text()).toContain('Gérer le MFA du compte')
    expect(wrapper.text()).toContain('Changer le mot de passe')
    expect(wrapper.text()).toContain('Mot de passe actuel')
    expect(wrapper.text()).toContain('Nouveau mot de passe')
    expect(wrapper.text()).toContain('Confirmer le nouveau mot de passe')
    expect(wrapper.text()).toContain('Au moins 8 caractères.')
    expect(wrapper.text()).toContain('Mettre à jour le mot de passe')
  })

  it('shows the translated password-strength label once typing starts', async () => {
    const wrapper = mount(AccountView, mountOpts)
    await flushPromises()

    const inputs = wrapper.findAll('input[type="password"]')
    await inputs[1].setValue('abc12345XY')
    expect(wrapper.text()).toContain('Force :')
  })

  it('renders the translated history table headers and empty state', async () => {
    const wrapper = mount(AccountView, mountOpts)
    await flushPromises()
    await wrapper.findAll('button.nav-link')[1].trigger('click')

    expect(wrapper.text()).toContain('Date')
    expect(wrapper.text()).toContain('Hôte')
    expect(wrapper.text()).toContain('Commande')
    expect(wrapper.text()).toContain('Durée')
    expect(wrapper.text()).toContain('Aucune activité récente')
  })

  it('shows the security panel inside the tab strip when the Connexions tab is selected', async () => {
    const wrapper = mount(AccountView, mountOpts)
    await flushPromises()
    expect(wrapper.text()).not.toContain('Authentification multi-facteur')

    await wrapper.findAll('button.nav-link')[2].trigger('click')
    await flushPromises()

    expect(wrapper.findAll('button.nav-link')[2].classes()).toContain('active')
    expect(wrapper.findAll('button.nav-link')).toHaveLength(4)
    expect(wrapper.text()).toContain('Authentification multi-facteur')
    expect(wrapper.text()).toContain('Historique de connexion')
  })

  it('opens directly on the logins tab when the URL carries ?tab=logins, and on the profile tab otherwise', async () => {
    window.history.replaceState({}, '', '/account?tab=logins')
    try {
      const wrapper = mount(AccountView, mountOpts)
      await flushPromises()
      expect(wrapper.findAll('button.nav-link')[2].classes()).toContain('active')
      wrapper.unmount()

      window.history.replaceState({}, '', '/account?tab=connexions')
      const fallback = mount(AccountView, mountOpts)
      await flushPromises()
      expect(fallback.findAll('button.nav-link')[0].classes()).toContain('active')
      fallback.unmount()
    } finally {
      window.history.replaceState({}, '', '/')
    }
  })

  it('opens the API keys tab from ?tab=api-keys and loads the keys only then', async () => {
    const profileFirst = mount(AccountView, mountOpts)
    await flushPromises()
    expect(listMyApiKeys).not.toHaveBeenCalled()
    await profileFirst.findAll('button.nav-link')[3].trigger('click')
    await flushPromises()
    expect(listMyApiKeys).toHaveBeenCalledTimes(1)
    expect(profileFirst.text()).toContain('Aucune clé API')
    profileFirst.unmount()

    window.history.replaceState({}, '', '/account?tab=api-keys')
    try {
      const wrapper = mount(AccountView, mountOpts)
      await flushPromises()
      expect(wrapper.findAll('button.nav-link')[3].classes()).toContain('active')
      expect(listMyApiKeys).toHaveBeenCalledTimes(2)
      wrapper.unmount()
    } finally {
      window.history.replaceState({}, '', '/')
    }
  })

  it('opens the Connexions tab from the profile MFA button', async () => {
    const wrapper = mount(AccountView, mountOpts)
    await flushPromises()

    await wrapper.findAll('button.btn').find((b) => b.text() === 'Gérer le MFA du compte')!.trigger('click')
    await flushPromises()

    expect(wrapper.findAll('button.nav-link')[2].classes()).toContain('active')
  })

  it('translates to English when the locale is switched', async () => {
    setLocale('en')
    const wrapper = mount(AccountView, mountOpts)
    await flushPromises()

    expect(wrapper.text()).toContain('My account')
    expect(wrapper.text()).toContain('Profile')
    expect(wrapper.text()).toContain('Two-factor authentication')
    expect(wrapper.text()).toContain('Current password')
  })
})
