import axios, { AxiosInstance, AxiosError, InternalAxiosRequestConfig } from 'axios'
import { useAuthStore } from '../stores/auth'
import { emitCachedData, emitHttpError, emitNetworkOk } from '../utils/httpErrorBus'
import { i18n, localeTag } from '../i18n'
import { keyedErrorMessage } from '../utils/translateError'
import { returnQuery } from '../utils/loginReturn'

export type JsonObject = Record<string, unknown>

/**
 * A precise custom time window (ISO 8601 UTC strings), as produced by
 * components/common/TimeRangePicker.vue's `from`/`to`. Optional and additive
 * everywhere it's accepted — the server ignores the accompanying `period`
 * once both are present (see parseTimeRange, server/internal/handlers), so
 * sending both at once is safe.
 */
export interface TimeRange {
  from?: string | null
  to?: string | null
}

/** Spreads a TimeRange into query params, omitting from/to when unset. */
export function rangeParams(range?: TimeRange): { from?: string; to?: string } {
  if (!range?.from || !range?.to) return {}
  return { from: range.from, to: range.to }
}

type ApiErrorLike = {
  response?: {
    data?: {
      error?: unknown
      message?: unknown
      i18nKey?: unknown
      params?: Record<string, string>
    }
  }
  message?: unknown
  name?: unknown
  isAxiosError?: unknown
}

function asApiErrorLike(error: unknown): ApiErrorLike {
  return typeof error === 'object' && error !== null ? (error as ApiErrorLike) : {}
}

/**
 * Shared axios instance. The session is carried by an httpOnly cookie
 * (ss_access) set by the server on /api/auth/login and rotated on
 * /api/auth/refresh. Every per-domain module imports this instance.
 */
export const api: AxiosInstance = axios.create({
  baseURL: '/api',
  timeout: 30000,
  withCredentials: true,
})

const CSRF_COOKIE = 'ss_csrf'

function readCSRFFromCookie(): string {
  const prefix = `${CSRF_COOKIE}=`
  const parts = document.cookie ? document.cookie.split('; ') : []
  for (const part of parts) {
    if (part.startsWith(prefix)) {
      try {
        return decodeURIComponent(part.slice(prefix.length))
      } catch {
        return part.slice(prefix.length)
      }
    }
  }
  return ''
}

function isStateChangingMethod(method?: string): boolean {
  if (!method) return false
  const m = method.toUpperCase()
  return m === 'POST' || m === 'PUT' || m === 'PATCH' || m === 'DELETE'
}

/**
 * A sign-in endpoint answers 401 to refuse what was presented, not because a
 * session ended: the form shows the reason, so the page must not reload.
 */
function isSignInRequest(url?: string): boolean {
  return url === '/auth/login' || !!url?.startsWith('/auth/webauthn/login/')
}

let redirectingToLogin = false

/**
 * To call when a sign-out starts: it loads /login by itself, and the 401 of a
 * request still running must not interrupt that with a second redirect.
 */
export function claimLoginRedirect(): void {
  redirectingToLogin = true
}

function hardRedirectToLogin(): void {
  if (redirectingToLogin) return
  redirectingToLogin = true

  const now = Date.now()
  const back = new URLSearchParams(returnQuery(window.location.pathname + window.location.search)).toString()
  const target = `/login?reauth=${now}${back ? `&${back}` : ''}`

  if (window.location.pathname === '/login') {
    window.location.replace(target)
    setTimeout(() => window.location.reload(), 50)
    return
  }

  window.location.replace(target)
}

/**
 * Normalize API/Network error objects into a user-facing message, in the
 * active UI language: a catalogued `i18nKey` wins, then the server's own
 * message (rendered for the Accept-Language sent below), then `fallback`.
 * Axios's own `message` ("Network Error", "Request failed with status code
 * 500") is English transport jargon, so it is never shown; a plain `Error`'s
 * message still is.
 */
export function getApiErrorMessage(
  error: unknown,
  fallback: string = i18n.global.t('common.genericError')
): string {
  const parsed = asApiErrorLike(error)
  const data = parsed.response?.data
  const keyed = keyedErrorMessage(data)
  if (keyed) return keyed

  const ownMessage = parsed.isAxiosError === true ? undefined : parsed.message
  const message = data?.error || data?.message || ownMessage
  return message ? String(message) : fallback
}

/**
 * The CSRF token is mirrored in a readable cookie (ss_csrf) and must be echoed
 * in the X-CSRF-Token header on every state-changing request (double-submit
 * pattern). X-Requested-With remains as defense-in-depth.
 *
 * Accept-Language carries the UI language rather than the browser's, so the
 * server's catalogued error messages (apperr.Error.I18n) match what the user
 * reads everywhere else, including after a manual language switch.
 */
api.interceptors.request.use((config: InternalAxiosRequestConfig) => {
  const headers = config.headers as Record<string, string>
  headers['Accept-Language'] = localeTag()
  if (isStateChangingMethod(config.method)) {
    const csrf = readCSRFFromCookie()
    if (csrf) headers['X-CSRF-Token'] = csrf
  }
  headers['X-Requested-With'] = 'XMLHttpRequest'
  return config
})

/**
 * Handle 401 (unauthorized) by logging out and redirecting to login.
 * Silently ignore aborted requests (AbortController / component unmount).
 */
let lastNetworkOkAt = 0
api.interceptors.response.use(
  (response) => {
    const cachedAt = response.headers?.['x-ss-cached']
    if (cachedAt !== undefined) {
      const at = new Date(String(cachedAt))
      emitCachedData(Number.isNaN(at.getTime()) ? null : at)
      // The next live answer must say so at once.
      lastNetworkOkAt = 0
      return response
    }
    // Signal connectivity recovery (throttled) so the offline banner can clear.
    const now = Date.now()
    if (now - lastNetworkOkAt > 3000) {
      lastNetworkOkAt = now
      emitNetworkOk()
    }
    return response
  },
  (error: AxiosError) => {
    if (axios.isCancel(error)) {
      return Promise.reject(error)
    }
    // The service worker's own "no network" answer is not an error of the server.
    const status = error.response?.headers?.['x-ss-offline'] ? null : error.response?.status ?? null
    if (status === 401) {
      if (isSignInRequest(error.config?.url)) return Promise.reject(error)
      void useAuthStore().logout().then(hardRedirectToLogin)
    } else if (status === 403) {
      // A refused read says nothing about what the user just did: the screen that
      // started it handles it. The banner answers a command.
      if (!isStateChangingMethod(error.config?.method)) return Promise.reject(error)
      emitHttpError(403, i18n.global.t('common.httpForbidden'))
    } else if (status === 502) {
      // apperr.BadGateway: an upstream dependency (Proxmox, a Git provider, …)
      // failed or rejected our credentials — distinct from a genuine internal
      // error, and retrying won't help until the upstream config is fixed.
      emitHttpError(502, i18n.global.t('common.httpBadGateway'))
    } else if (status && status >= 500) {
      emitHttpError(status, i18n.global.t('common.httpServerError'))
    } else if (status === null) {
      emitHttpError(null, i18n.global.t('common.httpNetworkError'))
    }
    return Promise.reject(error)
  }
)

/**
 * Check if an axios error was caused by intentional cancellation.
 */
export function isApiAbort(error: unknown): boolean {
  const parsed = asApiErrorLike(error)
  return (
    axios.isCancel(error) ||
    parsed.name === 'CanceledError' ||
    parsed.name === 'AbortError'
  )
}
