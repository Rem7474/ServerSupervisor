import { describe, expect, inject, it } from 'vitest'
import { withPage } from './helpers'
import { ROLES, type Role } from './setup'

const { hosts, nodes, guests, probes, certificates, targets, ups } = inject('entities')

const EVERYONE = [
  '/', '/docker', '/network', '/security/policy', '/logs', '/security', '/security/exposure', '/security/firewall',
  '/inventory', '/apt', '/alerts', '/account', '/scheduled-tasks', '/proxmox', '/monitoring', '/monitoring/board', '/npm',
  '/status', '/oauth/consent',
  `/hosts/${hosts[0]!.id}`, `/proxmox/nodes/${nodes[0]!.id}`, `/proxmox/guests/${guests[0]!.id}`,
  `/monitoring/probes/${probes[0]!.id}`, `/monitoring/ssl/${certificates[0]!.id}`, '/monitoring/host/unknown',
  `/inventory/${targets[0]!.id}`, '/ups', `/ups/${ups[0]!.id}`,
]
const OPERATORS = ['/audit']
const ADMINS = ['/hosts/new', '/security/watch', '/traffic', '/security/threats', '/users', '/settings', '/git-webhooks', '/git-webhooks/unknown', '/pull-requests', '/release-trackers/unknown', '/runbooks']

/** Addresses that only lead to another page. */
const REDIRECTS: Record<string, Record<Role, string>> = {
  '/connected-apps': { viewer: '/account?tab=api-keys', operator: '/account?tab=api-keys', admin: '/settings?tab=integrations' },
  // Where GitHub sends an administrator back; anyone else is refused there.
  '/settings/github': { viewer: '/settings?tab=integrations', operator: '/settings?tab=integrations', admin: '/settings?tab=integrations' },
}

/** Pages the role cannot open: nothing may link to them. */
const CLOSED: Record<Role, string[]> = {
  viewer: [...OPERATORS, ...ADMINS, '/release-trackers'],
  operator: [...ADMINS, '/release-trackers'],
  admin: [],
}

function allowed(role: Role): string[] {
  if (role === 'viewer') return EVERYONE
  return role === 'operator' ? [...EVERYONE, ...OPERATORS] : [...EVERYONE, ...OPERATORS, ...ADMINS]
}

describe.concurrent.each(ROLES)('every route, as %s', (role) => {
  const paths = allowed(role)
  // Three pages at a time keeps the run short without starving the server.
  it.for([0, 1, 2])('opens without a JavaScript error or a refused request (%i/2)', { timeout: 90_000 }, async (shard, { expect }) => {
    await withPage(role, async ({ page, errors, failures }) => {
      for (const path of paths.filter((_, i) => i % 3 === shard)) {
        await page.goto(path, { waitUntil: 'load' })
        await page.locator('main, .page-center, .page').first().waitFor()
        await page.waitForTimeout(400)
        expect.soft(new URL(page.url()).pathname, path).toBe(path)
        expect.soft(errors.splice(0), path).toEqual([])
        expect.soft(failures.splice(0).filter((f) => f.startsWith('403')), path).toEqual([])
        const links = await page.locator('a[href^="/"]').evaluateAll((all) => all.map((a) => new URL((a as HTMLAnchorElement).href).pathname))
        expect.soft(links.filter((to) => CLOSED[role].some((closed) => to === closed || to.startsWith(`${closed}/`))), path).toEqual([])
        expect.soft(await page.locator('.error-boundary').count(), path).toBe(0)
      }
    })
  })

  it('is led to a page the role can open', async ({ expect }) => {
    await withPage(role, async ({ page, errors, failures }) => {
      for (const [from, to] of Object.entries(REDIRECTS)) {
        await page.goto(from, { waitUntil: 'load' })
        await page.locator('main').first().waitFor()
        await page.waitForTimeout(400)
        const { pathname, search } = new URL(page.url())
        expect.soft(pathname + search, from).toBe(to[role])
        expect.soft([...errors.splice(0), ...failures.splice(0).filter((f) => f.startsWith('403'))], from).toEqual([])
      }
    })
  })

  it.runIf(role !== 'admin')('says that administration pages are closed', async ({ expect }) => {
    await withPage(role, async ({ page }) => {
      for (const path of ADMINS) {
        await page.goto(path)
        await page.getByText('Accès refusé').waitFor()
        expect.soft(new URL(page.url()).pathname, path).toBe(path)
      }
    })
  })
})

it('lists every route of the router', async () => {
  const manifests = import.meta.glob<string>('../src/modules/*/manifest.ts', { query: '?raw', import: 'default', eager: true })
  const source = [(await import('../src/router/index.ts?raw')).default, ...Object.values(manifests)].join('\n')
  const declared = [...source.matchAll(/path: '(\/[^']*)'/g)].map((m) => m[1]!).filter((p) => !p.includes('pathMatch') && p !== '/login')
  const covered = [...EVERYONE, ...OPERATORS, ...ADMINS, ...Object.keys(REDIRECTS)]
  const missing = declared.filter((route) => !covered.some((path) => new RegExp(`^${route.replace(/:[a-z]+/g, '[^/]+')}$`).test(path)))
  expect(missing).toEqual([])
})
