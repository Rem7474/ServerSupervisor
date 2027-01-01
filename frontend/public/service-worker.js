// Replaced at build time (vite.config.js).
const SW_VERSION = '__SW_VERSION__'
const STATIC_CACHE_PREFIX = 'serversupervisor-static'
const RUNTIME_CACHE_PREFIX = 'serversupervisor-runtime'
const CACHE_NAME = `${STATIC_CACHE_PREFIX}-${SW_VERSION}`
const RUNTIME_CACHE = `${RUNTIME_CACHE_PREFIX}-${SW_VERSION}`
const CACHE_PREFIXES = [STATIC_CACHE_PREFIX, RUNTIME_CACHE_PREFIX]
const ASSETS_TO_CACHE = [
  '/',
  '/index.html',
  '/manifest.json',
]
// Raised at each sign-out: an answer asked for before must not be kept after.
let session = 0

// Installation: cache static assets
self.addEventListener('install', (event) => {
  console.log('[ServiceWorker] Installing service worker...')
  event.waitUntil(
    caches.open(CACHE_NAME)
      .then((cache) => {
        console.log('[ServiceWorker] Caching essential assets')
        return cache.addAll(ASSETS_TO_CACHE)
      })
      .then(() => self.skipWaiting())
  )
})

// Activation: clean old caches
self.addEventListener('activate', (event) => {
  console.log('[ServiceWorker] Activating service worker...')
  event.waitUntil(
    caches.keys()
      .then((cacheNames) => {
        return Promise.all(
          cacheNames.map((cacheName) => {
            const isServerSupervisorCache = CACHE_PREFIXES.some((prefix) => cacheName.startsWith(prefix))
            if (isServerSupervisorCache && cacheName !== CACHE_NAME && cacheName !== RUNTIME_CACHE) {
              console.log('[ServiceWorker] Deleting old cache:', cacheName)
              return caches.delete(cacheName)
            }
          })
        )
      })
      .then(() => self.clients.claim())
  )
})

// Fetch: implement caching strategy
self.addEventListener('fetch', (event) => {
  const url = new URL(event.request.url)

  // Skip non-GET requests
  if (event.request.method !== 'GET') {
    return
  }

  // Skip external APIs and websockets
  if (url.origin !== self.location.origin || url.protocol === 'ws:' || url.protocol === 'wss:') {
    return
  }

  // HTML navigations: network-first to avoid stale app shell after tab resume/deploy.
  if (event.request.mode === 'navigate' || event.request.destination === 'document') {
    event.respondWith(
      fetch(event.request)
        .then((response) => {
          if (response && response.status === 200) {
            const clone = response.clone()
            caches.open(CACHE_NAME).then((cache) => cache.put('/index.html', clone))
          }
          return response
        })
        .catch(async () => {
          const cachedPage = await caches.match(event.request)
          if (cachedPage) {
            return cachedPage
          }
          const cachedShell = await caches.match('/index.html')
          if (cachedShell) {
            return cachedShell
          }
          return new Response(
            'Offline - application shell unavailable',
            {
              status: 503,
              statusText: 'Service Unavailable',
              headers: { 'Content-Type': 'text/plain' },
            }
          )
        })
    )
    return
  }

  // Endpoints whose GET response must never be served stale from cache — a
  // transient network failure right after a redeploy (backend container
  // bouncing) would otherwise silently rehydrate the *first-ever* cached
  // snapshot (e.g. settings from before SMTP/notifications were configured)
  // instead of surfacing a visible error, indistinguishable from real data.
  const NO_CACHE_FALLBACK_PATHS = ['/api/v1/settings']
  const noCacheFallback = NO_CACHE_FALLBACK_PATHS.some(
    (p) => url.pathname === p || url.pathname.startsWith(p + '/')
  )

  // API requests: network-first with cache fallback
  if (url.pathname.startsWith('/api/')) {
    const askedIn = session
    event.respondWith(
      fetch(event.request)
        .then((response) => {
          // Cache successful API responses
          if (response && response.status === 200 && !noCacheFallback) {
            const responseClone = response.clone()
            caches.open(RUNTIME_CACHE).then(async (c) => {
              if (askedIn !== session) return
              await c.put(event.request, responseClone)
              // The copy lasts as long as the body: the account may have left meanwhile.
              if (askedIn !== session) await c.delete(event.request)
            })
          }
          return response
        })
        .catch(() => {
          if (noCacheFallback) {
            return new Response(
              JSON.stringify({ error: 'Network error - please retry' }),
              {
                status: 503,
                statusText: 'Service Unavailable',
                headers: { 'Content-Type': 'application/json', 'X-SS-Offline': '1' }
              }
            )
          }
          // Return cached response if network fails
          return caches.match(event.request)
            .then((cachedResponse) => {
              if (cachedResponse) {
                console.log('[ServiceWorker] Serving cached API response:', url.pathname)
                // Told apart from a live answer, with the date the server gave it.
                const headers = new Headers(cachedResponse.headers)
                headers.set('X-SS-Cached', headers.get('date') || '')
                return new Response(cachedResponse.body, {
                  status: cachedResponse.status,
                  statusText: cachedResponse.statusText,
                  headers,
                })
              }
              // If no cache and no network, return offline page
              return new Response(
                JSON.stringify({ error: 'Offline - no cached data available' }),
                {
                  status: 503,
                  statusText: 'Service Unavailable',
                  headers: { 'Content-Type': 'application/json', 'X-SS-Offline': '1' }
                }
              )
            })
        })
    )
    return
  }

  // Static assets: cache-first strategy
  event.respondWith(
    caches.match(event.request)
      .then((cachedResponse) => {
        if (cachedResponse) {
          // Cache hit - return cached version and update in background
          fetch(event.request)
            .then((response) => {
              if (response && response.status === 200) {
                caches.open(CACHE_NAME)
                  .then((cache) => cache.put(event.request, response))
              }
            })
            .catch(() => {}) // Ignore network errors in background
          return cachedResponse
        }
        // No cache - fetch from network
        return fetch(event.request)
          .then((response) => {
            // Cache successful responses
            if (response && response.status === 200 && response.type === 'basic') {
              const responseToCache = response.clone()
              caches.open(CACHE_NAME)
                .then((cache) => cache.put(event.request, responseToCache))
            }
            return response
          })
          .catch(() => {
            // Network failed and no cache available
            // Return offline page for HTML requests
            if (event.request.destination === 'document') {
              return caches.match('/index.html')
            }
            return new Response(
              'Offline - resource not available',
              {
                status: 503,
                statusText: 'Service Unavailable',
                headers: { 'Content-Type': 'text/plain' }
              }
            )
          })
      })
  )
})

