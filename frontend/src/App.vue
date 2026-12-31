<template>
  <div class="page min-vh-100">
    <!-- Skip navigation link for keyboard/screen reader users -->
    <a
      href="#main-content"
      class="skip-link visually-hidden-focusable"
    >{{ t('common.skipToContent') }}</a>

    <!-- Authenticated app shell: dark vertical sidebar + page-wrapper -->
    <template v-if="auth.isAuthenticated && !isStandalone">
      <!-- Under 992 px the sidebar is only its drawer, opened from the header. -->
      <aside
        class="navbar navbar-vertical navbar-expand-lg app-sidebar d-contents d-lg-flex"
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
                  class="nav-link"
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
                    class="nav-link"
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
        <!-- Under 992 px the header and its banners stay visible together. -->
        <div :class="isCompact ? 'sticky-top' : 'd-contents'">
          <header class="navbar d-print-none app-topbar">
            <div class="container-xl flex-nowrap gap-2">
              <!-- Left: menu and mark (small screens), search, offline hosts pill -->
              <div class="d-flex align-items-center gap-2 min-w-0">
                <button
                  type="button"
                  class="btn btn-icon topbar-icon-btn d-lg-none"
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
                  class="topbar-search-btn d-none d-lg-inline-flex align-items-center gap-2"
                  :title="t('common.searchShortcut')"
                  @click="paletteToggle"
                >
                  <IconSearch
                    :size="16"
                    class="icon flex-shrink-0 topbar-search-icon"
                  />
                  <span class="topbar-search-placeholder text-truncate">{{ t('common.search') }}</span>
                  <kbd class="ms-auto topbar-kbd">Ctrl K</kbd>
                </button>
                <button
                  type="button"
                  class="btn btn-icon topbar-icon-btn d-lg-none"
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
                  class="badge bg-danger-lt text-danger hosts-down-badge d-inline-flex align-items-center text-decoration-none"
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
                    class="position-relative user-menu"
                  >
                    <button
                      type="button"
                      class="btn topbar-user-btn d-inline-flex align-items-center gap-2"
                      :aria-expanded="userMenuOpen"
                      aria-haspopup="menu"
                      @click="toggleUserMenu"
                    >
                      <span class="avatar avatar-xs rounded-circle bg-primary-lt text-primary fw-semibold topbar-user-avatar">
                        {{ auth.username?.slice(0, 2).toUpperCase() }}
                      </span>
                      <span class="d-none d-md-inline topbar-user-name">{{ auth.username }}</span>
                      <IconChevronDown
                        :size="14"
                        class="icon d-none d-sm-inline topbar-user-chevron"
                        :class="{ 'is-open': userMenuOpen }"
                      />
                    </button>

                    <div
                      v-if="userMenuOpen"
                      class="dropdown-menu dropdown-menu-end show user-dropdown"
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
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </header>

          <!-- Offline / server-unreachable banner -->
          <div
            v-if="!isOnline || serverUnreachable || staleSince"
            class="alert alert-warning mb-0 rounded-0 border-0 border-bottom sticky-top app-network-alert"
            role="alert"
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
            class="alert alert-danger alert-dismissible mb-0 rounded-0 border-0 border-bottom sticky-top app-http-alert"
            role="alert"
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
        class="alert alert-warning mb-0 rounded-0 app-network-alert"
        role="alert"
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
import { IconAlertTriangle, IconChevronDown, IconLogout, IconMenu2, IconServer, IconSearch, IconUser } from '@tabler/icons-vue'
import AppBottomNav from './components/AppBottomNav.vue'
import { useModalChrome } from './composables/useModalChrome'
import { useMediaQuery } from './composables/useMediaQuery'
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

<style scoped>
.skip-link {
  position: absolute;
  top: -100%;
  left: 1rem;
  z-index: 9999;
  padding: 0.5rem 1rem;
  background: var(--tblr-primary);
  color: var(--tblr-white);
  border-radius: 0 0 4px 4px;
  font-size: 0.875rem;
  text-decoration: none;
  transition: top 0.1s;
}
.skip-link:focus {
  top: 0;
}

.app-sidebar {
  z-index: 1030;
}

.app-sidebar .navbar-brand {
  padding-top: 0.75rem;
  padding-bottom: 0.5rem;
}

.app-sidebar .navbar-nav {
  padding-top: 0.25rem;
  gap: 1px;
}

.navbar-vertical.app-sidebar .navbar-nav .nav-section-title {
  padding: 0.6rem 1.25rem 0.2rem;
  font-size: 0.6875rem;
  font-weight: 600;
  text-transform: uppercase;
  letter-spacing: 0.06em;
  color: var(--ss-text-subtle-on-dark);
  user-select: none;
}

.navbar-vertical.app-sidebar .navbar-nav .nav-link {
  padding: 0.3rem 0.75rem;
  margin: 0 0.5rem;
  min-height: 2rem;
  height: auto;
  border-radius: var(--tblr-border-radius);
  font-size: 0.875rem;
  color: var(--ss-text-muted-on-dark);
  transition: background-color 0.15s ease, color 0.15s ease;
}

