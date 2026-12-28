import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises, RouterLinkStub } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { setLocale } from '../../../i18n'

const api = vi.hoisted(() => ({ consentRequest: vi.fn(), approve: vi.fn() }))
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
    expect(w.text()).toContain('Inventaire')
    expect(w.get('[data-test=consent-approve]').attributes('disabled')).toBeDefined()
  })

  it('names the Proxmox right and what it opens', async () => {
    const w = await render({ scope: 'proxmox:read' })
    expect(w.get('.form-check-label').text()).toBe('Proxmox')
    expect(w.get('.form-check-description').text()).toBe('Nœuds, stockages, machines virtuelles et leurs sauvegardes.')
  })

  it('gives only the rights left checked, and at least one', async () => {
    api.approve.mockReturnValue(new Promise(() => {}))
    const w = await render({ scope: 'inventory:read alerts:read ups:read offline_access' })
    const boxes = w.findAll('input[type=checkbox]')
    expect(boxes).toHaveLength(3)
    await w.get('input[name=otp]').setValue('123456')
    for (const b of boxes) await b.setValue(false)
    expect(w.get('[data-test=consent-approve]').attributes('disabled')).toBeDefined()
    await boxes[1].setValue(true)
    await w.get('form').trigger('submit')
    expect(api.approve).toHaveBeenCalledExactlyOnceWith('r1', ['alerts:read'], { code: '123456' })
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

  const write = 'inventory:read vulnerabilities:read vulnerabilities:write'
  const boxes = (w: Awaited<ReturnType<typeof render>>) => ({
    read: w.get<HTMLInputElement>('input[value="vulnerabilities:read"]'),
    write: w.get<HTMLInputElement>('input[value="vulnerabilities:write"]'),
  })

  it('leaves a write right unchecked and gives it only once checked', async () => {
    api.approve.mockRejectedValue(new Error('non'))
    const w = await render({ scope: write })
    expect(w.get('h1').text()).toContain('à accéder à ServerSupervisor')
    expect(w.get('[data-test=consent-write]').text()).toContain('pourra modifier')
    expect(boxes(w).read.element.checked).toBe(true)
    expect(boxes(w).write.element.checked).toBe(false)
    expect(w.get('[data-test=consent-limits]').text()).toContain('Aucune action possible sur vos machines')

    await w.get('input[name=otp]').setValue('123456')
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(api.approve).toHaveBeenLastCalledWith('r1', ['inventory:read', 'vulnerabilities:read'], { code: '123456' })
  })

  it('never gives a write right without its read one', async () => {
    const w = await render({ scope: write })
    const { read, write: change } = boxes(w)
    await read.setValue(false)
    await change.setValue(true)
    expect(read.element.checked).toBe(true)
    await read.setValue(false)
    expect(change.element.checked).toBe(false)
  })

  it('asks only to read when no write right is requested', async () => {
    const w = await render()
    expect(w.get('h1').text()).toContain('à lire ServerSupervisor')
    expect(w.find('[data-test=consent-write]').exists()).toBe(false)
    expect(w.get('[data-test=consent-limits]').text()).toContain('Aucune modification possible')
  })

  it('names a right it does not know instead of breaking', async () => {
    const w = await render({ scope: 'inventory:read backups:read backups:write' })
    expect(w.get('[data-test=consent-write]').text()).toContain('backups:write')
    expect(w.text()).not.toContain('mcp.')
  })
})
