<template>
  <div class="page min-vh-100">
    <!-- Skip navigation link for keyboard/screen reader users -->
    <a
      href="#main-content"
      class="btn btn-primary visually-hidden-focusable align-self-start m-2"
    >{{ t('common.skipToContent') }}</a>

    <!-- Authenticated app shell: dark vertical sidebar + page-wrapper -->
    <template v-if="auth.isAuthenticated && !isStandalone">
      <!-- Under 992 px the sidebar is only its drawer, opened from the header. -->
      <aside
        class="navbar navbar-vertical navbar-expand-lg d-contents d-lg-flex"
        data-bs-theme="dark"
      >
        <div class="container-fluid">
          <router-link
            to="/"
            class="navbar-brand navbar-brand-autodark text-truncate d-none d-lg-inline-flex"
          >
            <IconServer
              :size="24"
              class="icon me-2"
            />
            <span>ServerSupervisor</span>
          </router-link>

          <nav
            id="sidebar-menu"
            ref="sidebarRef"
            tabindex="-1"
            :aria-label="t('common.mainNavigation')"
            :class="['navbar-collapse offcanvas-lg offcanvas-start offcanvas-narrow overflow-y-auto align-items-stretch', { show: navbarOpen }]"
            @click="closeMenuOnLink"
          >
            <div class="offcanvas-header">
              <h2 class="offcanvas-title">
                ServerSupervisor
              </h2>
              <button
                type="button"
                class="btn-close"
                :aria-label="t('common.close')"
                @click="navbarOpen = false"
              />
            </div>
            <ul class="navbar-nav pt-lg-2 pb-3">
              <!-- Promoted 1-click top-level links (Dashboard, Alerts) -->
              <li
                v-for="item in sidebarNav.primary"
                :key="item.to"
                class="nav-item"
                :class="{ active: isItemActive(item.to) }"
              >
                <router-link
                  :to="item.to"
                  class="nav-link py-1"
                  :class="{ active: isItemActive(item.to) }"
                  :aria-current="isItemActive(item.to) ? 'page' : undefined"
                >
                  <span class="nav-link-icon d-inline-flex align-items-center">
                    <component
                      :is="item.icon"
                      :size="16"
                      class="icon"
                    />
                  </span>
                  <span class="nav-link-title">{{ item.label }}</span>
                </router-link>
              </li>

              <!-- Grouped intent sections (1-click links, no dropdown friction) -->
              <template
                v-for="group in sidebarNav.groups"
                :key="group.key"
              >
                <li
                  class="nav-section-title"
                  role="presentation"
                >
                  {{ group.label }}
                </li>
                <li
                  v-for="item in group.items"
                  :key="item.to"
                  class="nav-item"
                  :class="{ active: isItemActive(item.to) }"
                >
                  <router-link
                    :to="item.to"
                    class="nav-link py-1"
                    :class="{ active: isItemActive(item.to) }"
                    :aria-current="isItemActive(item.to) ? 'page' : undefined"
                  >
                    <span class="nav-link-icon d-inline-flex align-items-center">
                      <component
                        :is="item.icon"
                        :size="16"
                        class="icon"
                      />
                    </span>
                    <span class="nav-link-title">{{ item.label }}</span>
                    <span
                      v-if="item.to === '/proxmox' && suggestedProxmoxLinksCount > 0"
                      class="badge bg-azure-lt text-azure ms-auto"
                      :title="t('common.proxmoxSuggestedLinks', { count: suggestedProxmoxLinksCount }, suggestedProxmoxLinksCount)"
                    >{{ suggestedProxmoxLinksCount }}</span>
                  </router-link>
                </li>
              </template>
            </ul>
          </nav>
          <div
            v-if="navbarOpen && isCompact"
            class="offcanvas-backdrop show"
            @click="navbarOpen = false"
          />
        </div>
      </aside>

      <div class="page-wrapper">
        <!-- The header and its banners stay visible together: always under 992 px,
             above that only while a banner is up, which keeps the header menus over it. -->
        <div :class="isCompact || bannerShown ? 'sticky-top' : 'd-contents'">
          <header class="navbar d-print-none">
            <div class="container-xl flex-nowrap gap-2">
              <!-- Left: menu and mark (small screens), search, offline hosts pill -->
              <div class="d-flex align-items-center gap-2 min-w-0">
                <button
                  type="button"
                  class="btn btn-icon d-none d-md-inline-flex d-lg-none"
                  :aria-label="t('common.openNavMenu')"
                  aria-controls="sidebar-menu"
                  :aria-expanded="navbarOpen"
                  @click="toggleMenu"
                >
                  <IconMenu2
                    :size="24"
                    class="icon"
                  />
                </button>
                <router-link
                  to="/"
                  class="navbar-brand d-lg-none m-0 p-0 gap-2"
                  aria-label="ServerSupervisor"
                >
                  <IconServer
                    :size="24"
                    class="icon"
                  />
                  <span class="d-none d-sm-inline">ServerSupervisor</span>
                </router-link>
                <button
                  type="button"
                  class="btn d-none d-lg-inline-flex gap-2"
                  :title="t('common.searchShortcut')"
                  @click="paletteToggle"
                >
                  <IconSearch
                    :size="16"
                    class="icon m-0"
                  />
                  <span class="text-secondary text-truncate me-4">{{ t('common.search') }}</span>
                  <kbd>Ctrl K</kbd>
                </button>
                <button
                  type="button"
                  class="btn btn-icon d-lg-none"
                  :aria-label="t('common.searchAriaLabel')"
                  @click="paletteToggle"
                >
                  <IconSearch
                    :size="16"
                    class="icon"
                  />
                </button>
                <router-link
                  v-if="offlineHosts.length > 0"
                  :to="offlineTarget"
                  class="btn btn-outline-danger text-decoration-none px-2"
                  data-test="hosts-down"
                  :aria-label="`${offlineHosts.length} ${t('common.offlineBadge')}`"
                >
                  <IconAlertTriangle
                    :size="14"
                    class="icon icon-sm me-1"
                  />
                  <span>{{ offlineHosts.length }}<span class="d-none d-lg-inline">{{ ` ${t('common.offlineBadge')}` }}</span></span>
                </router-link>
              </div>

              <!-- Right: notifications + user account -->
              <div class="navbar-nav flex-row order-last ms-auto">
                <div class="nav-item d-flex flex-row align-items-center gap-2">
                  <NotificationBell />
                  <div
                    ref="userMenuRef"
                    class="dropdown"
                  >
                    <button
                      type="button"
                      class="btn gap-2 px-2"
                      data-test="user-menu-button"
                      :aria-expanded="userMenuOpen"
                      aria-haspopup="menu"
                      @click="toggleUserMenu"
                    >
                      <span class="avatar avatar-xs rounded-circle bg-primary-lt text-primary m-0">
                        {{ auth.username?.slice(0, 2).toUpperCase() }}
                      </span>
                      <span class="d-none d-md-inline">{{ auth.username }}</span>
                      <component
                        :is="userMenuOpen ? IconChevronUp : IconChevronDown"
                        :size="14"
                        class="icon icon-sm m-0 d-none d-sm-inline"
                      />
                    </button>

                    <div
                      v-if="userMenuOpen"
                      class="dropdown-menu dropdown-menu-end show"
                      data-bs-popper="static"
                      data-test="user-dropdown"
                      role="menu"
                    >
                      <div class="px-3 py-2 border-bottom">
                        <div class="fw-semibold text-body small">
                          {{ auth.username }}
                        </div>
                        <div class="text-secondary small">
                          {{ t('common.role', { role: auth.role || t('common.roleUnknown') }) }}
                        </div>
                      </div>
                      <div class="px-3 py-2 d-flex align-items-center justify-content-between border-bottom">
                        <span class="text-secondary small">{{ t('common.language') }}</span>
                        <LocaleSwitcher />
                      </div>
                      <router-link
                        to="/account"
                        class="dropdown-item d-flex align-items-center gap-2"
                        role="menuitem"
                        @click="userMenuOpen = false"
                      >
                        <IconUser
                          :size="16"
                          class="icon text-secondary"
                        />
                        {{ t('common.myAccount') }}
                      </router-link>
                      <div class="dropdown-divider my-1" />
                      <button
                        type="button"
                        class="dropdown-item text-danger d-flex align-items-center gap-2"
                        role="menuitem"
                        @click="handleLogout"
                      >
                        <IconLogout
                          :size="16"
                          class="icon"
                        />
                        {{ t('common.logout') }}
                      </button>
                      <!-- A phone has no footer. -->
                      <div class="d-md-none border-top mt-1 px-3 pt-2 pb-1 text-secondary small">
                        ServerSupervisor {{ appVersion }}
                      </div>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </header>

          <!-- Offline / server-unreachable banner -->
          <div
            v-if="!isOnline || serverUnreachable || staleSince"
            class="alert alert-warning mb-0 rounded-0 border-0 border-bottom"
            role="alert"
            data-test="network-alert"
          >
            <div class="container-xl d-flex align-items-center gap-2">
              <IconAlertTriangle
                :size="24"
                class="icon flex-shrink-0"
              />
              <span class="flex-fill">{{ networkMessage }}</span>
              <button
                v-if="isOnline && !serverUnreachable"
                type="button"
                class="btn flex-shrink-0"
                @click="reloadPage"
              >
                {{ t('common.refresh') }}
              </button>
            </div>
          </div>

          <div
            v-if="newVersionReady"
            class="alert alert-info alert-dismissible mb-0 rounded-0 border-0 border-bottom"
            role="status"
          >
            <div class="container-xl d-flex align-items-center gap-2">
              <span class="flex-fill">{{ t('common.newVersionReady') }}</span>
              <button
                type="button"
                class="btn btn-primary flex-shrink-0"
                @click="reloadPage"
              >
                {{ t('common.reload') }}
              </button>
              <button
                type="button"
                class="btn-close"
                :aria-label="t('common.close')"
                @click="newVersionReady = false"
              />
            </div>
          </div>

          <div
            v-if="httpError"
            class="alert alert-danger alert-dismissible mb-0 rounded-0 border-0 border-bottom"
            role="alert"
            data-test="http-alert"
          >
            <div class="container-xl d-flex align-items-center justify-content-between gap-3">
              <span>{{ httpError }}</span>
              <button
                type="button"
                class="btn-close"
                :aria-label="t('common.close')"
                @click="httpError = ''"
              />
            </div>
          </div>
        </div>

        <main
          id="main-content"
          class="page-body"
        >
          <div class="container-xl">
            <ErrorBoundary>
              <router-view v-slot="{ Component }">
                <component
                  :is="Component"
                  :key="entityKey"
                />
              </router-view>
            </ErrorBoundary>
          </div>
        </main>
        <AppFooter />
      </div>

      <AppBottomNav
        v-if="isPhone"
        :items="navItems"
        :menu-open="navbarOpen"
        :is-active="isItemActive"
        @toggle-menu="toggleMenu"
      />

      <!-- Global Confirm Dialog -->
      <ConfirmDialog />
      <!-- Global Toast Notifications -->
      <ToastContainer />
      <!-- Command palette — mounted only while open so its search input gets
           a fresh onMounted focus every time (see CommandPalette.vue) -->
      <CommandPalette v-if="paletteOpen" />
    </template>

    <!-- Login page and standalone pages (no sidebar) -->
    <template v-else>
      <div
        v-if="staleSince"
        class="alert alert-warning mb-0 rounded-0"
        role="alert"
        data-test="network-alert"
      >
        {{ networkMessage }}
      </div>
      <router-view />
    </template>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from './stores/auth'