// Handle incoming Web Push notifications (background / app closed on mobile)
self.addEventListener('push', (event) => {
  let data = {}
  if (event.data) {
    try {
      data = event.data.json()
    } catch {
      data.body = event.data.text()
    }
  }
  const isResolved = data.status === 'resolved'
  const title = data.title || 'ServerSupervisor'
  const options = {
    body: data.body || 'Nouvelle notification disponible',
    icon: '/assets/pwa/icon-192.png',
    badge: '/assets/pwa/badge-96.png',
    tag: data.tag || 'ss-alert',
    data: { url: data.url || '/alerts?tab=warroom' },
    requireInteraction: false,
    // Resolved notifications reuse the same tag as the original alert: showNotification()
    // then updates it in place. renotify:false + silent keeps that update quiet (no new
    // sound/vibration) instead of re-alerting for something that's now fixed.
    renotify: !isResolved,
    silent: isResolved,
  }
  event.waitUntil(
    self.registration.showNotification(title, options)
  )
})

// Open / focus the app when a push notification is clicked
self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  const targetUrl = (event.notification.data && event.notification.data.url) || '/alerts?tab=warroom'
  const absoluteTarget = new URL(targetUrl, self.location.origin).href
  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((clientList) => {
      // Prefer a tab already showing the exact target URL
      for (const client of clientList) {
        if (client.url === absoluteTarget && 'focus' in client) {
          return client.focus()
        }
      }
      // Fall back to any open app tab and navigate it to the target
      for (const client of clientList) {
        if (client.url.startsWith(self.location.origin) && 'navigate' in client) {
          return client.focus().then(() => client.navigate(absoluteTarget))
        }
      }
      // No open tab — open a new window
      return self.clients.openWindow(absoluteTarget)
    })
  )
})

// Background sync for failed requests (optional future feature)
self.addEventListener('sync', (event) => {
  if (event.tag === 'sync-api-requests') {
    console.log('[ServiceWorker] Background sync triggered')
    event.waitUntil(Promise.resolve())
  }
})

// Message handling for client communication
self.addEventListener('message', (event) => {
  // Reject messages from anything but our own origin — a service worker is
  // only ever supposed to be controlled by same-origin clients, but nothing
  // stops a compromised same-origin context (or a browser bug) from being
  // the actual sender, so don't skip this check just because cross-origin
  // postMessage() to a foreign SW isn't normally reachable.
  if (event.origin && event.origin !== self.location.origin) {
    return
  }
  if (event.data && event.data.type === 'SKIP_WAITING') {
    self.skipWaiting()
  }
  if (event.data && event.data.type === 'SIGN_OUT') {
    session++
    const cleared = caches.delete(RUNTIME_CACHE)
    if (event.waitUntil) event.waitUntil(cleared)
  }
  if (event.data && event.data.type === 'CLEAR_CACHE') {
    const cleared = caches.keys().then((cacheNames) =>
      Promise.all(
        cacheNames
          .filter((cacheName) => CACHE_PREFIXES.some((prefix) => cacheName.startsWith(prefix)))
          .map((cacheName) => caches.delete(cacheName))
      )
    ).catch((err) => console.error('[ServiceWorker] CLEAR_CACHE failed:', err))
    if (event.waitUntil) event.waitUntil(cleared)
  }
})
