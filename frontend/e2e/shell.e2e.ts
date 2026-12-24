import { describe, expect, inject, it } from 'vitest'
import { withPage } from './helpers'

describe('reading a page never writes', () => {
  it('opens the topology three times without saving its config', async () => {
    await withPage('admin', async ({ page, requests }) => {
      for (let visit = 0; visit < 3; visit++) {
        await page.goto('/network')
        await page.locator('.network-topology-card').waitFor()
        // Longer than the 500 ms save delay, live snapshots included.
        await page.waitForTimeout(1500)
      }
      expect(requests.filter((r) => /^(PUT|POST|PATCH|DELETE) .*network/.test(r))).toEqual([])
    })
  })

  it('keeps edits local when the stored config could not be read', async () => {
    await withPage('admin', async ({ page, requests }) => {
      await page.route('**/api/v1/network/config', (r) => r.fulfill({ status: 500, json: { error: 'boom' } }))
      await page.goto('/network')
      await page.getByText('La configuration enregistrée n\'a pas pu être lue').waitFor()
      await page.getByRole('tab', { name: 'Configuration' }).or(page.locator('.nav-link', { hasText: 'Configuration' })).first().click()
      await page.locator('main input[type="text"]:visible').first().fill('modifié')
      await page.waitForTimeout(1200)
      expect(requests.filter((r) => r.startsWith('PUT '))).toEqual([])
    })
  })
})

describe('public status page', () => {
  it.each(['admin', null] as const)('only calls the public endpoint (session: %s)', async (role) => {
    await withPage(role, async ({ page, requests }) => {
      await page.goto('/status', { waitUntil: 'networkidle' })
      expect(requests).toEqual(['GET /api/public/status'])
    })
  })
})

describe('scroll position', () => {
  it('opens a page at the top and comes back where the previous one was', async () => {
    await withPage('admin', async ({ page }) => {
      const scrollTop = () => page.evaluate(() => Math.round(document.body.scrollTop))
      // Short enough for the few containers of the demo fleet to overflow.
      await page.setViewportSize({ width: 1440, height: 500 })
      await page.goto('/docker')
      await page.locator('main table tbody tr').nth(5).waitFor()
      await page.evaluate(() => { document.body.scrollTop = 300 })
      await page.locator('aside a[href="/apt"]').click()
      await page.locator('main h1, main h2').filter({ hasText: 'APT' }).first().waitFor()
      await expect.poll(scrollTop).toBe(0)
      await page.goBack()
      await expect.poll(scrollTop).toBe(300)
    })
  })
})

describe('server data', () => {
  const reads = (requests: string[]) => requests.splice(0).filter((r) => r === 'GET /api/v1/inventory/targets')

  it('is not asked for again while it is recent', async () => {
    await withPage('admin', async ({ page, requests }) => {
      await page.goto('/inventory')
      await page.locator('[data-test^="target-"]').first().waitFor()
      expect(reads(requests)).toHaveLength(1)
      await page.locator('aside a[href="/docker"]').click()
      await page.waitForURL('**/docker')
      await page.goBack()
      await page.locator('[data-test^="target-"]').first().waitFor()
      expect(reads(requests)).toHaveLength(0)
    })
  })

  it('is forgotten at sign-out', async () => {
    // Its own session: signing out would close the one the other tests share.
    const { username, password } = inject('account')
    await withPage(null, async ({ page, requests }) => {
      const openInventory = async () => {
        await page.fill('input[name="username"]', username)
        await page.fill('input[name="password"]', password)
        await page.click('button[type="submit"]')
        await page.locator('aside a[href="/inventory"]').click()
        await page.locator('[data-test^="target-"]').first().waitFor()
      }
      await page.goto('/login')
      await openInventory()
      expect(reads(requests)).toHaveLength(1)
      await page.locator('.user-menu > .btn').click()
      await page.locator('.dropdown-item.text-danger').click()
      await page.waitForURL('**/login')
      await openInventory()
      expect(reads(requests)).toHaveLength(1)
    })
  })
})
