import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises, RouterLinkStub } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { setLocale } from '../../../i18n'

const api = vi.hoisted(() => ({ access: vi.fn(), setRights: vi.fn(), beginRightsWebAuthn: vi.fn() }))
const webauthn = vi.hoisted(() => ({ getWebAuthnAssertion: vi.fn(), isWebAuthnSupported: vi.fn(() => true) }))
vi.mock('../api', () => ({ mcpApi: api }))
vi.mock('../../../utils/webauthn', () => webauthn)

import { signIn } from '../../../shared/auth/testing'
import { queryClient } from '../../../shared/data/queryClient'
import { useAuthStore } from '../../../stores/auth'
import MCPAccessCard from './MCPAccessCard.vue'

const all = ['inventory:read', 'alerts:read', 'vulnerabilities:read', 'vulnerabilities:write']
const grant = (over = {}) => ({
  id: 'g1', client_name: 'Claude', username: useAuthStore().username, redirect_host: 'claude.ai',
  scope: 'inventory:read offline_access', choices: all, last_used_at: null, last_used_ip: '',
  idle_expires_at: '2030-01-01T00:00:00Z', expires_at: '2030-01-01T00:00:00Z', ...over,
})
const access = { enabled: true, connector_url: 'https://ss.example.org/mcp', can_authorize: true, has_mfa: true, mfa: { totp: true, webauthn: false } }
const answer = (grants: object[], over = {}) => api.access.mockResolvedValue({ data: { ...access, ...over, grants } })
const refusal = (status: number, message: string) => Object.assign(new Error(message), { response: { status } })

async function open(over = {}, accessOver = {}) {
  answer([grant(over)], accessOver)
  const w = mount(MCPAccessCard, { global: { stubs: { RouterLink: RouterLinkStub } } })
  await flushPromises()
  await w.get('[data-test=edit-rights]').trigger('click')
  return w
}
type Card = Awaited<ReturnType<typeof open>>
const box = (w: Card, scope: string) => w.get<HTMLInputElement>(`input[value="${scope}"]`)
const save = (w: Card) => w.get<HTMLButtonElement>('[data-test=rights-save]')
const submit = async (w: Card) => {
  await w.get('[role=dialog] form').trigger('submit')
  await flushPromises()
}

