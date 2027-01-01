import { ref, computed, onMounted, onUnmounted, type Ref } from 'vue'
import { useI18n } from 'vue-i18n'
import apiClient from '../api'
import { useWebSocket, wsEvents } from './useWebSocket'
import { addToast } from './useGlobalToast'
import { confirmResolveIncident } from './confirmResolveIncident'
import { getApiErrorMessage } from '../api/client'
import {
  isUnread as sharedIsUnread,
  metricUnit,
  notificationResolved,
  notificationRoute,
  notificationTitle,
  resolvableIncidentId,
  trackerStatusLabel,
} from '../utils/incidentFormat'
import type { NotificationItem } from '../types/generated'
import type { WSNotificationMessage } from '../types/ws'

export type { NotificationItem }

// Module-level shared state: useNotifications() is called from more than one
// place (NotificationBell, always mounted in App.vue's navbar, plus any view
// that wants the live feed) and must behave as a singleton — one WebSocket
// connection, one poll timer, one notification feed for the whole app, not
// one per call site. Declaring the state here instead of inside the
// function body is Vue's standard "shared composable" pattern; `wsReady` /
// `lifecycleReady` below gate the one-time connection/poll/permission setup
// so only the first caller (in practice NotificationBell, since it mounts
// before any route view) ever establishes it.
const notifications = ref<NotificationItem[]>([])
const loading = ref(false)
const readAtRef = ref<string | null>(null)
// Browser notification permission, tracked so the bell can offer to enable
// notifications instead of prompting on page load.
const browserPermission = ref<NotificationPermission | 'unsupported'>(
  typeof Notification === 'undefined' ? 'unsupported' : Notification.permission,
)
let seenIdSet: Set<string | number> | null = null
let wsReady = false
let lifecycleReady = false
let notificationsWsStatus: Ref<string> | null = null

// Other consumers of the same shared WebSocket connection (e.g. AlertsView,
// which needs the raw messages to refresh its own incidents/trackers state)
// subscribe here instead of opening a second connection to the same route.
type RawMessageListener = (payload: WSNotificationMessage) => void
const rawListeners = new Set<RawMessageListener>()

export function onNotificationsMessage(listener: RawMessageListener): () => void {
  rawListeners.add(listener)
  return () => rawListeners.delete(listener)
}

