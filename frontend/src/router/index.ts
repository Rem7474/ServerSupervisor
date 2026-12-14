import { createRouter, createWebHistory, RouteRecordRaw, NavigationGuardNext, RouteLocationNormalized } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import { i18n } from '../i18n'

interface RouteMeta {
  requiresAuth?: boolean
  requiresAdmin?: boolean
  // Permission string checked via auth.hasPermission — for routes open to
  // operator+admin but not viewer, where requiresAdmin is too coarse.
  requiresPermission?: string
  // Rendered without the app shell (navbar, menus), even for a signed-in
  // user: the public status page looks the same for everyone.
  standalone?: boolean
}

const routes: RouteRecordRaw[] = [
  {
    path: '/login',
    name: 'Login',
    component: () => import('../views/LoginView.vue'),
  },
  {
    // Public, unauthenticated, read-only. The server answers 404 for this
    // path (and its JSON endpoint) while the page is disabled.
    path: '/status',
    name: 'StatusPage',
    component: () => import('../views/StatusPageView.vue'),
    meta: { standalone: true },
  },
  {
    path: '/',
    name: 'Dashboard',
    component: () => import('../views/DashboardView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/hosts/:id',
    name: 'HostDetail',
    component: () => import('../views/HostDetailView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/docker',
    name: 'Docker',
    component: () => import('../views/DockerView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/network',
    name: 'Network',
    component: () => import('../views/NetworkView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/network/policy',
    name: 'NetworkPolicy',
    component: () => import('../views/NetworkPolicyView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/logs',
    name: 'Logs',
    component: () => import('../views/LogsView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/exposure',
    name: 'Exposure',
    component: () => import('../views/ExposureView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/apt',
    name: 'APT',
    component: () => import('../views/AptView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/alerts',
    name: 'Alerts',
    component: () => import('../views/AlertsView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/alerts/incidents',
    redirect: '/alerts?tab=incidents',
  },
  {
    path: '/hosts/new',
    name: 'AddHost',
    component: () => import('../views/AddHostView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/audit',
    name: 'AuditLogs',
    component: () => import('../views/AuditLogsView.vue'),
    // Not admin-only: the Commandes tab is meant for operator+admin
    // (ROLE_PERMISSIONS' 'view:audit:commands') — it absorbed the standalone
    // /commands page below. The Connexions tab stays admin-only, gated
    // in-template (auth.role === 'admin'), same as before this change.
    meta: { requiresAuth: true, requiresPermission: 'view:audit:commands' },
  },
  {
    path: '/traffic',
    name: 'Traffic',
    component: () => import('../views/TrafficThreatsShell.vue'),
    meta: { requiresAuth: true, requiresAdmin: true },
  },
  {
    path: '/threats',
    name: 'Threats',
    component: () => import('../views/TrafficThreatsShell.vue'),
    meta: { requiresAuth: true, requiresAdmin: true },
  },
  {
    path: '/account/security',
    redirect: { path: '/account', query: { tab: 'logins' } },
  },
  {
    path: '/users',
    name: 'Users',
    component: () => import('../views/UsersView.vue'),
    meta: { requiresAuth: true, requiresAdmin: true },
  },
  {
    path: '/settings',
    name: 'Settings',
    component: () => import('../views/SettingsView.vue'),
    meta: { requiresAuth: true, requiresAdmin: true },
  },
  {
    // The Docker/system env var catalog used to be its own page; it's now
    // the "Configuration avancée" tab on /settings (see
    // SettingsAdvancedConfigCard.vue) so a given setting is never editable
    // from two separate screens. Both old paths redirect rather than 404
    // for anyone with an existing bookmark or deep link.
    path: '/admin/configuration',
    redirect: { path: '/settings', query: { tab: 'advanced' } },
  },
  {
    path: '/admin/config',
    redirect: { path: '/settings', query: { tab: 'advanced' } },
  },
  {
    path: '/account',
    name: 'Account',
    component: () => import('../views/AccountView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/scheduled-tasks',
    name: 'GlobalScheduledTasks',
    component: () => import('../views/GlobalScheduledTasksView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/hosts/:id/scheduled-tasks',
    redirect: (to) => `/hosts/${to.params.id}`,
  },
  {
    path: '/git-webhooks',
    name: 'GitWebhooks',
    component: () => import('../views/GitWebhooksView.vue'),
    meta: { requiresAuth: true, requiresAdmin: true },
  },
  {
    path: '/git-webhooks/:id',
    name: 'GitWebhookDetail',
    component: () => import('../views/GitWebhookDetailView.vue'),
    meta: { requiresAuth: true, requiresAdmin: true },
  },
  {
    path: '/release-trackers/:id',
    name: 'ReleaseTrackerDetail',
    component: () => import('../views/ReleaseTrackerDetailView.vue'),
    meta: { requiresAuth: true, requiresAdmin: true },
  },
  {
    path: '/runbooks',
    name: 'Runbooks',
    component: () => import('../views/RunbooksView.vue'),
    meta: { requiresAuth: true, requiresAdmin: true },
  },
  {
    path: '/proxmox',
    name: 'Proxmox',
    component: () => import('../views/ProxmoxView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/monitoring',
    name: 'Monitoring',
    component: () => import('../views/MonitoringView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/monitoring/probes/:id',
    name: 'UptimeProbeDetail',
    component: () => import('../views/UptimeProbeDetailView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/monitoring/ssl/:id',
    name: 'SSLCertificateDetail',
    component: () => import('../views/SSLCertificateDetailView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/monitoring/host/:id',
    name: 'MonitoringHostDetail',
    component: () => import('../views/MonitoringHostDetailView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/npm',
    name: 'NPM',
    component: () => import('../views/NPMView.vue'),
    meta: { requiresAuth: true },
  },
  // Legacy redirects — keep old deep-links working
  { path: '/uptime', redirect: '/monitoring' },
  { path: '/uptime/probes/:id', redirect: (to) => `/monitoring/probes/${to.params.id}` },
  { path: '/ssl', redirect: '/monitoring' },
  // /commands was a standalone page; it merged into Audit's Commandes tab
  // (same remote_commands data, now with search/sort/host links it lacked).
  { path: '/commands', redirect: '/audit' },
  // /notifications was a standalone page duplicating the same
  // GET /v1/notifications feed as Alerts' Incidents tab; merged there
  // (host-grouping, search/filter/sort, real pagination it lacked).
  { path: '/notifications', redirect: '/alerts?tab=incidents' },
  {
    path: '/proxmox/nodes/:id',
    name: 'ProxmoxNode',
    component: () => import('../views/ProxmoxNodeView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/proxmox/guests/:id',
    name: 'ProxmoxGuest',
    component: () => import('../views/ProxmoxGuestView.vue'),
    meta: { requiresAuth: true },
  },
  { path: '/:pathMatch(.*)*', redirect: '/' },
]

const router = createRouter({
  history: createWebHistory(),
  routes,
})

const CHUNK_RETRY_FLAG = 'ss:chunk-retry-once'

async function purgeChunkRelatedCaches(): Promise<void> {
  if ('serviceWorker' in navigator) {
    const registrations = await navigator.serviceWorker.getRegistrations()
    registrations.forEach((registration) => {
      registration.active?.postMessage({ type: 'CLEAR_CACHE' })
    })
    await Promise.all(registrations.map((registration) => registration.update().catch(() => undefined)))
  }

  if ('caches' in window) {
    const cacheNames = await caches.keys()
    const targetNames = cacheNames.filter((name) => /serversupervisor-(static|runtime)/i.test(name))
    await Promise.all(targetNames.map((name) => caches.delete(name)))
  }
}

function emitChunkFatalError(error: unknown): void {
  const reason = error instanceof Error ? error.message : i18n.global.t('common.chunkLoadReason')
  window.dispatchEvent(
    new CustomEvent('ss:fatal-error', {
      detail: {
        title: i18n.global.t('common.chunkLoadTitle'),
        message: i18n.global.t('common.chunkLoadMessage', { reason }),
      },
    })
  )
}

router.beforeEach(
  (to: RouteLocationNormalized, _from: RouteLocationNormalized, next: NavigationGuardNext) => {
    const auth = useAuthStore()
    const meta = to.meta as RouteMeta

    if (meta.requiresAuth && !auth.isAuthenticated) {
      next('/login')
    } else if (auth.isAuthenticated && auth.mustChangePassword && to.path !== '/account') {
      // Force password change before accessing any other page
      next('/account')
    } else if (meta.requiresAdmin && !auth.hasPermission('*')) {
      next('/')
    } else if (meta.requiresPermission && !auth.hasPermission(meta.requiresPermission)) {
      next('/')
    } else if (to.path === '/login' && auth.isAuthenticated) {
      next('/')
    } else {
      next()
    }
  }
)

router.afterEach(() => {
  sessionStorage.removeItem(CHUNK_RETRY_FLAG)
})

// Recover from chunk load failures (network hiccup during lazy route import).
// The browser caches the old chunk references after a deployment; a hard
// reload fetches the new manifest and resolves the mismatch.
router.onError((error: unknown) => {
  const message = error instanceof Error ? error.message : ''
  const isChunkError =
    (error instanceof Error && error.name === 'ChunkLoadError') ||
    /loading chunk/i.test(message) ||
    /failed to fetch dynamically imported module/i.test(message)
  if (!isChunkError) {
    return
  }

  const hasRetried = sessionStorage.getItem(CHUNK_RETRY_FLAG) === '1'
  if (!hasRetried) {
    sessionStorage.setItem(CHUNK_RETRY_FLAG, '1')
    void purgeChunkRelatedCaches().finally(() => {
      window.location.reload()
    })
    return
  }

  emitChunkFatalError(error)
})

export default router
