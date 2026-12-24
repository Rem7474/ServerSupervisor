import { describe, expect, inject, it } from 'vitest'
import { withPage } from './helpers'
import { ROLES, type Role } from './setup'

const { hosts, nodes, guests, probes, certificates, targets } = inject('entities')

const EVERYONE = [
  '/', '/docker', '/network', '/security/policy', '/logs', '/security', '/security/exposure', '/security/firewall',
  '/inventory', '/apt', '/alerts', '/hosts/new', '/account', '/scheduled-tasks', '/proxmox', '/monitoring', '/npm',
  '/claude-access', '/status', '/oauth/consent',
  `/hosts/${hosts[0]!.id}`, `/proxmox/nodes/${nodes[0]!.id}`, `/proxmox/guests/${guests[0]!.id}`,
  `/monitoring/probes/${probes[0]!.id}`, `/monitoring/ssl/${certificates[0]!.id}`, '/monitoring/host/unknown',
  `/inventory/${targets[0]!.id}`,
]
const OPERATORS = ['/audit']
const ADMINS = ['/traffic', '/security/threats', '/users', '/settings', '/git-webhooks', '/git-webhooks/unknown', '/release-trackers/unknown', '/runbooks']

function allowed(role: Role): string[] {
  if (role === 'viewer') return EVERYONE
  return role === 'operator' ? [...EVERYONE, ...OPERATORS] : [...EVERYONE, ...OPERATORS, ...ADMINS]
}

describe.concurrent.each(ROLES)('every route, as %s', (role) => {
  const paths = allowed(role)
  // Three pages at a time keeps the run short without starving the server.
  it.for([0, 1, 2])('opens without a JavaScript error (%i/2)', { timeout: 90_000 }, async (shard, { expect }) => {
    await withPage(role, async ({ page, errors }) => {
      for (const path of paths.filter((_, i) => i % 3 === shard)) {
        await page.goto(path, { waitUntil: 'load' })
        await page.locator('main, .page-center, .page').first().waitFor()
        await page.waitForTimeout(400)
        expect.soft(new URL(page.url()).pathname, path).toBe(path)
        expect.soft(errors.splice(0), path).toEqual([])
        expect.soft(await page.locator('.error-boundary').count(), path).toBe(0)
      }
    })
  })

  it.runIf(role !== 'admin')('keeps administration pages closed', async ({ expect }) => {
    await withPage(role, async ({ page }) => {
      for (const path of ADMINS) {
        await page.goto(path)
        await page.locator('main').waitFor()
        expect.soft(new URL(page.url()).pathname, path).not.toBe(path)
      }
    })
  })
})

it('lists every route of the router', async () => {
  const { default: source } = await import('../src/router/index.ts?raw')
  const declared = [...source.matchAll(/path: '(\/[^']*)'/g)].map((m) => m[1]!).filter((p) => !p.includes('pathMatch') && p !== '/login')
  const covered = [...EVERYONE, ...OPERATORS, ...ADMINS]
  const missing = declared.filter((route) => !covered.some((path) => new RegExp(`^${route.replace(/:[a-z]+/g, '[^/]+')}$`).test(path)))
  expect(missing).toEqual([])
})