import { can } from './shared/auth'
import { useHostsStore } from './stores/hosts'
import { useRouter, useRoute } from 'vue-router'
import ConfirmDialog from './components/ConfirmDialog.vue'
import ToastContainer from './components/ToastContainer.vue'
import NotificationBell from './components/NotificationBell.vue'
import AppFooter from './components/AppFooter.vue'
import LocaleSwitcher from './components/LocaleSwitcher.vue'
import { IconAlertTriangle, IconChevronDown, IconChevronUp, IconLogout, IconMenu2, IconServer, IconSearch, IconUser } from '@tabler/icons-vue'
import AppBottomNav from './components/AppBottomNav.vue'
import { useModalChrome } from './composables/useModalChrome'
import { useMediaQuery } from './composables/useMediaQuery'
import { appVersion } from './config/version'
import ErrorBoundary from './components/common/ErrorBoundary.vue'
import CommandPalette from './components/CommandPalette.vue'
import { subscribeCachedData, subscribeHttpErrors, subscribeNetworkOk } from './utils/httpErrorBus'
import { useCommandPalette } from './composables/useCommandPalette'
import { useAttentionCenter } from './composables/useAttentionCenter'
import apiClient from './api'
import { claimLoginRedirect } from './api/client'
import { visibleSidebarNav } from './config/navigation'
import { useFeatures } from './shared/data/features'
import { queryClient } from './shared/data/queryClient'
import { formatDateTime } from './utils/formatters'
import { newVersionReady } from './utils/newVersion'

