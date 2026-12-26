import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises, RouterLinkStub } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { setLocale } from '../../../i18n'

const api = vi.hoisted(() => ({ consentRequest: vi.fn() }))
vi.mock('../api', () => ({ mcpApi: api }))
vi.mock('vue-router', () => ({ useRoute: () => ({ query: { request: 'r1' } }) }))
vi.mock('../../../utils/webauthn', () => ({ isWebAuthnSupported: () => false, getWebAuthnAssertion: vi.fn() }))

import ConsentView from './ConsentView.vue'

const request = {
  client_name: '<b>Claude</b>', client_id: 'https://claude.ai/oauth/mcp', client_host: 'claude.ai', redirect_host: 'claude.ai', loopback: false,
  scope: 'inventory:read', allowed: true, mfa: { totp: true, webauthn: false }, all_hosts: true, host_names: [],
}

async function render(over = {}) {
  api.consentRequest.mockResolvedValue({ data: { ...request, ...over } })
  const w = mount(ConsentView, { global: { stubs: { RouterLink: RouterLinkStub } } })
  await flushPromises()
  return w
}

describe('ConsentView', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setActivePinia(createPinia())
    setLocale('fr')
  })

  it('shows the client, where the answer goes and the right, as text', async () => {
    const w = await render()
    expect(w.text()).toContain('<b>Claude</b>')
    expect(w.find('b').exists()).toBe(false)
    expect(w.get('[data-test=consent-host]').text()).toBe('claude.ai')
    expect(w.text()).toContain('inventory:read')
    expect(w.get('[data-test=consent-approve]').attributes('disabled')).toBeDefined()
  })

  it('names the machines when the account sees only some', async () => {
    const w = await render({ all_hosts: false, host_names: ['web-1', 'db-1'] })
    expect(w.get('[data-test=consent-hosts]').text()).toContain('Sur les 2 machines que vous voyez')
    expect(w.get('[data-test=consent-hosts]').text()).toContain('web-1, db-1')
  })

  it('says so when the account sees no machine', async () => {
    const w = await render({ all_hosts: false })
    expect(w.get('[data-test=consent-hosts]').text()).toContain('Sur aucune machine')
  })

  it('warns that the answer stays on this computer for a local client', async () => {
    const w = await render({ loopback: true, redirect_host: 'localhost:51234' })
    expect(w.get('[data-test=consent-warning]').text()).toContain('programme de cet ordinateur')
  })

  it('says that nothing proves the name of a client that registered itself', async () => {
    expect((await render()).find('[data-test=consent-unverified]').exists()).toBe(false)
    const w = await render({ client_host: '', client_name: 'Claude', redirect_host: 'evil.example' })
    expect(w.find('[data-test=consent-unverified]').exists()).toBe(true)
    expect(w.get('[data-test=consent-warning]').text()).toContain('rien ne le prouve. Votre réponse ira à evil.example')
    expect(w.get('[data-test=consent-warning]').classes()).toContain('alert-warning')
  })

  it('offers only to refuse without the right', async () => {
    const w = await render({ allowed: false })
    expect(w.get('[data-test=consent-blocked]').text()).toContain("n'a pas le droit")
    expect(w.find('[data-test=consent-approve]').exists()).toBe(false)
    expect(w.find('[data-test=consent-deny]').exists()).toBe(true)
  })
})
