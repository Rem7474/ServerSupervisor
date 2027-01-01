import { describe, expect, inject, it } from 'vitest'
import type { Page } from 'playwright'
import { navigate, withPage } from './helpers'
import type { Named } from './setup'

const entities = inject('entities')

/** Demo mode has none of these, and opening a real tracker calls its Git provider. */
const samples: Named[] = [{ id: 'sample-a', name: 'Exemple A' }, { id: 'sample-b', name: 'Exemple B' }]

async function stubSamples(page: Page): Promise<void> {
  const sampleIn = (url: string) => samples.find((s) => url.includes(s.id))
  await page.route('**/api/v1/webhooks/git/sample-*', (r) => r.fulfill({ json: { webhook: sampleIn(r.request().url()), executions: [] } }))
  await page.route('**/api/v1/release-trackers/sample-*', (r) => r.fulfill({ json: { tracker: sampleIn(r.request().url()), executions: [] } }))
  await page.route('**/api/v1/release-trackers/sample-*/**', (r) => r.fulfill({ json: [] }))
  await page.route('**/api/v1/npm/proxy-hosts**', (r) => r.fulfill({ json: { proxy_hosts: samples.map((s) => ({ id: s.id, domain_names: [s.name], monitors: [{ domain: s.name }] })) } }))
}

describe('opening another entity of the same type', () => {
  it.each([
    ['host', '/hosts/', entities.hosts],
    ['Proxmox node', '/proxmox/nodes/', entities.nodes],
    ['Proxmox guest', '/proxmox/guests/', entities.guests],
    ['uptime probe', '/monitoring/probes/', entities.probes],
    ['certificate', '/monitoring/ssl/', entities.certificates],
    ['inventory target', '/inventory/', entities.targets],
    ['UPS', '/ups/', entities.ups],
    ['published service', '/monitoring/host/', samples],
    ['Git webhook', '/git-webhooks/', samples],
    ['release tracker', '/release-trackers/', samples],
  ])('shows the %s of the address', async (_type, base, list) => {
    const [first, second] = list
    expect(second, 'the demo data needs two of them').toBeDefined()
    await withPage('admin', async ({ page }) => {
      await stubSamples(page)
      const title = (name: string) => page.locator('main').locator('h1, h2').filter({ hasText: name }).first()
      await page.goto(base + first!.id)
      await title(first!.name).waitFor()
      await navigate(page, base + second!.id)
      await title(second!.name).waitFor()
    })
  })

  it('restarts a service on the Proxmox node that is displayed, once confirmed', async () => {
    const [first, second] = entities.nodes
    await withPage('admin', async ({ page, requests }) => {
      const service = { name: 'pveproxy', desc: 'PVE API Proxy Server', state: 'running', 'active-state': 'active', 'unit-state': 'enabled' }
      await page.route('**/api/v1/proxmox/nodes/*/services', (r) => r.fulfill({ json: [service] }))
      await page.route('**/api/v1/proxmox/nodes/*/services/*/*', (r) => r.fulfill({ json: {} }))
      await page.goto(`/proxmox/nodes/${first!.id}?tab=services`)
      await page.locator('h1', { hasText: first!.name }).waitFor()
      await navigate(page, `/proxmox/nodes/${second!.id}?tab=services`)
      await page.locator('h1', { hasText: second!.name }).waitFor()

      await page.getByRole('button', { name: 'Redémarrer le service' }).click()
      const dialog = page.getByRole('dialog')
      expect(await dialog.innerText()).toContain(`pveproxy sur le nœud ${second!.name}`)
      const actions = () => requests.filter((r) => r.endsWith('/services/pveproxy/restart'))
      expect(actions()).toEqual([])
      await dialog.getByRole('button', { name: 'Confirmer' }).click()
      await expect.poll(actions).toEqual([`POST /api/v1/proxmox/nodes/${second!.id}/services/pveproxy/restart`])
    })
  })
})