const { t } = useI18n()
const auth = useAuthStore()
const hostsStore = useHostsStore()
const router = useRouter()
const route = useRoute()
// Pages such as the public status page render without the app shell.
// Until the first navigation resolves, `route` carries no meta: read it from the
// address, or the shell would mount (and call private endpoints) for a moment.
const isStandalone = computed(() => {
  const current = route.matched.length > 0 ? route : router.resolve(window.location.pathname)
  return current.meta.standalone === true
})

// Moving from one entity to another of the same type rebuilds the page: detail
// pages read their id once. Query changes (tabs, filters) keep it mounted.
const entityKey = computed(() => Object.values(route.params).flat().join('/'))

const { isOpen: paletteOpen, toggle: paletteToggle } = useCommandPalette()
const navbarOpen = ref(false)
const userMenuOpen = ref(false)
const userMenuRef = ref<HTMLElement | null>(null)
const httpError = ref('')
// True when the backend is unreachable (network error) even though the browser
// reports it is online — drives the connectivity banner, auto-clears on recovery.
const serverUnreachable = ref(false)
let unsubscribeHttpErrors: () => void = () => {}
let unsubscribeNetworkOk: () => void = () => {}
let unsubscribeCachedData: () => void = () => {}
// Date of the oldest saved answer on screen, kept after the server is back:
// only a new read of the page replaces what is shown.
const staleSince = ref<Date | null>(null)
let resumeDebounceTimer: ReturnType<typeof setTimeout> | null = null