.navbar-vertical.app-sidebar .navbar-nav .nav-link:hover {
  background-color: var(--ss-overlay-light);
  color: var(--ss-text-strong);
}

.navbar-vertical.app-sidebar .navbar-nav .nav-link.active {
  background-color: rgba(var(--tblr-primary-rgb), 0.16);
  color: var(--ss-text-strong);
  font-weight: 500;
}

.navbar-vertical.app-sidebar .navbar-nav .nav-link.active .nav-link-icon {
  color: var(--tblr-primary);
}

.app-topbar {
  min-height: 3.5rem;
  background-color: var(--tblr-bg-surface);
  border-bottom: 1px solid var(--tblr-border-color);
  z-index: 1020;
}

.hosts-down-badge {
  height: 36px;
  padding: 0 0.75rem;
  line-height: 1;
  font-size: 0.75rem;
  border: 1px solid rgba(var(--tblr-danger-rgb), 0.25);
  transition: background-color 0.15s ease, border-color 0.15s ease;
}

.hosts-down-badge:hover {
  background-color: rgba(var(--tblr-danger-rgb), 0.22) !important;
  border-color: rgba(var(--tblr-danger-rgb), 0.45);
}

/* Unified surface controls for topbar utility cluster (Search, Notifications, Account) */
.topbar-search-btn {
  height: 36px;
  min-width: 230px;
  padding: 0 0.625rem 0 0.75rem;
  background-color: var(--tblr-bg-surface-secondary);
  border: 1px solid var(--tblr-border-color);
  border-radius: var(--tblr-border-radius);
  color: var(--ss-text-muted-on-dark);
  font-size: 0.8125rem;
  cursor: pointer;
  transition: border-color 0.15s ease, background-color 0.15s ease, color 0.15s ease;
}

.topbar-search-btn:hover {
  border-color: var(--ss-border-strong);
  color: var(--ss-text-strong);
}

.topbar-search-icon {
  color: var(--ss-text-muted-on-dark);
}

.topbar-search-btn:hover .topbar-search-icon {
  color: var(--ss-text-strong);
}

.topbar-search-placeholder {
  line-height: 1;
}

.topbar-kbd {
  padding: 0.125rem 0.375rem;
  font-size: 0.6875rem;
  line-height: 1.3;
  color: var(--ss-text-muted-on-dark);
  background: var(--ss-overlay-light);
  border: 1px solid var(--tblr-border-color);
  border-radius: 4px;
}

.topbar-icon-btn {
  width: 36px;
  height: 36px;
  background-color: var(--tblr-bg-surface-secondary);
  border: 1px solid var(--tblr-border-color);
  color: var(--ss-text-muted-on-dark);
}

.topbar-icon-btn:hover {
  border-color: var(--ss-border-strong);
  color: var(--ss-text-strong);
}

.btn.topbar-user-btn {
  --tblr-btn-bg: var(--tblr-bg-surface-secondary);
  --tblr-btn-border-color: var(--tblr-border-color);
  --tblr-btn-color: var(--ss-text-on-dark);
  --tblr-btn-hover-bg: var(--tblr-bg-surface-secondary);
  --tblr-btn-hover-border-color: var(--ss-border-strong);
  --tblr-btn-hover-color: var(--ss-text-strong);
  --tblr-btn-active-bg: var(--tblr-bg-surface-secondary);
  --tblr-btn-active-border-color: var(--ss-border-strong);
  --tblr-btn-active-color: var(--ss-text-strong);
  min-height: 36px;
  height: 36px;
  padding: 0 0.625rem 0 0.5rem;
  font-size: 0.875rem;
}

.btn.topbar-user-btn .topbar-user-avatar {
  width: 24px;
  height: 24px;
  margin: 0;
  font-size: 0.6875rem;
  line-height: 24px;
}

.topbar-user-name {
  font-weight: 500;
  line-height: 1;
}

.btn.topbar-user-btn .topbar-user-chevron {
  width: 14px;
  min-width: 14px;
  height: 14px;
  margin: 0;
  color: var(--ss-text-muted-on-dark);
  transition: transform 0.15s ease;
}

.btn.topbar-user-btn .topbar-user-chevron.is-open {
  transform: rotate(180deg);
}

/* Stay below .app-topbar's 1020 so open utility dropdowns (NotificationBell,
   user menu) paint over the sticky alert banners instead of behind them. */
.app-network-alert {
  z-index: 1010;
}

.app-http-alert {
  z-index: 1009;
}

.user-menu {
  z-index: 1035;
}

/* Aligned with Tabler's native .dropdown-menu and NotificationBell's dropdown */
.user-dropdown {
  min-width: 230px;
  padding: 0 0 0.25rem;
  border-radius: var(--tblr-border-radius-lg, 8px);
  border: 1px solid var(--tblr-border-color);
  box-shadow: var(--ss-shadow-floating);
  top: calc(100% + 8px);
  left: auto;
  right: 0;
  margin: 0;
  overflow: hidden;
}
</style>
