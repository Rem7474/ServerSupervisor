import { describe, it, expect, vi, beforeEach } from 'vitest'
import { defineComponent } from 'vue'
import { mount, flushPromises } from '@vue/test-utils'
import { setLocale } from '../i18n'

const api = vi.hoisted(() => ({
  getConsentRequest: vi.fn(),
  beginConsentWebAuthn: vi.fn(),
  approveConsent: vi.fn(),
  denyConsent: vi.fn(),
}))
const webauthn = vi.hoisted(() => ({ getWebAuthnAssertion: vi.fn(), isWebAuthnSupported: vi.fn(() => true) }))
vi.mock('../api', () => ({ default: api }))
vi.mock('../utils/webauthn', () => webauthn)

import { useConsent } from './useConsent'

const request = { client_name: 'Claude', allowed: true, mfa: { totp: true, webauthn: true } }
const back = 'https://claude.ai/api/mcp/auth_callback?code=x'

function setup(id = 'r1') {
  const leave = vi.fn()
  let consent!: ReturnType<typeof useConsent>
  mount(defineComponent({ setup() { consent = useConsent(id, leave); return () => null } }))
  return { consent, leave }
}

describe('useConsent', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    webauthn.isWebAuthnSupported.mockReturnValue(true)
    setLocale('fr')
    api.getConsentRequest.mockResolvedValue({ data: request })
  })

  it('does not call the server for a link without a request', async () => {
    const { consent } = setup('')
    await consent.load()
    expect(api.getConsentRequest).not.toHaveBeenCalled()
    expect(consent.loadError.value).toContain('recommencez depuis Claude')
  })

  it.each([
    ['the right', { allowed: false, mfa: { totp: true, webauthn: false } }],
    ['a second factor', { allowed: true, mfa: { totp: false, webauthn: false } }],
  ])('cannot be approved without %s', async (_, over) => {
    api.getConsentRequest.mockResolvedValue({ data: { ...request, ...over } })
    const { consent } = setup()
    await consent.load()
    expect(consent.canApprove.value).toBe(false)
  })

  it('leaves once with the address the server gives', async () => {
    api.approveConsent.mockResolvedValue({ data: { redirect_to: back } })
    const { consent, leave } = setup()
    await consent.load()
    consent.code.value = ' 123456 '
    await Promise.all([consent.approveWithCode(), consent.approveWithCode()])
    await consent.deny()
    expect(api.approveConsent).toHaveBeenCalledExactlyOnceWith('r1', { code: '123456' })
    expect(api.denyConsent).not.toHaveBeenCalled()
    expect(leave).toHaveBeenCalledExactlyOnceWith(back)
  })

  it('stays on the page and clears the code when it is wrong', async () => {
    api.approveConsent.mockRejectedValue(new Error('Code refusé'))
    const { consent, leave } = setup()
    await consent.load()
    consent.code.value = '000000'
    await consent.approveWithCode()
    expect(leave).not.toHaveBeenCalled()
    expect(consent.error.value).toBe('Code refusé')
    expect(consent.code.value).toBe('')
    expect(consent.busy.value).toBe(false)
  })

  it('answers with the security key and its session', async () => {
    api.beginConsentWebAuthn.mockResolvedValue({ data: { options: { o: 1 }, session_token: 's' } })
    webauthn.getWebAuthnAssertion.mockResolvedValue({ id: 'k' })
    api.approveConsent.mockResolvedValue({ data: { redirect_to: back } })
    const { consent, leave } = setup()
    await consent.load()
    await consent.approveWithKey()
    await flushPromises()
    expect(webauthn.getWebAuthnAssertion).toHaveBeenCalledWith({ o: 1 })
    expect(api.approveConsent).toHaveBeenCalledWith('r1', { session_token: 's', credential: { id: 'k' } })
    expect(leave).toHaveBeenCalledWith(back)
  })

  it('refusing goes back to the client too', async () => {
    api.denyConsent.mockResolvedValue({ data: { redirect_to: 'https://claude.ai/x?error=access_denied' } })
    const { consent, leave } = setup()
    await consent.load()
    await consent.deny()
    expect(leave).toHaveBeenCalledWith('https://claude.ai/x?error=access_denied')
  })
})