const bannerShown = computed(() => !isOnline.value || serverUnreachable.value || !!staleSince.value || !!httpError.value)

const offlineHosts = computed(() => hostsStore.hosts.filter((h) => h.status === 'offline'))
// With a single one, its own page says more than a filtered list.
const offlineTarget = computed(() =>
  offlineHosts.value.length === 1 ? `/hosts/${offlineHosts.value[0].id}` : '/?status=offline'
)

// Under 992 px the menu is a drawer under the header, handled like a dialog.
const isCompact = useMediaQuery('(max-width: 991.98px)')
const isPhone = useMediaQuery('(max-width: 767.98px)')
const sidebarRef = ref<HTMLElement | null>(null)
useModalChrome(sidebarRef, () => navbarOpen.value && isCompact.value, {
  onClose: () => { navbarOpen.value = false },
  autoFocus: 'none',
})
watch(isCompact, (compact) => { if (!compact) navbarOpen.value = false })

function toggleMenu(): void {
  userMenuOpen.value = false
  navbarOpen.value = !navbarOpen.value
}

// The entry of the current page starts no navigation, which is what closes the menu otherwise.
function closeMenuOnLink(event: MouseEvent): void {
  if ((event.target as Element).closest('a')) navbarOpen.value = false
}

// Suggested Proxmox links badge: shares useAttentionCenter's module-level
// state (and its own auth-gated poll/watch — see that composable) rather
// than fetching independently, so this badge and DashboardView's "Attention
// requise" card can no longer disagree about the count.
const { items: attentionItems } = useAttentionCenter({ enabled: () => !isStandalone.value })
const suggestedProxmoxLinksCount = computed(
  () => attentionItems.value.find((i) => i.key === 'proxmox-links')?.count ?? 0
)