describe('GrantRightsDialog', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    webauthn.isWebAuthnSupported.mockReturnValue(true)
    queryClient.clear()
    setActivePinia(createPinia())
    signIn('admin')
    setLocale('fr')
  })

  it('starts from the rights held and saves nothing until one changes', async () => {
    const w = await open()
    expect(all.map((s) => box(w, s).element.checked)).toEqual([true, false, false, false])
    expect(save(w).element.disabled).toBe(true)
    expect(w.find('[data-test=rights-factor]').exists()).toBe(false)
    await submit(w)
    expect(api.setRights).not.toHaveBeenCalled()
  })

  it('removes without a second factor and says when it applies', async () => {
    api.setRights.mockResolvedValue({})
    const w = await open({ scope: 'inventory:read alerts:read offline_access' })
    await box(w, 'alerts:read').setValue(false)
    expect(w.find('[data-test=rights-factor]').exists()).toBe(false)
    await submit(w)
    expect(api.setRights).toHaveBeenCalledExactlyOnceWith('g1', ['inventory:read'], 'inventory:read alerts:read offline_access', undefined)
    expect(w.find('[role=dialog]').exists()).toBe(false)
    expect(w.get('[role=status]').text()).toContain("s'appliquent dès maintenant")
    // The list is read again.
    expect(api.access).toHaveBeenCalledTimes(2)
  })

  it('keeps one right at least', async () => {
    const w = await open()
    await box(w, 'inventory:read').setValue(false)
    expect(w.get('[data-test=rights-empty]').text()).toContain("coupez l'accès")
    expect(save(w).element.disabled).toBe(true)
  })

  it('asks for the code only when a right is added, and keeps the dialog on a wrong one', async () => {
    api.setRights.mockRejectedValueOnce(refusal(400, 'Code refusé')).mockResolvedValue({})
    const w = await open()
    await box(w, 'vulnerabilities:write').setValue(true)
    // What may be changed may be read.
    expect(box(w, 'vulnerabilities:read').element.checked).toBe(true)
    expect(save(w).element.disabled).toBe(true)
    await w.get('input[name=otp]').setValue(' 000000 ')
    await submit(w)
    expect(api.setRights).toHaveBeenLastCalledWith('g1', ['inventory:read', 'vulnerabilities:write', 'vulnerabilities:read'], 'inventory:read offline_access', { code: '000000' })
    expect(w.get('[role=dialog] [role=alert]').text()).toBe('Code refusé')
    expect(w.get<HTMLInputElement>('input[name=otp]').element.value).toBe('')
    await w.get('input[name=otp]').setValue('123456')
    await submit(w)
    expect(w.find('[role=dialog]').exists()).toBe(false)
  })

  it('adds with a security key when it is the only factor', async () => {
    api.beginRightsWebAuthn.mockResolvedValue({ data: { options: { o: 1 }, session_token: 's' } })
    webauthn.getWebAuthnAssertion.mockResolvedValue({ id: 'k' })
    api.setRights.mockResolvedValue({})
    const w = await open({}, { mfa: { totp: false, webauthn: true } })
    await box(w, 'alerts:read').setValue(true)
    expect(w.find('input[name=otp]').exists()).toBe(false)
    expect(w.find('[data-test=rights-save]').exists()).toBe(false)
    await w.get('[data-test=rights-key]').trigger('click')
    await flushPromises()
    expect(api.beginRightsWebAuthn).toHaveBeenCalledExactlyOnceWith('g1')
    expect(api.setRights).toHaveBeenCalledExactlyOnceWith('g1', ['inventory:read', 'alerts:read'], 'inventory:read offline_access', { session_token: 's', credential: { id: 'k' } })
  })

  it('says to turn on a second factor rather than asking for one', async () => {
    const w = await open({}, { mfa: { totp: false, webauthn: false } })
    await box(w, 'alerts:read').setValue(true)
    expect(w.get('[data-test=rights-factor]').text()).toContain("Activez d'abord la double authentification")
    expect(w.find('input[name=otp]').exists()).toBe(false)
    expect(w.find('[data-test=rights-key]').exists()).toBe(false)
  })

  it("offers only the current rights on another account's access", async () => {
    const w = await open({ username: 'ana', scope: 'inventory:read alerts:read', choices: ['inventory:read', 'alerts:read'] })
    expect(w.get('[data-test=rights-remove-only]').text()).toContain('Seul le compte ana peut ajouter un droit')
    expect(w.findAll('[role=dialog] input[type=checkbox]')).toHaveLength(2)
  })

  it('reloads the rights when they changed meanwhile', async () => {
    api.setRights.mockRejectedValueOnce(refusal(409, 'Les droits ont changé')).mockResolvedValue({})
    const w = await open({ scope: 'inventory:read alerts:read' })
    await box(w, 'alerts:read').setValue(false)
    answer([grant({ scope: 'alerts:read' })])
    await submit(w)
    expect(w.get('[role=dialog] [role=alert]').text()).toBe('Les droits ont changé')
    expect([box(w, 'inventory:read').element.checked, box(w, 'alerts:read').element.checked]).toEqual([false, true])
    // The next attempt is made against what is shown.
    await box(w, 'inventory:read').setValue(true)
    await w.get('input[name=otp]').setValue('123456')
    await submit(w)
    expect(api.setRights).toHaveBeenLastCalledWith('g1', ['alerts:read', 'inventory:read'], 'alerts:read', { code: '123456' })
  })

  it('closes when the access has ended', async () => {
    api.setRights.mockRejectedValue(refusal(404, "cet accès n'existe plus"))
    const w = await open({ scope: 'inventory:read alerts:read' })
    await box(w, 'alerts:read').setValue(false)
    answer([])
    await submit(w)
    expect(w.find('[role=dialog]').exists()).toBe(false)
    expect(w.get('[role=alert]').text()).toBe("cet accès n'existe plus")
  })

  it('forgets an abandoned change', async () => {
    const w = await open()
    await box(w, 'alerts:read').setValue(true)
    await w.get('[role=dialog] .btn-close').trigger('click')
    expect(w.find('[role=dialog]').exists()).toBe(false)
    await w.get('[data-test=edit-rights]').trigger('click')
    expect(box(w, 'alerts:read').element.checked).toBe(false)
    expect(api.setRights).not.toHaveBeenCalled()
  })

  it('cannot be closed or sent twice while saving', async () => {
    let done!: () => void
    api.setRights.mockReturnValue(new Promise<void>((resolve) => { done = resolve }))
    const w = await open({ scope: 'inventory:read alerts:read' })
    await box(w, 'alerts:read').setValue(false)
    await submit(w)
    await submit(w)
    await w.get('[role=dialog] .btn-close').trigger('click')
    expect(w.find('[role=dialog]').exists()).toBe(true)
    expect(api.setRights).toHaveBeenCalledTimes(1)
    done()
    await flushPromises()
    expect(w.find('[role=dialog]').exists()).toBe(false)
  })
})
