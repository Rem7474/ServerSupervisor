import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createRouter, createMemoryHistory, useRoute } from 'vue-router'
import { h, ref } from 'vue'
import { newVersionReady } from './utils/newVersion'

const { logout, unsubscribePush } = vi.hoisted(() => ({
  logout: vi.fn().mockResolvedValue(undefined),
  unsubscribePush: vi.fn().mockResolvedValue(undefined),
}))

const attention = vi.hoisted(() => ({ enabled: (() => true) as () => boolean }))

vi.mock('./api', () => ({
  default: { logout, unsubscribePush },
}))

const unused = vi.hoisted(() => new Set<string>())
const featuresRead = vi.hoisted(() => ({ enabled: (() => false) as () => boolean }))
vi.mock('./shared/data/features', () => ({
  useFeatures: (enabled: () => boolean) => {
    featuresRead.enabled = enabled
    return { has: (feature: string) => !unused.has(feature) }
  },
}))

// Both are module-level singletons with their own network/timer side
// effects unrelated to App.vue's own logic under test here (navbar
// dropdowns, connectivity banners, logout) — stubbed to plain static state.
vi.mock('./composables/useCommandPalette', () => ({
  useCommandPalette: () => ({ isOpen: ref(false), toggle: vi.fn() }),
}))
vi.mock('./composables/useAttentionCenter', () => ({
  useAttentionCenter: (options: { enabled: () => boolean }) => {
    attention.enabled = options.enabled
    return { items: ref([]) }
  },
}))

import App from './App.vue'
import { useAuthStore } from './stores/auth'
import { useHostsStore } from './stores/hosts'
import { emitCachedData, emitHttpError, emitNetworkOk } from './utils/httpErrorBus'
import { setLocale } from './i18n'
import { signIn } from './shared/auth/testing'

function mountApp() {
  // This suite's assertions are written against French copy (this app's
  // default for its target audience) — happy-dom's navigator.language
  // doesn't match, so without this the i18n auto-detect falls back to 'en'.
  setLocale('fr')
  setActivePinia(createPinia())
  const auth = useAuthStore()
  signIn('admin')
  const hostsStore = useHostsStore()

  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component: { template: '<div />' } },
      { path: '/account', component: { template: '<div />' } },
      { path: '/hosts/:id', component: { setup: () => ({ id: useRoute().params.id as string }), render(this: { id: string }) { return h('div', { class: 'host-page' }, this.id) } } },
      { path: '/alerts', component: { template: '<div />' } },
      { path: '/audit', component: { template: '<div />' } },
      { path: '/login', component: { template: '<div />' } },
      { path: '/status', component: { template: '<div class="standalone-page" />' }, meta: { standalone: true } },
    ],
  })

  const wrapper = mount(App, {
    attachTo: document.body,
    global: {
      plugins: [router],
      stubs: {
        ConfirmDialog: true,
        ToastContainer: true,
        NotificationBell: true,
        AppFooter: true,
        CommandPalette: true,
        AppBottomNav: true,
      },
    },
  })
  return { wrapper, auth, hostsStore, router }
}

describe('App.vue — offline hosts badge', () => {
  afterEach(() => {
    vi.clearAllMocks()
  })

  it('renders a clickable link to /?status=offline with the count and hides when none are offline', async () => {
    const { wrapper, hostsStore } = mountApp()
    hostsStore.setHosts([
      { id: '1', status: 'offline' } as never,
      { id: '2', status: 'online' } as never,
      { id: '3', status: 'offline' } as never,
    ])
    await wrapper.vm.$nextTick()

    const badge = wrapper.find('[data-test="hosts-down"]')
    expect(badge.exists()).toBe(true)
    expect(badge.attributes('href')).toBe('/?status=offline')
    expect(badge.classes()).toContain('text-decoration-none')
    expect(badge.text()).toContain('2 HORS LIGNE')

    hostsStore.setHosts([{ id: '1', status: 'online' } as never])
    await wrapper.vm.$nextTick()

    expect(wrapper.find('[data-test="hosts-down"]').exists()).toBe(false)
    wrapper.unmount()
  })
})

