import { createApp } from 'vue'
import { createPinia } from 'pinia'
import { VueQueryPlugin } from '@tanstack/vue-query'
import App from './App.vue'
import router from './router'
import { queryClient } from './shared/data/queryClient'
import { currentLocale, ensureLocaleMessages, i18n } from './i18n'
import '@tabler/core/dist/css/tabler.min.css'
import '@tabler/core/dist/css/tabler-flags.min.css'
import 'apexcharts/dist/apexcharts.css'
import './style.css'

type FatalDetail = {
  title?: string
  message?: string
}

function escapeHtml(input: string): string {
  return input
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;')
}

const appRoot = document.getElementById('app')

function renderBootPlaceholder(): void {
  if (!appRoot || appRoot.childElementCount > 0) return
  appRoot.innerHTML = `
    <div class="page">
      <div class="page-wrapper">
        <div class="page-body">
          <div class="container-xl">
            <div class="card">
              <div class="card-body py-5 d-flex align-items-center gap-3">
                <div class="spinner-border text-primary" role="status" aria-hidden="true"></div>
                <div>
                  <div class="fw-semibold">${escapeHtml(i18n.global.t('common.bootTitle'))}</div>
                  <div class="text-secondary small">${escapeHtml(i18n.global.t('common.bootSubtitle'))}</div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  `
}

function renderFatalFallback(detail: FatalDetail): void {
  if (!appRoot) return
  const title = escapeHtml(detail.title || i18n.global.t('common.fatalTitle'))
  const message = escapeHtml(detail.message || i18n.global.t('common.fatalMessage'))
  appRoot.innerHTML = `
    <div class="page">
      <div class="page-wrapper">
        <div class="page-body">
          <div class="container-xl">
            <div class="alert alert-danger" role="alert">
              <div class="d-flex">
                <div class="me-3">
                  <span class="avatar avatar-sm bg-danger-lt text-danger">!</span>
                </div>
                <div class="flex-fill">
                  <h3 class="alert-title mb-1">${title}</h3>
                  <div class="text-secondary mb-3">${message}</div>
                  <button type="button" class="btn btn-danger" id="fatal-reload-btn">${escapeHtml(i18n.global.t('common.fatalReload'))}</button>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  `

  const reloadButton = document.getElementById('fatal-reload-btn')
  reloadButton?.addEventListener('click', () => window.location.reload())
}

function toErrorMessage(reason: unknown): string {
  if (reason instanceof Error) {
    return reason.message
  }
  if (typeof reason === 'string') {
    return reason
  }
  return i18n.global.t('common.unknownError')
}

renderBootPlaceholder()

// Chrome/Firefox dispatch this as a genuine `error` event (not just a
// console warning) whenever a ResizeObserver callback itself triggers a
// layout change that would need another notification in the same pass. It
// is purely informational — browser vendors themselves document it as safe
// to ignore — so treating it as fatal here would nuke the whole app over a
// harmless notification-scheduling quirk from any component using
// ResizeObserver (see ProxmoxConsole.vue for the primary fix: deferring the
// observer's own work to the next frame so the loop doesn't happen in the
// first place — this is a second, independent safety net for any other
// component or third-party library that triggers the same message).
function isBenignWindowError(event: ErrorEvent): boolean {
  const msg = toErrorMessage(event.error ?? event.message).toLowerCase()
  return msg.includes('resizeobserver loop')
}

window.addEventListener('error', (event: ErrorEvent) => {
  if (isBenignWindowError(event)) {
    console.warn('[app] Erreur ignorée (bénigne, ResizeObserver):', event.error ?? event.message)
    return
  }
  renderFatalFallback({
    title: i18n.global.t('common.fatalUnhandledError'),
    message: toErrorMessage(event.error ?? event.message),
  })
})

// Errors expected during reconnect/wake: network failures, aborted fetches, WS close races.
// These must NOT destroy the app — just log them.

// Timestamp until which all unhandled rejections are treated as benign.
// Set for 5 s after each ss:app-resume (device wake / tab resume) to absorb
// the burst of transient failures that occur while the network is coming back.
let reconnectWindowUntil = 0
window.addEventListener('ss:app-resume', () => {
  reconnectWindowUntil = Date.now() + 5000
})

