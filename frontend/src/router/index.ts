import { installScrollMemory } from './scroll'
import { addToast } from '../composables/useGlobalToast'
import { createRouter, createWebHistory, RouteRecordRaw, NavigationGuardNext, RouteLocationNormalized } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import { can, ensureAccess, type Action } from '../shared/auth'
import { i18n } from '../i18n'
import { moduleRoutes } from '../app/registry'
import { returnQuery, safeReturnPath } from '../utils/loginReturn'

interface RouteMeta {
  requiresAuth?: boolean
  // Right needed to open the page, checked through can(). Without it the page
  // says so instead of opening.
  action?: Action
  // Title of the browser tab and of the history entry, for the pages that do
  // not set their own through PageLayout.
  titleKey?: string
  // Rendered without the app shell (navbar, menus), even for a signed-in
  // user: the public status page looks the same for everyone.
  standalone?: boolean
}

// Traffic and Threats are two modes of the same shell, told apart by the path.
const trafficThreatsRoute = {
  component: () => import('../views/TrafficThreatsShell.vue'),
  meta: { requiresAuth: true, action: 'weblogs.read' },
}

const routes: RouteRecordRaw[] = [
  ...moduleRoutes,
  {
    path: '/login',
    name: 'Login',
    component: () => import('../views/LoginView.vue'),
    // The account is signed in before the next page has loaded: without this the
    // shell would appear meanwhile and mount a second, blank sign-in form.
    meta: { standalone: true },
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
    meta: { requiresAuth: true, titleKey: 'nav.sections.control.items.dashboard' },
  },
  {
    path: '/hosts/:id',
    name: 'HostDetail',
    component: () => import('../views/HostDetailView.vue'),
    meta: { requiresAuth: true, titleKey: 'host.hostBreadcrumb' },
  },
  {
    path: '/docker',
    name: 'Docker',
    component: () => import('../views/DockerView.vue'),
    meta: { requiresAuth: true, titleKey: 'nav.sections.fleet.items.docker' },
  },
  {
    path: '/security/policy',
    name: 'NetworkPolicy',
    component: () => import('../views/NetworkPolicyView.vue'),
    meta: { requiresAuth: true, titleKey: 'nav.sections.security.items.netpolicy' },
  },
  {
    path: '/logs',
    name: 'Logs',
    component: () => import('../views/LogsView.vue'),
    meta: { requiresAuth: true, titleKey: 'nav.sections.observe.items.logs' },
  },
  {
    path: '/security',
    name: 'SecurityPosture',
    component: () => import('../views/SecurityPostureView.vue'),
    meta: { requiresAuth: true, titleKey: 'nav.sections.security.items.posture' },
  },
  {
    path: '/security/exposure',
    name: 'Exposure',
    component: () => import('../views/ExposureView.vue'),
    meta: { requiresAuth: true, titleKey: 'nav.sections.security.items.exposure' },
  },
  {
    path: '/security/firewall',
    name: 'SecurityFirewall',
    component: () => import('../views/SecurityFirewallView.vue'),
    meta: { requiresAuth: true, titleKey: 'nav.sections.security.items.firewall' },
  },
  {
    path: '/apt',
    name: 'APT',
    component: () => import('../views/AptView.vue'),
    meta: { requiresAuth: true, titleKey: 'nav.sections.fleet.items.updates' },
  },
  {
    path: '/alerts',
    name: 'Alerts',
    component: () => import('../views/AlertsView.vue'),
    meta: { requiresAuth: true, titleKey: 'nav.sections.control.items.alerts' },
  },
  {
    path: '/hosts/new',
    name: 'AddHost',
    component: () => import('../views/AddHostView.vue'),
    meta: { requiresAuth: true, action: 'hosts.manage', titleKey: 'host.addHostTitle' },
  },
  {
    path: '/audit',
    name: 'AuditLogs',
    component: () => import('../views/AuditLogsView.vue'),
    // The Commandes tab is open to operators; the other tabs need audit.read
    // and are hidden inside the page.
    meta: { requiresAuth: true, action: 'commands.read', titleKey: 'nav.sections.admin.items.audit' },
  },
  { path: '/traffic', name: 'Traffic', ...trafficThreatsRoute, meta: { ...trafficThreatsRoute.meta, titleKey: 'nav.sections.observe.items.webStats' } },
  { path: '/security/threats', name: 'Threats', ...trafficThreatsRoute, meta: { ...trafficThreatsRoute.meta, titleKey: 'nav.sections.security.items.webThreats' } },
  {
    path: '/users',
    name: 'Users',
    component: () => import('../views/UsersView.vue'),
    meta: { requiresAuth: true, action: 'users.manage', titleKey: 'nav.sections.admin.items.users' },
  },
  {
    path: '/settings',
    name: 'Settings',
    component: () => import('../views/SettingsView.vue'),
    meta: { requiresAuth: true, action: 'settings.manage', titleKey: 'nav.sections.admin.items.settings' },
  },
  {
    path: '/account',
    name: 'Account',
    component: () => import('../views/AccountView.vue'),
    meta: { requiresAuth: true, titleKey: 'common.myAccount' },
  },
  {
    path: '/scheduled-tasks',
    name: 'GlobalScheduledTasks',
    component: () => import('../views/GlobalScheduledTasksView.vue'),
    meta: { requiresAuth: true, titleKey: 'nav.sections.automation.items.scheduledTasks' },
  },
  {
    path: '/git-webhooks',
    name: 'GitWebhooks',
    component: () => import('../views/GitWebhooksView.vue'),
    meta: { requiresAuth: true, action: 'webhooks.manage', titleKey: 'nav.sections.automation.items.gitAutomation' },
  },
  {
    path: '/git-webhooks/:id',
    name: 'GitWebhookDetail',
    component: () => import('../views/GitWebhookDetailView.vue'),
    meta: { requiresAuth: true, action: 'webhooks.manage', titleKey: 'nav.sections.automation.items.gitAutomation' },
  },
  {
    path: '/release-trackers/:id',
    name: 'ReleaseTrackerDetail',
    component: () => import('../views/ReleaseTrackerDetailView.vue'),
    meta: { requiresAuth: true, action: 'releases.manage', titleKey: 'nav.sections.automation.items.gitAutomation' },
  },
  {
    path: '/runbooks',
    name: 'Runbooks',
    component: () => import('../views/RunbooksView.vue'),
    meta: { requiresAuth: true, action: 'runbooks.manage', titleKey: 'nav.sections.automation.items.runbooks' },
  },
  {
    path: '/proxmox',
    name: 'Proxmox',
    component: () => import('../views/ProxmoxView.vue'),
    meta: { requiresAuth: true, titleKey: 'nav.sections.fleet.items.proxmox' },
  },
  {
    path: '/monitoring',
    name: 'Monitoring',
    component: () => import('../views/MonitoringView.vue'),
    meta: { requiresAuth: true, titleKey: 'nav.sections.observe.items.monitoring' },
  },
  {
    path: '/monitoring/probes/:id',
    name: 'UptimeProbeDetail',
    component: () => import('../views/UptimeProbeDetailView.vue'),
    meta: { requiresAuth: true, titleKey: 'nav.sections.observe.items.monitoring' },
  },
  {
    path: '/monitoring/ssl/:id',
    name: 'SSLCertificateDetail',
    component: () => import('../views/SSLCertificateDetailView.vue'),
    meta: { requiresAuth: true, titleKey: 'nav.sections.observe.items.monitoring' },
  },
  {
    path: '/monitoring/host/:id',
    name: 'MonitoringHostDetail',
    component: () => import('../views/MonitoringHostDetailView.vue'),
    meta: { requiresAuth: true, titleKey: 'nav.sections.observe.items.monitoring' },
  },
  {
    path: '/npm',
    name: 'NPM',
    component: () => import('../views/NPMView.vue'),
    meta: { requiresAuth: true, titleKey: 'nav.sections.network.items.npm' },
  },
  {
    path: '/proxmox/nodes/:id',
    name: 'ProxmoxNode',
    component: () => import('../views/ProxmoxNodeView.vue'),
    meta: { requiresAuth: true, titleKey: 'nav.sections.fleet.items.proxmox' },
  },
  {
    path: '/proxmox/guests/:id',
    name: 'ProxmoxGuest',
    component: () => import('../views/ProxmoxGuestView.vue'),
    meta: { requiresAuth: true, titleKey: 'nav.sections.fleet.items.proxmox' },
  },
  {
    path: '/:pathMatch(.*)*',
    name: 'NotFound',
    component: () => import('../views/NotFoundView.vue'),
    meta: { requiresAuth: true, titleKey: 'common.notFoundTitle' },
  },
  // Reached by name from the guard only, so that the address stays the one the
  // user asked for.
  {
    path: '/:pathMatch(.*)*',
    name: 'Forbidden',
    component: () => import('../views/ForbiddenView.vue'),
    meta: { requiresAuth: true },
  },
]

