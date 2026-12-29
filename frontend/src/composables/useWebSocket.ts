import { ref, onMounted, onUnmounted, Ref } from 'vue'
import mitt from 'mitt'
import { useAuthStore } from '../stores/auth'
import { i18n } from '../i18n'

// The session cookie (ss_access) is sent automatically by the browser on the
// WebSocket upgrade; no in-band auth message is necessary anymore. We keep the
// auth store reference around to gate connection attempts on whether the user
// is logged in at all.

type WebSocketStatus = 'connecting' | 'connected' | 'reconnecting' | 'error' | 'disconnected'

type WsEvents = {
  reconnected: { path: string; timestamp: number }
}

interface UseWebSocketOptions {
  debounceMs?: number
}

interface SendOptions {
  stringify?: boolean
}

interface UseWebSocketApi {
  wsStatus: Ref<WebSocketStatus>
  wsError: Ref<string>
  retryCount: Ref<number>
  dataStaleAlert: Ref<boolean>
  reconnect: () => void
  disconnect: () => void
  send: (message: unknown, options?: SendOptions) => boolean
  wsEvents: typeof wsEvents
}

export const wsEvents = mitt<WsEvents>()

/**
 * WebSocket status values:
 *   'connecting'   — initial connection attempt
 *   'connected'    — open and authenticated
 *   'reconnecting' — lost connection, retrying
 *   'error'        — blocked (403 origin, 401 auth) — no auto-retry
 *   'disconnected' — manually closed
 */
