import { chromium, type BrowserContext } from 'playwright'
import type { TestProject } from 'vitest/node'

export const ROLES = ['admin', 'operator', 'viewer'] as const
export type Role = (typeof ROLES)[number]
export interface Named { id: string; name: string }
export type StorageState = Awaited<ReturnType<BrowserContext['storageState']>>

declare module 'vitest' {
  export interface ProvidedContext {
    baseURL: string
    sessions: Record<Role, StorageState>
    account: { username: string; password: string }
    entities: Record<'hosts' | 'nodes' | 'guests' | 'probes' | 'certificates' | 'targets', Named[]>
  }
}

const PASSWORD = process.env.ADMIN_PASSWORD || 'DemoPass123!'
const ACCOUNTS: Record<Role, string> = {
  admin: process.env.ADMIN_USER || 'demo',
  operator: 'e2e-operator',
  viewer: 'e2e-viewer',
}

/** Signs each role in once, and lists the seeded entities the tests open. */
export default async function setup({ provide }: TestProject): Promise<void> {
  const baseURL = process.env.BASE_URL || 'http://localhost:8080'
  const browser = await chromium.launch()
  try {
    const signIn = async (username: string): Promise<BrowserContext> => {
      // A worker taking control reloads the page while the form is being filled.
      const context = await browser.newContext({ baseURL, locale: 'fr-FR', serviceWorkers: 'block' })
      context.setDefaultTimeout(10_000)
      const page = await context.newPage()
      await page.goto('/login')
      await page.fill('input[name="username"]', username)
      await page.fill('input[name="password"]', PASSWORD)
      await page.click('button[type="submit"]')
      await page.waitForURL((url) => url.pathname !== '/login')
      return context
    }

    const admin = await signIn(ACCOUNTS.admin)
    const get = async (path: string) => (await admin.request.get(`/api/v1${path}`)).json()
    const csrf = (await admin.cookies()).find((c) => c.name === 'ss_csrf')?.value ?? ''
    const known = JSON.stringify(await get('/users'))
    for (const role of ['operator', 'viewer'] as const) {
      if (known.includes(`"${ACCOUNTS[role]}"`)) continue
      const res = await admin.request.post('/api/v1/users', {
        headers: { 'X-CSRF-Token': csrf },
        data: { username: ACCOUNTS[role], password: PASSWORD, role },
      })
      if (!res.ok()) throw new Error(`creating ${ACCOUNTS[role]}: ${res.status()} ${await res.text()}`)
    }

    const [operator, viewer] = await Promise.all([signIn(ACCOUNTS.operator), signIn(ACCOUNTS.viewer)])
    provide('baseURL', baseURL)
    provide('account', { username: ACCOUNTS.viewer, password: PASSWORD })
    provide('sessions', {
      admin: await admin.storageState(),
      operator: await operator.storageState(),
      viewer: await viewer.storageState(),
    })

    // Every list endpoint answers either an array or an object wrapping one.
    const list = async (path: string, label = 'name'): Promise<Named[]> => {
      const body = await get(path)
      const rows = Array.isArray(body) ? body : Object.values(body).find(Array.isArray)
      return ((rows ?? []) as Record<string, unknown>[]).map((row) => ({ id: String(row.id), name: String(row[label]) }))
    }
    provide('entities', {
      hosts: await list('/hosts'),
      nodes: await list('/proxmox/nodes', 'node_name'),
      guests: await list('/proxmox/guests'),
      probes: await list('/uptime/probes'),
      certificates: await list('/ssl/certificates'),
      targets: await list('/inventory/targets'),
    })
  } finally {
    await browser.close()
  }
}