// Offline detection — tracks browser connectivity via navigator.onLine events.
// A "false" value means the browser has no network; the server may still be
// reachable on a local network even when this is false, but it's the best
// signal available without polling.
const isOnline = ref(navigator.onLine)
function handleOnline(): void { isOnline.value = true }
function handleOffline(): void { isOnline.value = false }

const networkMessage = computed(() => {
  const date = staleSince.value && formatDateTime(staleSince.value)
  if (!isOnline.value) return date ? t('common.offlineNetworkSince', { date }) : t('common.offlineNetwork')
  if (serverUnreachable.value) return date ? t('common.serverUnreachableSince', { date }) : t('common.serverUnreachable')
  return t('common.staleData', { date })
})

function reloadPage(): void {
  window.location.reload()
}

function notifyAppResume(): void {
  if (resumeDebounceTimer) {
    clearTimeout(resumeDebounceTimer)
  }
  resumeDebounceTimer = setTimeout(() => {
    window.dispatchEvent(new CustomEvent('ss:app-resume', { detail: { at: Date.now() } }))
  }, 600)
}

function handleVisibilityResume(): void {
  if (document.visibilityState === 'visible') {
    notifyAppResume()
  }
}

function handlePageShow(event: PageTransitionEvent): void {
  if (event.persisted || document.visibilityState === 'visible') {
    notifyAppResume()
  }
}

// A standalone page has no menu, and the public one may only call its own endpoint.
const { has: hasFeature } = useFeatures(() => auth.isAuthenticated && !isStandalone.value)
const sidebarNav = computed(() => visibleSidebarNav(can, t, hasFeature))
const navItems = computed(() => [...sidebarNav.value.primary, ...sidebarNav.value.groups.flatMap((g) => g.items)])

function isPathPrefix(base: string, path: string): boolean {
  return path === base || path.startsWith(base + '/')
}

function isItemActive(to: string): boolean {
  // Landing pages that parent other entries' paths match exactly, or they would stay lit on every child page.
  if (to === '/' || to === '/security') return route.path === to
  const qIndex = to.indexOf('?')
  if (qIndex === -1) return isPathPrefix(to, route.path)

  const targetPath = to.slice(0, qIndex)
  if (route.path !== targetPath) return false

  const targetParams = new URLSearchParams(to.slice(qIndex + 1))
  if (targetPath === '/audit') {
    const targetTab = targetParams.get('tab')
    const currentTab = Array.isArray(route.query.tab) ? route.query.tab[0] : route.query.tab
    if (targetTab === 'commands') return !currentTab || currentTab === 'commands'
    if (targetTab === 'audit-log') return currentTab === 'audit-log' || currentTab === 'logins'
  }
  for (const [key, val] of targetParams.entries()) {
    if (route.query[key] !== val) return false
  }
  return true
}