function isBenignRejection(reason: unknown): boolean {
  // Inside the reconnect window, all transient errors are expected.
  if (Date.now() < reconnectWindowUntil) return true

  // Check Axios-specific error codes (timeout / network / cancel).
  if (reason !== null && typeof reason === 'object') {
    const code = (reason as { code?: string }).code
    if (
      code === 'ECONNABORTED' ||  // Axios request timeout
      code === 'ERR_NETWORK' ||   // Axios network failure
      code === 'ERR_CANCELED'     // Axios AbortController cancel
    ) return true
  }

  const msg = reason instanceof Error
    ? reason.message.toLowerCase()
    : typeof reason === 'string' ? reason.toLowerCase() : ''
  if (!msg) return false
  return (
    msg.includes('aborted') ||
    msg.includes('abort') ||
    msg.includes('failed to fetch') ||
    msg.includes('unable to preload') ||
    msg.includes('load failed') ||
    msg.includes('networkerror') ||
    msg.includes('network error') ||
    msg.includes('network connection') ||           // Safari: "The network connection was lost."
    msg.includes('the internet connection appears to be offline') ||
    msg.includes('timed out') ||                    // iOS Safari: "The request timed out."
    msg.includes('timeout') ||                      // Axios: "timeout of 30000ms exceeded"
    msg.includes('websocket') ||
    msg.includes('serviceworker') ||                 // Chrome: "Failed to update a ServiceWorker for scope ... fetching the script"
    // axios cancel / browser abort
    (reason instanceof Error && reason.name === 'CanceledError') ||
    (reason instanceof Error && reason.name === 'AbortError')
  )
}

window.addEventListener('unhandledrejection', (event: PromiseRejectionEvent) => {
  if (isBenignRejection(event.reason)) {
    console.warn('[PWA] Unhandled rejection (réseau/veille, ignoré):', event.reason)
    event.preventDefault()
    return
  }
  renderFatalFallback({
    title: i18n.global.t('common.fatalUnhandledRejection'),
    message: toErrorMessage(event.reason),
  })
})

window.addEventListener('ss:fatal-error', (event: Event) => {
  const customEvent = event as CustomEvent<FatalDetail>
  renderFatalFallback(customEvent.detail || {})
})

const app = createApp(App)
app.use(createPinia())
app.use(i18n)
app.use(router)
app.use(VueQueryPlugin, { queryClient })

// The active locale's chunk must be registered before the first render, or the
// UI paints in the fallback language and then swaps. French is the fallback and
// ships in the entry chunk, so this only awaits anything for other locales; a
// failed fetch still mounts (every key falls back to French) rather than
// leaving the boot placeholder up forever.
ensureLocaleMessages(currentLocale())
  .catch((e) => console.warn('[i18n] could not load the active locale, falling back', e))
  .finally(() => app.mount('#app'))

// Register service worker for PWA support
if ('serviceWorker' in navigator && import.meta.env.PROD) {
  window.addEventListener('load', () => {
    navigator.serviceWorker
      .register('/service-worker.js')
      .then((registration) => {
        console.log('[PWA] Service worker registered successfully:', registration)

        // Check for updates every hour. A failed check (network not fully
        // back yet after device wake, transient DNS/TLS hiccup, ...) has no
        // impact — the current service worker keeps running and the next
        // hourly tick retries — so it must never surface as an unhandled
        // rejection (see router/index.ts's purgeChunkRelatedCaches for the
        // same .catch() on the same call).
        setInterval(() => {
          registration.update().catch((error) => {
            console.warn('[PWA] Service worker update check failed (ignored):', error)
          })
        }, 60 * 60 * 1000)
      })
      .catch((error) => {
        console.error('[PWA] Service worker registration failed:', error)
      })

    // Guard against double-reload (controllerchange can fire multiple times during SW swap)
    let reloadPending = false
    navigator.serviceWorker.addEventListener('controllerchange', () => {
      if (reloadPending) return
      reloadPending = true
      console.log('[PWA] Nouvelle version disponible, rechargement dans 300ms...')
      // Small delay so the new SW finishes activating before the page reloads
      setTimeout(() => window.location.reload(), 300)
    })
  })
}