const router = createRouter({
  history: createWebHistory(),
  routes,
})
installScrollMemory(router)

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

// The service worker leaves HEAD alone: the answer is the server's own.
async function serverReachable(): Promise<boolean> {
  try {
    await fetch('/', { method: 'HEAD', cache: 'no-store' })
    return true
  } catch {
    return false
  }
}

router.beforeEach(
  async (to: RouteLocationNormalized, _from: RouteLocationNormalized, next: NavigationGuardNext) => {
    const auth = useAuthStore()
    // A public page looks the same for everyone: it asks for no rights.
    if (to.meta.requiresAuth) await ensureAccess()
    const meta = to.meta as RouteMeta

    if (meta.requiresAuth && !auth.isAuthenticated) {
      next({ path: '/login', query: returnQuery(to.fullPath) })
    } else if (auth.isAuthenticated && auth.mustChangePassword && to.path !== '/account') {
      // Force password change before accessing any other page
      next('/account')
    } else if (meta.action && auth.access && !can(meta.action)) {
      next({ name: 'Forbidden', params: { pathMatch: to.path.split('/').slice(1) }, query: to.query, hash: to.hash })
    } else if (to.path === '/login' && auth.isAuthenticated) {
      next(safeReturnPath(to.query.redirect) ?? '/')
    } else {
      next()
    }
  }
)

router.afterEach((to, from) => {
  sessionStorage.removeItem(CHUNK_RETRY_FLAG)
  // A filter written to the address must not undo the title the page chose.
  if (to.path === from.path) return
  const key = to.meta.titleKey
  if (typeof key === 'string') document.title = `${i18n.global.t(key)} · ServerSupervisor`
})

// Recover from chunk load failures (network hiccup during lazy route import).
// The browser caches the old chunk references after a deployment; a hard
// reload fetches the new manifest and resolves the mismatch.
router.onError(async (error: unknown) => {
  // Purging the caches and reloading with the server away would leave nothing.
  if (!(await serverReachable())) {
    addToast(i18n.global.t('common.pageUnavailableOffline'), 'warning')
    return
  }

  const message = error instanceof Error ? error.message : ''
  const isChunkError =
    (error instanceof Error && error.name === 'ChunkLoadError') ||
    /loading chunk/i.test(message) ||
    /unable to preload/i.test(message) ||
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