async function handleLogout(): Promise<void> {
  userMenuOpen.value = false
  claimLoginRedirect()
  // Remove push subscription before clearing auth token so the DELETE /push/subscribe call succeeds
  if ('serviceWorker' in navigator && 'PushManager' in window) {
    try {
      // Not `ready`: without a worker (untrusted certificate) it never settles.
      const reg = await navigator.serviceWorker.getRegistration()
      const sub = await reg?.pushManager.getSubscription()
      if (sub) {
        await apiClient.unsubscribePush(sub.endpoint).catch(() => {})
        await sub.unsubscribe()
      }
    } catch {
      // Non-critical
    }
  }
  localStorage.removeItem('ss_vapid_public_key')
  // Invalidate the refresh token server-side and let the server clear cookies.
  try {
    await apiClient.logout()
  } catch {
    // Server might be unreachable; we still purge local state.
  }
  await auth.logout()
  // A full load: what the stores and the cache hold belongs to this account.
  window.location.assign('/login')
}

function toggleUserMenu(): void {
  userMenuOpen.value = !userMenuOpen.value
}

function handleOutsideClick(event: MouseEvent): void {
  if (!userMenuOpen.value) return
  const el = userMenuRef.value
  const target = event.target as Node
  if (el && !el.contains(target)) {
    userMenuOpen.value = false
  }
}

onMounted(() => {
  unsubscribeHttpErrors = subscribeHttpErrors((event) => {
    // Network failures (no HTTP status) surface as the connectivity banner;
    // actionable HTTP errors (403/5xx) keep their own dismissible banner.
    if (event.status === null) {
      serverUnreachable.value = true
    } else {
      httpError.value = event.message
    }
  })
  unsubscribeNetworkOk = subscribeNetworkOk(() => {
    if (serverUnreachable.value && staleSince.value) void queryClient.invalidateQueries()
    serverUnreachable.value = false
  })
  unsubscribeCachedData = subscribeCachedData((at) => {
    serverUnreachable.value = true
    if (at && (!staleSince.value || at < staleSince.value)) staleSince.value = at
  })
  window.addEventListener('online', handleOnline)
  window.addEventListener('offline', handleOffline)
  document.addEventListener('visibilitychange', handleVisibilityResume)
  window.addEventListener('pageshow', handlePageShow)
  window.addEventListener('focus', notifyAppResume)
  document.addEventListener('click', handleOutsideClick, true)
  // Auto-close all menus after navigation
  router.afterEach((to, from) => {
    navbarOpen.value = false
    userMenuOpen.value = false
    // httpError is a one-shot "last actionable HTTP error" flag with no other
    // path back to empty besides an explicit dismiss click or a later error
    // overwriting it — without this it keeps showing a stale failure (e.g. a
    // 502 from one page's API call) on every subsequent page the user visits,
    // looking like it applies to whatever they're looking at now. Unlike
    // serverUnreachable (a live connectivity flag, cleared by its own
    // subscribeNetworkOk signal), a past request's error has nothing to do
    // with the page navigated to next.
    httpError.value = ''
    // The next page reads again; while the server is away it may not have to.
    // A filter written to the address reads nothing anew.
    if (!serverUnreachable.value && to.path !== from.path) staleSince.value = null
  })
  // A navigation that fails must not leave the menu open over its message.
  router.onError(() => { navbarOpen.value = false })
})

onUnmounted(() => {
  unsubscribeHttpErrors()
  unsubscribeNetworkOk()
  unsubscribeCachedData()
  window.removeEventListener('online', handleOnline)
  window.removeEventListener('offline', handleOffline)
  document.removeEventListener('visibilitychange', handleVisibilityResume)
  window.removeEventListener('pageshow', handlePageShow)
  window.removeEventListener('focus', notifyAppResume)
  document.removeEventListener('click', handleOutsideClick, true)
  if (resumeDebounceTimer) {
    clearTimeout(resumeDebounceTimer)
  }
})
</script>
