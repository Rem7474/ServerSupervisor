import { chromium, type BrowserContext } from 'playwright'
import type { TestProject } from 'vitest/node'

export const ROLES = ['admin', 'operator', 'viewer'] as const
export type Role = (typeof ROLES)[number]
export interface Named { id: string; name: string }
export type StorageState = Awaited<ReturnType<BrowserContext['storageState']>>

declare module 'vitest' {
  export interface ProvidedContext {
    baseURL: string
    /** `limited` is an operator who only holds the first host of `entities`. */
    sessions: Record<Role | 'limited', StorageState>
    account: { username: string; password: string }
    entities: Record<'hosts' | 'nodes' | 'guests' | 'probes' | 'certificates' | 'targets' | 'ups', Named[]>
  }
}

const PASSWORD = process.env.ADMIN_PASSWORD || 'DemoPass123!'
const ACCOUNTS: Record<Role, string> = {
  admin: process.env.ADMIN_USER || 'demo',
  operator: 'e2e-operator',
  viewer: 'e2e-viewer',
}
const LIMITED = 'e2e-limited'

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
    for (const [username, role] of [[ACCOUNTS.operator, 'operator'], [ACCOUNTS.viewer, 'viewer'], [LIMITED, 'operator']] as const) {
      if (known.includes(`"${username}"`)) continue
      const res = await admin.request.post('/api/v1/users', {
        headers: { 'X-CSRF-Token': csrf },
        data: { username, password: PASSWORD, role },
      })
      if (!res.ok()) throw new Error(`creating ${username}: ${res.status()} ${await res.text()}`)
    }

    const [firstHost] = await get('/hosts') as Named[]
    const granted = await admin.request.put(`/api/v1/hosts/${firstHost!.id}/permissions/${LIMITED}`, {
      headers: { 'X-CSRF-Token': csrf },
      data: { level: 'operator' },
    })
    if (!granted.ok()) throw new Error(`limiting ${LIMITED}: ${granted.status()} ${await granted.text()}`)

    const [operator, viewer, limited] = await Promise.all([ACCOUNTS.operator, ACCOUNTS.viewer, LIMITED].map(signIn)) as [BrowserContext, BrowserContext, BrowserContext]
    provide('baseURL', baseURL)
    provide('account', { username: ACCOUNTS.viewer, password: PASSWORD })
    provide('sessions', {
      admin: await admin.storageState(),
      operator: await operator.storageState(),
      viewer: await viewer.storageState(),
      limited: await limited.storageState(),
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
      ups: await list('/ups'),
    })
  } finally {
    await browser.close()
  }
}