describe('App.vue — connectivity/HTTP error banners', () => {
  afterEach(() => {
    vi.clearAllMocks()
  })

  it('shows the server-unreachable banner on a network-level error and clears it on network-ok', async () => {
    const { wrapper } = mountApp()

    emitHttpError(null, 'Network Error')
    await wrapper.vm.$nextTick()
    expect(wrapper.find('[data-test="network-alert"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('Serveur injoignable')

    emitNetworkOk()
    await wrapper.vm.$nextTick()
    expect(wrapper.find('[data-test="network-alert"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('dates the saved data, until the page has been read again', async () => {
    const { wrapper, router } = mountApp()

    emitCachedData(new Date(2026, 11, 29, 13, 5))
    await wrapper.vm.$nextTick()
    const banner = () => wrapper.find('[data-test="network-alert"]')
    expect(banner().text()).toContain('données du 29/12/2026')

    // The server is back: what is on screen is still the old copy.
    emitNetworkOk()
    await wrapper.vm.$nextTick()
    expect(banner().text()).toContain('Certaines données datent du 29/12/2026')
    expect(banner().find('button').text()).toBe('Actualiser')

    await router.push('/alerts')
    await flushPromises()
    expect(banner().exists()).toBe(false)
    wrapper.unmount()
  })

  it('shows a dismissible HTTP error banner with the error message, separate from the connectivity banner', async () => {
    const { wrapper } = mountApp()

    emitHttpError(403, 'Accès refusé')
    await wrapper.vm.$nextTick()
    expect(wrapper.find('[data-test="http-alert"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('Accès refusé')

    await wrapper.find('[data-test="http-alert"] .btn-close').trigger('click')
    await wrapper.vm.$nextTick()
    expect(wrapper.find('[data-test="http-alert"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('clears the HTTP error banner on navigation instead of leaving it shown on an unrelated page', async () => {
    const { wrapper, router } = mountApp()

    emitHttpError(502, 'Un service externe est injoignable')
    await wrapper.vm.$nextTick()
    expect(wrapper.find('[data-test="http-alert"]').exists()).toBe(true)

    await router.push('/alerts')
    await flushPromises()
    expect(wrapper.find('[data-test="http-alert"]').exists()).toBe(false)
    wrapper.unmount()
  })
})

describe('App.vue — new version', () => {
  it('offers to reload, and leaves the page alone once dismissed', async () => {
    const { wrapper, router } = mountApp()
    await router.push('/')
    await flushPromises()
    expect(wrapper.text()).not.toContain('Une nouvelle version est disponible.')

    newVersionReady.value = true
    await flushPromises()
    const banner = wrapper.findAll('.alert').find((a) => a.text().includes('Une nouvelle version est disponible.'))!
    expect(banner.find('.btn-primary').text()).toBe('Recharger')

    await banner.find('.btn-close').trigger('click')
    expect(wrapper.text()).not.toContain('Une nouvelle version est disponible.')
    wrapper.unmount()
  })
})

describe('App.vue — vertical sidebar structure & active state', () => {
  it('renders Tabler dark vertical sidebar with promoted Dashboard/Alerts links, 6 intent groups, and a mobile toggle', async () => {
    const { wrapper, router } = mountApp()
    await router.push('/alerts')
    await flushPromises()

    const sidebar = wrapper.find('aside.navbar.navbar-vertical.navbar-expand-lg')
    expect(sidebar.exists()).toBe(true)
    expect(sidebar.attributes('data-bs-theme')).toBe('dark')

    // Promoted top-level 1-click links
    const navLinks = sidebar.findAll('a.nav-link')
    expect(navLinks[0].attributes('href')).toBe('/')
    expect(navLinks[0].text()).toContain('Dashboard')
    expect(navLinks[1].attributes('href')).toBe('/alerts')
    expect(navLinks[1].text()).toContain('Alertes')
    expect(navLinks[1].classes()).toContain('active')
    expect(navLinks[1].attributes('aria-current')).toBe('page')

    // Section headers for the intent groups
    const sectionTitles = sidebar.findAll('li.nav-section-title').map((el) => el.text())
    expect(sectionTitles).toEqual(['Parc', 'Observer', 'Sécurité', 'Réseau', 'Automatisation', 'Administration'])

    // The header's burger toggles #sidebar-menu visibility
    const toggler = wrapper.find('header button[aria-controls="sidebar-menu"]')
    expect(toggler.attributes('aria-expanded')).toBe('false')
    expect(sidebar.find('#sidebar-menu').classes()).not.toContain('show')
    await toggler.trigger('click')
    expect(toggler.attributes('aria-expanded')).toBe('true')
    expect(sidebar.find('#sidebar-menu').classes()).toContain('show')

    wrapper.unmount()
  })
})

describe('App.vue — small screens', () => {
  const realMatchMedia = window.matchMedia
  beforeEach(() => {
    window.matchMedia = vi.fn((query: string) => ({ matches: query.includes('max-width'), media: query })) as never
  })
  afterEach(() => {
    window.matchMedia = realMatchMedia
    document.body.style.overflow = ''
  })

  it('leads to the page of the only offline host', async () => {
    const { wrapper, hostsStore } = mountApp()
    hostsStore.setHosts([{ id: 'abc', status: 'offline' } as never, { id: '2', status: 'online' } as never])
    await wrapper.vm.$nextTick()

    expect(wrapper.find('[data-test="hosts-down"]').attributes('href')).toBe('/hosts/abc')
    wrapper.unmount()
  })

  it('has one bell, locks the page under the open menu and closes it on a link of the current page', async () => {
    const { wrapper, router } = mountApp()
    await router.push('/alerts')
    await flushPromises()
    expect(wrapper.findAllComponents({ name: 'NotificationBell' })).toHaveLength(1)

    const toggler = wrapper.find('header button[aria-controls="sidebar-menu"]')
    await toggler.trigger('click')
    await flushPromises()
    expect(document.body.style.overflow).toBe('hidden')

    await wrapper.find('#sidebar-menu a[href="/alerts"]').trigger('click')
    await flushPromises()
    expect(toggler.attributes('aria-expanded')).toBe('false')
    expect(document.body.style.overflow).toBe('')
    wrapper.unmount()
  })
})

describe('App.vue — menu following the configuration', () => {
  afterEach(() => unused.clear())

  it('reads what is in use for the shell only, never from a standalone page', async () => {
    const { wrapper, router } = mountApp()
    await router.push('/')
    await flushPromises()
    expect(featuresRead.enabled()).toBe(true)

    await router.push('/status')
    await flushPromises()
    expect(featuresRead.enabled()).toBe(false)
    wrapper.unmount()
  })

  it('leaves out of the sidebar the screens whose source is not in use', async () => {
    unused.add('proxmox').add('npm')
    const { wrapper, router } = mountApp()
    await router.push('/')
    await flushPromises()

    const links = wrapper.findAll('aside a.dropdown-item, aside a.nav-link').map((a) => a.attributes('href'))
    expect(links).toContain('/docker')
    expect(links).not.toContain('/proxmox')
    expect(links).not.toContain('/npm')
    wrapper.unmount()
  })
})

describe('App.vue — /audit tab-aware nav item highlighting', () => {
  async function activeItemsAt(path: string): Promise<string[]> {
    const { wrapper, router } = mountApp()
    await router.push(path)
    await flushPromises()
    const labels = wrapper.findAll('#sidebar-menu a.nav-link.active').map((a) => a.text())
    wrapper.unmount()
    return labels
  }

  it('highlights Commandes (and not Audit) on /audit without a tab or with ?tab=commands', async () => {
    for (const path of ['/audit', '/audit?tab=commands']) {
      const labels = await activeItemsAt(path)
      expect(labels.some((l) => l.includes('Commandes'))).toBe(true)
      expect(labels.some((l) => l.includes('Audit'))).toBe(false)
    }
  })

  it('highlights Audit (and not Commandes) for the audit-log and logins tabs', async () => {
    for (const path of ['/audit?tab=audit-log', '/audit?tab=logins']) {
      const labels = await activeItemsAt(path)
      expect(labels.some((l) => l.includes('Audit'))).toBe(true)
      expect(labels.some((l) => l.includes('Commandes'))).toBe(false)
    }
  })

  it('highlights exactly one item for each security page', async () => {
    const policy = await activeItemsAt('/security/policy')
    const exposure = await activeItemsAt('/security/exposure')
    expect(policy).toHaveLength(1)
    expect(exposure).toHaveLength(1)
    expect(policy[0]).not.toBe(exposure[0])
  })
})

describe('App.vue — user menu outside-click handling', () => {
  it('closes the user menu when clicking outside it', async () => {
    const { wrapper } = mountApp()

    await wrapper.find('[data-test="user-menu-button"]').trigger('click')
    expect(wrapper.find('[data-test="user-dropdown"]').exists()).toBe(true)

    // Clicking outside the user menu closes it.
    document.body.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await wrapper.vm.$nextTick()
    expect(wrapper.find('[data-test="user-dropdown"]').exists()).toBe(false)

    wrapper.unmount()
  })
})

describe('App.vue — logout', () => {
  it('calls the server logout, clears local auth state, and loads /login afresh', async () => {
    const { wrapper, auth } = mountApp()
    const load = vi.spyOn(window.location, 'assign').mockImplementation(() => {})

    await wrapper.find('[data-test="user-menu-button"]').trigger('click')
    await wrapper.find('.dropdown-item.text-danger').trigger('click')
    await flushPromises()

    expect(logout).toHaveBeenCalled()
    expect(auth.isAuthenticated).toBe(false)
    // A page load, not a navigation: nothing read by this account stays in memory.
    expect(load).toHaveBeenCalledWith('/login')
    wrapper.unmount()
  })

  it('still logs out locally even if the server logout call fails', async () => {
    logout.mockRejectedValueOnce(new Error('network down'))
    const { wrapper, auth } = mountApp()

    await wrapper.find('[data-test="user-menu-button"]').trigger('click')
    await wrapper.find('.dropdown-item.text-danger').trigger('click')
    await flushPromises()

    expect(auth.isAuthenticated).toBe(false)
    wrapper.unmount()
  })
})

describe('App.vue — language switcher', () => {
  it('switches the UI language and persists the choice', async () => {
    const { wrapper } = mountApp()

    await wrapper.find('[data-test="user-menu-button"]').trigger('click')
    expect(wrapper.text()).toContain('Mon compte')

    await wrapper.find('[aria-label="English"]').trigger('click')

    expect(wrapper.text()).toContain('My account')
    expect(wrapper.text()).not.toContain('Mon compte')
    expect(localStorage.getItem('locale')).toBe('en')

    await wrapper.find('[aria-label="Français"]').trigger('click')
    expect(wrapper.text()).toContain('Mon compte')
    expect(localStorage.getItem('locale')).toBe('fr')

    wrapper.unmount()
  })
})

describe('App.vue — app-resume debounce', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })
  afterEach(() => {
    vi.useRealTimers()
  })

  it('debounces multiple resume signals (focus + pageshow) into a single ss:app-resume event', async () => {
    const { wrapper } = mountApp()
    const resumeSpy = vi.fn()
    window.addEventListener('ss:app-resume', resumeSpy)

    window.dispatchEvent(new Event('focus'))
    await vi.advanceTimersByTimeAsync(100)
    window.dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true }))
    await vi.advanceTimersByTimeAsync(600)

    expect(resumeSpy).toHaveBeenCalledTimes(1)

    window.removeEventListener('ss:app-resume', resumeSpy)
    wrapper.unmount()
  })
})

describe('App.vue — changing entity', () => {
  it('rebuilds a detail page for another id, and keeps it for a tab change', async () => {
    const { wrapper, router } = mountApp()
    await router.push('/hosts/a?tab=overview')
    await flushPromises()
    expect(wrapper.find('.host-page').text()).toBe('a')
    const before = wrapper.find('.host-page').element

    await router.push('/hosts/a?tab=docker')
    await flushPromises()
    expect(wrapper.find('.host-page').element).toBe(before)

    await router.push('/hosts/b?tab=docker')
    await flushPromises()
    expect(wrapper.find('.host-page').text()).toBe('b')
    wrapper.unmount()
  })
})

describe('App.vue — standalone pages', () => {
  it('never mounts the shell while the address of a standalone page resolves', async () => {
    window.history.replaceState({}, '', '/status')
    const { wrapper, router } = mountApp()
    expect(wrapper.find('aside.navbar-vertical').exists()).toBe(false)
    expect(attention.enabled()).toBe(false)

    window.history.replaceState({}, '', '/')
    await router.push('/')
    await flushPromises()
    expect(wrapper.find('aside.navbar-vertical').exists()).toBe(true)
    expect(attention.enabled()).toBe(true)
    wrapper.unmount()
  })

  it('renders a standalone route without the app shell, even when signed in', async () => {
    const { wrapper, router } = mountApp()
    await router.push('/')
    await flushPromises()
    expect(wrapper.find('aside.navbar-vertical').exists()).toBe(true)
    expect(wrapper.find('header.navbar').exists()).toBe(true)

    await router.push('/status')
    await flushPromises()
    expect(wrapper.find('aside.navbar-vertical').exists()).toBe(false)
    expect(wrapper.find('header.navbar').exists()).toBe(false)
    expect(wrapper.find('.standalone-page').exists()).toBe(true)
    wrapper.unmount()
  })
})
