import { afterAll, beforeAll, inject } from 'vitest'
import { chromium, type Browser, type Page } from 'playwright'
import type { Role } from './setup'

let browser: Browser
beforeAll(async () => { browser = await chromium.launch() })
afterAll(async () => { await browser.close() })

export interface Session {
  page: Page
  /** Every API call of the page, as `METHOD /path`. */
  requests: string[]
  /** API answers in error, as `STATUS METHOD /path`. */
  failures: string[]
  /** Uncaught JavaScript errors. */
  errors: string[]
}

/** Runs `use` in a fresh browser context signed in as `role` (null: signed out). */
export async function withPage(role: Role | 'limited' | null, use: (session: Session) => Promise<void>, { serviceWorkers = 'block' as 'allow' | 'block' } = {}): Promise<void> {
  const context = await browser.newContext({
    baseURL: inject('baseURL'),
    storageState: role ? inject('sessions')[role] : undefined,
    viewport: { width: 1440, height: 900 },
    locale: 'fr-FR',
    // By default blocked: the worker would answer from its cache and hide requests.
    serviceWorkers,
  })
  context.setDefaultTimeout(10_000)
  const page = await context.newPage()
  const session: Session = { page, requests: [], failures: [], errors: [] }
  const apiPath = (url: string) => {
    const { pathname } = new URL(url)
    return pathname.startsWith('/api/') ? pathname : null
  }
  page.on('request', (r) => { const path = apiPath(r.url()); if (path) session.requests.push(`${r.method()} ${path}`) })
  page.on('websocket', (ws) => { session.requests.push(`WS ${apiPath(ws.url())}`) })
  page.on('response', (r) => {
    const path = apiPath(r.url())
    if (path && r.status() >= 400) session.failures.push(`${r.status()} ${r.request().method()} ${path}`)
  })
  page.on('pageerror', (e) => { session.errors.push(e.message) })
  try {
    await use(session)
  } finally {
    await context.close()
  }
}

/** Navigates inside the running app, as the command palette does, without a reload. */
export async function navigate(page: Page, path: string): Promise<void> {
  await page.evaluate((to) => {
    window.history.pushState({}, '', to)
    window.dispatchEvent(new PopStateEvent('popstate', { state: null }))
  }, path)
}