export function useNotifications() {
  const { t } = useI18n()
  const resolvingId = ref<string | null>(null)

  const unreadCount = computed(() =>
    notifications.value.filter((n) => sharedIsUnread(n, readAtRef.value)).length
  )

  function isUnread(item: NotificationItem): boolean {
    return sharedIsUnread(item, readAtRef.value)
  }

  async function resolveIncident(item: NotificationItem): Promise<void> {
    const id = resolvableIncidentId(item)
    if (!id || resolvingId.value) return
    if (!await confirmResolveIncident(item)) return
    resolvingId.value = id
    try {
      await apiClient.resolveAlertIncident(id)
      notifications.value = notifications.value.map((n) =>
        n.id === item.id ? { ...n, resolved_at: new Date().toISOString() } : n
      )
      addToast(t('alerts.incidentResolvedToast'), 'success')
    } catch (err: unknown) {
      addToast(getApiErrorMessage(err, t('alerts.incidentResolveError')), 'error')
    } finally {
      resolvingId.value = null
    }
  }

  async function markAllRead(): Promise<void> {
    try {
      const { data } = await apiClient.markNotificationsRead()
      readAtRef.value = data.read_at ?? new Date().toISOString()
    } catch {
      readAtRef.value = new Date().toISOString()
    }
  }

  function urlBase64ToUint8Array(base64String: string): Uint8Array<ArrayBuffer> {
    const padding = '='.repeat((4 - (base64String.length % 4)) % 4)
    const base64 = (base64String + padding).replace(/-/g, '+').replace(/_/g, '/')
    const rawData = atob(base64)
    const bytes = new Uint8Array(rawData.length)
    for (let i = 0; i < rawData.length; i += 1) {
      bytes[i] = rawData.charCodeAt(i)
    }
    return bytes
  }

  async function cleanupPushSubscription(): Promise<void> {
    if (!('serviceWorker' in navigator) || !('PushManager' in window)) return
    try {
      const reg = await navigator.serviceWorker.ready
      const sub = await reg.pushManager.getSubscription()
      if (sub) {
        await apiClient.unsubscribePush(sub.endpoint).catch(() => {})
        await sub.unsubscribe()
      }
      localStorage.removeItem('ss_vapid_public_key')
    } catch {
      // Non-critical
    }
  }

  async function setupPushNotifications(): Promise<void> {
    if (!('serviceWorker' in navigator) || !('PushManager' in window)) return
    if (typeof Notification === 'undefined' || Notification.permission !== 'granted') return
    try {
      const reg = await navigator.serviceWorker.ready
      const { data } = await apiClient.getPushVapidPublicKey()
      if (!data?.public_key) return

      let sub = await reg.pushManager.getSubscription()

      if (sub) {
        const cachedKey = localStorage.getItem('ss_vapid_public_key')
        const expired = sub.expirationTime != null && Date.now() > sub.expirationTime
        const keyRotated = cachedKey != null && cachedKey !== data.public_key
        if (expired || keyRotated) {
          await sub.unsubscribe()
          sub = null
        }
      }

      if (!sub) {
        sub = await reg.pushManager.subscribe({
          userVisibleOnly: true,
          applicationServerKey: urlBase64ToUint8Array(data.public_key),
        })
      }

      localStorage.setItem('ss_vapid_public_key', data.public_key)
      await apiClient.subscribePush(sub.toJSON())
    } catch (err) {
      console.debug('[Push] subscription setup failed:', err)
    }
  }

  // Asked from a user action (the bell's "enable" button, or saving an alert
  // rule with the browser channel): browsers ignore or silence a permission
  // prompt that no user gesture triggered.
  async function enableBrowserNotifications(): Promise<void> {
    if (typeof Notification === 'undefined') return
    browserPermission.value = await Notification.requestPermission()
    if (browserPermission.value === 'granted') await setupPushNotifications()
  }

  function watchPermissionChange(): void {
    if (!navigator.permissions) return
    navigator.permissions.query({ name: 'notifications' as PermissionName }).then((status) => {
      status.onchange = () => {
        if (typeof Notification !== 'undefined') browserPermission.value = Notification.permission
        if (status.state === 'denied') {
          void cleanupPushSubscription()
        } else if (status.state === 'granted') {
          void setupPushNotifications()
        }
      }
    }).catch(() => {})
  }

  async function fetchNotifications(): Promise<void> {
    if (loading.value) return
    loading.value = true
    try {
      const res = await apiClient.getNotifications()
      const incoming: NotificationItem[] = res.data?.notifications || []

      const serverReadAt = res.data?.read_at
      if (serverReadAt !== undefined) {
        readAtRef.value = serverReadAt
      }

      seenIdSet = new Set(incoming.map((n) => n.id))
      notifications.value = incoming
    } catch {
      // Non-critical — silent fail
    } finally {
      loading.value = false
    }
  }

  // Native OS notifications are shown exclusively by the service worker's Web Push
  // handler (see setupPushNotifications below) — it fires regardless of whether this
  // tab is open, so calling the Notification API here too would double-pop every
  // event while the app is in the foreground. This WS handler only drives the in-app
  // notification list/bell.
  //
  // Guarded by wsReady so only the first caller of useNotifications() this session
  // establishes the connection — everyone else shares it via onNotificationsMessage
  // instead of each opening their own connection to the same route.
  if (!wsReady) {
    wsReady = true
    const { wsStatus } = useWebSocket<WSNotificationMessage>('/api/v1/ws/notifications', (payload) => {
      if (!payload?.type) return

      if (payload.type === 'new_alert') {
        const item = payload.notification
        if (seenIdSet !== null) seenIdSet.add(item.id)
        if (!notifications.value.some((n) => n.id === item.id)) {
          notifications.value = [item, ...notifications.value].slice(0, 30)
        }
      } else if (
        payload.type === 'release_tracker_detected' ||
        payload.type === 'release_tracker_execution' ||
        payload.type === 'webhook_execution'
      ) {
        void fetchNotifications()
      }

      for (const listener of rawListeners) listener(payload)
    })
    notificationsWsStatus = wsStatus
    wsEvents.on('reconnected', (event) => {
      if (event.path === '/api/v1/ws/notifications') void fetchNotifications()
    })
  }

  function syncNotificationsIfVisible(): void {
    if (document.visibilityState !== 'visible') return
    void fetchNotifications()
  }

  onMounted(async () => {
    if (lifecycleReady) return
    lifecycleReady = true
    if (typeof Notification !== 'undefined' && Notification.permission === 'granted') {
      await setupPushNotifications()
    }
    watchPermissionChange()
    void fetchNotifications()
    // Fallback poll only while the notification WebSocket is not connected
    // and the tab is visible; live events arrive over WS otherwise.
    setInterval(() => {
      if (document.hidden || notificationsWsStatus?.value === 'connected') return
      void fetchNotifications()
    }, 30_000)
    window.addEventListener('ss:app-resume', syncNotificationsIfVisible)
  })

  // Intentionally does not tear down the poll interval / the WS connection /
  // the resume listener: this is a shared, app-session-scoped singleton whose de
  // facto owner (NotificationBell, mounted once in App.vue's navbar) stays
  // mounted for the whole authenticated session. Logout does a hard page
  // reload (see api/client.ts), which is what actually resets wsReady/
  // lifecycleReady for the next session — there is no scenario in this app
  // where the owning component unmounts while the feed should keep running.
  onUnmounted(() => {})

  return {
    notifications,
    loading,
    browserPermission,
    enableBrowserNotifications,
    readAtRef,
    unreadCount,
    resolvingId,
    fetchNotifications,
    markAllRead,
    resolveIncident,
    isUnread,
    metricUnit,
    trackerStatusLabel,
    notificationResolved,
    notificationTitle,
    notificationRoute,
  }
}
