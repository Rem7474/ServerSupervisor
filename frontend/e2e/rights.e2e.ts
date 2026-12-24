import { describe, expect, inject, it } from 'vitest'
import { withPage } from './helpers'

const { hosts, nodes, guests } = inject('entities')
const TABBED = [
  `/hosts/${hosts[0]!.id}`, `/proxmox/nodes/${nodes[0]!.id}`, `/proxmox/guests/${guests[0]!.id}`,
  '/alerts', '/network', '/account', '/docker', '/apt', '/inventory', '/proxmox',
]

describe.concurrent.each(['viewer', 'operator'] as const)('as %s', (role) => {
  it.for([0, 1])('no tab starts a refused request (%i/1)', { timeout: 90_000 }, async (shard, { expect }) => {
    await withPage(role, async ({ page, failures }) => {
      for (const path of TABBED.filter((_, i) => i % 2 === shard)) {
        await page.goto(path, { waitUntil: 'load' })
        const tabs = page.locator('main .nav-tabs .nav-link')
        await tabs.first().waitFor({ timeout: 4_000 }).catch(() => {})
        for (const tab of await tabs.all()) {
          if (await tab.isVisible()) await tab.click()
          await page.waitForTimeout(250)
        }
        expect.soft(failures.splice(0).filter((f) => f.startsWith('403')), path).toEqual([])
        expect.soft(await page.getByText("Vous n'avez pas les droits").count(), path).toBe(0)
      }
    })
  })
})

describe.concurrent('commands of an administrator', () => {
  it.for(['viewer', 'admin'] as const)('proxy hosts and network layout, as %s', async (role, { expect }) => {
    await withPage(role, async ({ page }) => {
      const active = (scope: string) => page.locator(`${scope} :is(input, select, button):enabled`).count()
      // The demo fleet has no NPM connection.
      const proxyHost = { id: 'sample', connection_name: 'demo', domain_names: ['sample.example'], forward_host: '10.0.0.1', forward_port: 80, npm_enabled: true, ssl_enabled: true }
      await page.route('**/api/v1/npm/proxy-hosts', (r) => r.fulfill({ json: { proxy_hosts: [proxyHost] } }))
      await page.goto('/npm')
      await page.locator('tbody input[type=checkbox]').first().waitFor()
      const switches = await active('tbody')
      await page.goto('/network')
      await page.getByRole('tab', { name: 'Configuration' }).or(page.getByRole('button', { name: 'Configuration' })).first().click()
      await page.locator('.network-config input').first().waitFor()
      const fields = await active('.network-config')
      if (role === 'admin') expect([switches > 0, fields > 0]).toEqual([true, true])
      else expect([switches, fields]).toEqual([0, 0])
    })
  })

  it('hides from a viewer what the server refuses', async ({ expect }) => {
    await withPage('viewer', async ({ page }) => {
      await page.goto('/')
      await page.getByRole('heading', { name: 'Dashboard' }).waitFor()
      expect(await page.getByText('Ajouter un hôte').count()).toBe(0)
      await page.goto(`/hosts/${hosts[0]!.id}`)
      await page.getByRole('heading', { name: hosts[0]!.name }).waitFor()
      expect(await page.getByRole('button', { name: 'Modifier' }).count()).toBe(0)
    })
  })
})

it('leaves no API answer in the browser after signing out', async () => {
  await withPage(null, async ({ page }) => {
    const { username, password } = inject('account')
    await page.goto('/login')
    // The worker reloads the page when it takes control: sign in after that.
    await page.waitForFunction(() => navigator.serviceWorker.controller !== null)
    await page.waitForTimeout(500)
    await page.fill('input[name="username"]', username)
    await page.fill('input[name="password"]', password)
    await page.click('button[type="submit"]')
    await page.waitForURL((url) => url.pathname !== '/login')
    const cached = () => page.evaluate(async () => {
      const urls: string[] = []
      for (const name of await caches.keys()) for (const r of await (await caches.open(name)).keys()) urls.push(new URL(r.url).pathname)
      // Outside of v1, the sign-in page reads whether single sign-on is offered.
      return urls.filter((u) => u.startsWith('/api/v1/')).length
    })
    await page.goto('/docker')
    await expect.poll(cached, { timeout: 10_000 }).toBeGreaterThan(0)
    await page.locator('.topbar-user-name').click()
    await page.getByText('Déconnexion').click()
    await page.waitForURL('**/login')
    await expect.poll(cached).toBe(0)
  }, { serviceWorkers: 'allow' })
})

it('shows an account limited to one host nothing of the others, without a refusal', { timeout: 90_000 }, async ({ expect }) => {
  const [shown, ...others] = inject('entities').hosts
  await withPage('limited', async ({ page, failures, errors }) => {
    // A container of the shown host may carry the name of another host.
    const own = await (await page.request.get(`/api/v1/hosts/${shown!.id}/containers`)).text()
    const hidden = others.map(({ name }) => name).filter((name) => !own.includes(name))
    expect(hidden.length).toBeGreaterThan(0)
    for (const path of ['/', '/docker', '/network', '/apt', '/alerts', '/scheduled-tasks', '/inventory', '/audit', '/logs', '/security/exposure', `/hosts/${shown!.id}`]) {
      await page.goto(path)
      await page.locator('main').waitFor()
      await page.waitForTimeout(800)
      const text = await page.locator('body').innerText()
      expect.soft(hidden.filter((name) => text.includes(name)), path).toEqual([])
      expect.soft(failures.splice(0).filter((f) => f.startsWith('403')), path).toEqual([])
      expect.soft(errors.splice(0), path).toEqual([])
    }
    await page.goto(`/hosts/${shown!.id}`)
    await page.getByRole('heading', { name: shown!.name }).first().waitFor()
  })
})