export function useWebSocket<TPayload = unknown>(
  path: string,
  onMessage: (payload: TPayload) => void,
  options: UseWebSocketOptions = {}
): UseWebSocketApi {
  const { debounceMs = 0 } = options
  const auth = useAuthStore()

  const wsStatus: Ref<WebSocketStatus> = ref('connecting')
  const wsError: Ref<string> = ref('')
  const retryCount: Ref<number> = ref(0)
  const dataStaleAlert: Ref<boolean> = ref(false)

  let ws: WebSocket | null = null
  let retryTimer: ReturnType<typeof setTimeout> | null = null
  let debounceTimer: ReturnType<typeof setTimeout> | null = null
  let staleAlertTimer: ReturnType<typeof setTimeout> | null = null
  let manualClose = false
  let lastResumeReconnectAt = 0
  let receivedFirstMessage = false

  // Exponential backoff: 2s, 4s, 8s, capped at 30s
  function retryDelay(): number {
    return Math.min(2000 * Math.pow(2, retryCount.value), 30000)
  }

  // Terminal failure: report it and drop the socket without letting its
  // onclose schedule a retry — the retry path would overwrite the error
  // status with 'reconnecting' and loop against a server that keeps refusing.
  function failWithoutRetry(message: string): void {
    wsStatus.value = 'error'
    wsError.value = message
    if (ws) {
      ws.onclose = null
      ws.close()
      ws = null
    }
  }

  function connect(): void {
    if (!auth.isAuthenticated) return
    manualClose = false
    receivedFirstMessage = false

    // Cancel any pending retry timer so handleAppResume can't trigger a double-connect
    if (retryTimer) { clearTimeout(retryTimer); retryTimer = null }

    // Close any existing socket before opening a new one (prevents double-instance on reconnect)
    if (ws && ws.readyState !== WebSocket.CLOSED) {
      ws.onclose = null
      ws.close()
      ws = null
    }

    const protocol = window.location.protocol === 'https:' ? 'wss' : 'ws'
    const url = `${protocol}://${window.location.host}${path}`
    ws = new WebSocket(url)

    ws.onopen = () => {
      const wasReconnecting = retryCount.value > 0 || wsStatus.value === 'reconnecting'
      // Authentication is carried by the ss_access httpOnly cookie attached to
      // the upgrade request; no in-band auth message is sent anymore.
      if (wasReconnecting) {
        dataStaleAlert.value = true
        wsEvents.emit('reconnected', { path, timestamp: Date.now() })
        if (staleAlertTimer) clearTimeout(staleAlertTimer)
        staleAlertTimer = setTimeout(() => {
          dataStaleAlert.value = false
        }, 3000)
      }
      // Status moves to 'connected' only after the first valid message
    }

    ws.onmessage = (event: MessageEvent) => {
      try {
        const payload = JSON.parse(event.data)

        // Auth error from server (invalid/expired token)
        if (payload.type === 'auth_error') {
          failWithoutRetry(i18n.global.t('common.wsAuthRefused'))
          return
        }

        // First valid message = truly connected
        if (wsStatus.value !== 'connected') {
          wsStatus.value = 'connected'
          wsError.value = ''
          retryCount.value = 0
        }

        // First message bypasses the debounce so the initial paint is instant.
        // Subsequent messages are throttled by `debounceMs` to coalesce bursts.
        if (debounceMs > 0 && receivedFirstMessage) {
          clearTimeout(debounceTimer!)
          debounceTimer = setTimeout(() => onMessage(payload), debounceMs)
        } else {
          receivedFirstMessage = true
          onMessage(payload)
        }
      } catch {
        // Ignore malformed payloads
      }
    }

    ws.onerror = () => {
      // onerror always fires just before onclose — let onclose handle retry logic
    }

    ws.onclose = (event: CloseEvent) => {
      if (manualClose) {
        wsStatus.value = 'disconnected'
        return
      }

      // 403 = origin rejected by CheckOrigin (misconfigured BASE_URL)
      // 1008 = policy violation
      if (event.code === 1002 || event.code === 1008) {
        wsStatus.value = 'error'
        wsError.value = i18n.global.t('common.wsConnectionRefused')
        return // No retry — it will keep failing
      }

      // 4001 = custom auth error code we could use in future
      if (event.code === 4001) {
        wsStatus.value = 'error'
        wsError.value = i18n.global.t('common.wsSessionExpired')
        return
      }

      // For 403 (gorilla sends this as HTTP before upgrade), code will be 1006 (abnormal closure)
      // We detect it via the fact that we never reached 'connected'
      wsStatus.value = 'reconnecting'
      if (retryCount.value === 0) {
        wsError.value = i18n.global.t('common.wsUnreachable')
      } else {
        wsError.value = ''
      }

      retryCount.value++
      const delay = retryDelay()
      retryTimer = setTimeout(connect, delay)
    }
  }

  function disconnect(): void {
    manualClose = true
    if (retryTimer) clearTimeout(retryTimer)
    if (debounceTimer) clearTimeout(debounceTimer)
    if (staleAlertTimer) clearTimeout(staleAlertTimer)
    if (ws) {
      ws.onopen = null
      ws.onmessage = null
      ws.onerror = null
      ws.onclose = null
      ws.close()
      ws = null
    }
    dataStaleAlert.value = false
    wsStatus.value = 'disconnected'
  }

  function send(message: unknown, { stringify = true }: SendOptions = {}): boolean {
    if (!ws || ws.readyState !== WebSocket.OPEN) return false
    try {
      ws.send(stringify ? JSON.stringify(message) : (message as string))
      return true
    } catch {
      return false
    }
  }

  function handleAppResume(): void {
    const now = Date.now()
    if (now - lastResumeReconnectAt < 1500) return
    lastResumeReconnectAt = now

    const state = ws?.readyState
    const isClosedOrMissing = !ws || state === WebSocket.CLOSED
    const isRecoverableState = wsStatus.value === 'reconnecting' || wsStatus.value === 'error'
    if (isClosedOrMissing || isRecoverableState) {
      connect()
    }
  }

  onMounted(() => {
    connect()
    window.addEventListener('ss:app-resume', handleAppResume as EventListener)
  })
  onUnmounted(() => {
    window.removeEventListener('ss:app-resume', handleAppResume as EventListener)
    disconnect()
  })

  return { wsStatus, wsError, retryCount, dataStaleAlert, reconnect: connect, disconnect, send, wsEvents }
}
