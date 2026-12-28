import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'
import { ref, defineComponent } from 'vue'
import { mount, flushPromises } from '@vue/test-utils'

const mockPush = vi.fn()
const mockQuery = ref<Record<string, string>>({})

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: mockPush }),
  useRoute: () => ({ query: mockQuery.value }),
}))

const mockGetOIDCStatus = vi.fn()
const mockLogin = vi.fn()
const mockBeginWebAuthnLogin = vi.fn()
const mockFinishWebAuthnLogin = vi.fn()
const mockBeginDiscoverableWebAuthnLogin = vi.fn()
const mockFinishDiscoverableWebAuthnLogin = vi.fn()

vi.mock('../api', () => ({
  default: {
    getOIDCStatus: () => mockGetOIDCStatus(),
    login: (...args: unknown[]) => mockLogin(...args),
    beginWebAuthnLogin: (...args: unknown[]) => mockBeginWebAuthnLogin(...args),
    finishWebAuthnLogin: (...args: unknown[]) => mockFinishWebAuthnLogin(...args),
    beginDiscoverableWebAuthnLogin: () => mockBeginDiscoverableWebAuthnLogin(),
    finishDiscoverableWebAuthnLogin: (...args: unknown[]) => mockFinishDiscoverableWebAuthnLogin(...args),
  },
}))

const passkeys = vi.hoisted(() => ({ supported: false, assertion: vi.fn() }))
vi.mock('../utils/webauthn', () => ({
  isWebAuthnSupported: () => passkeys.supported,
  isConditionalMediationAvailable: () => Promise.resolve(passkeys.supported),
  getWebAuthnAssertion: (...args: unknown[]) => passkeys.assertion(...args),
}))

import { useLogin } from './useLogin'
import { setLocale } from '../i18n'

function withSetup<T>(composable: () => T) {
  let result!: T
  const wrapper = mount(
    defineComponent({
      setup() {
        result = composable()
        return () => null
      },
    }),
  )
  return { result, wrapper }
}

describe('composables/useLogin', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    mockPush.mockReset()
    mockQuery.value = {}
    mockGetOIDCStatus.mockReset()
    mockLogin.mockReset()
  })

  it('initializes default state and loads OIDC status on mount', async () => {
    mockGetOIDCStatus.mockResolvedValueOnce({
      data: { enabled: true, display_name: 'Keycloak SSO', allow_local_login: true },
    })

    const { result: login } = withSetup(() => useLogin())
    expect(login.username.value).toBe('')
    expect(login.password.value).toBe('')
    expect(login.needsMFA.value).toBe(false)

    await flushPromises()

    expect(login.oidcStatus.value?.enabled).toBe(true)
    expect(login.oidcStatus.value?.display_name).toBe('Keycloak SSO')
  })

  it('parses error query params on mount', async () => {
    mockQuery.value = { error: 'sso_failed', error_description: 'Access denied' }
    mockGetOIDCStatus.mockRejectedValueOnce(new Error('Network error'))

    const { result: login } = withSetup(() => useLogin())
    await flushPromises()

    expect(login.error.value).toBe('sso_failed: Access denied')
  })

  it('handles standard successful login', async () => {
    mockGetOIDCStatus.mockResolvedValueOnce({ data: { enabled: false } })
    mockLogin.mockResolvedValueOnce({
      data: { role: 'admin', username: 'admin' },
    })

    const { result: login } = withSetup(() => useLogin())
    login.username.value = 'admin'
    login.password.value = 'secret123'

    await login.handleLogin()

    expect(mockPush).toHaveBeenCalledWith('/')
    expect(login.error.value).toBe('')
  })

  it('returns to the consent page that asked to sign in', async () => {
    mockGetOIDCStatus.mockResolvedValue({ data: { enabled: false } })
    mockQuery.value = { redirect: '/oauth/consent?request=abc' }
    mockLogin.mockResolvedValue({ data: { user: { username: 'remy', role: 'admin' }, role: 'admin' } })
    const { result: login } = withSetup(() => useLogin())
    login.username.value = 'remy'
    login.password.value = 'x'
    await login.handleLogin()
    expect(mockPush).toHaveBeenCalledWith('/oauth/consent?request=abc')
  })

  it('handles MFA requirement response', async () => {
    mockGetOIDCStatus.mockResolvedValueOnce({ data: { enabled: false } })
    mockLogin.mockResolvedValueOnce({
      data: { require_mfa: true, mfa_methods: { totp: true, webauthn: false } },
    })

    const { result: login } = withSetup(() => useLogin())
    login.username.value = 'admin'
    login.password.value = 'secret123'

    await login.handleLogin()

    expect(login.needsMFA.value).toBe(true)
    expect(login.mfaMethods.value?.totp).toBe(true)
  })

  it('handles login failure and surfaces error message', async () => {
    mockGetOIDCStatus.mockResolvedValueOnce({ data: { enabled: false } })
    mockLogin.mockRejectedValueOnce({
      response: { data: { error: 'Identifiants invalides' } },
    })

    const { result: login } = withSetup(() => useLogin())
    login.username.value = 'admin'
    login.password.value = 'badpass'

    await login.handleLogin()

    expect(login.error.value).toBe('Identifiants invalides')
  })

  it('redirects to /account when must_change_password is true', async () => {
    mockGetOIDCStatus.mockResolvedValueOnce({ data: { enabled: false } })
    mockLogin.mockResolvedValueOnce({
      data: { role: 'admin', username: 'admin', must_change_password: true },
    })

    const { result: login } = withSetup(() => useLogin())
    login.username.value = 'admin'
    login.password.value = 'secret123'

    await login.handleLogin()

    expect(mockPush).toHaveBeenCalledWith('/account')
  })

  it('triggers loginWithOIDC with redirect parameter', async () => {
    mockQuery.value = { redirect: '/hosts/h1' }
    mockGetOIDCStatus.mockResolvedValueOnce({ data: { enabled: true } })

    const { result: login } = withSetup(() => useLogin())
    await flushPromises()

    const mockLocation = { href: '' }
    vi.stubGlobal('location', mockLocation)

    login.loginWithOIDC()
    expect(mockLocation.href).toBe('/api/auth/oidc/login?return_to=%2Fhosts%2Fh1')

    vi.unstubAllGlobals()
  })
})

describe('composables/useLogin with passkeys', () => {
  type Pick = { resolve: (credential: unknown) => void; signal: AbortSignal }
  let picks: Pick[]
  const refused = { isAxiosError: true, response: { status: 401, data: { error: 'security key verification failed' } } }
  const signedIn = { data: { role: 'admin', username: 'admin' } }

  beforeEach(() => {
    setLocale('fr')
    setActivePinia(createPinia())
    vi.clearAllMocks()
    mockPush.mockReset().mockResolvedValue(undefined)
    mockQuery.value = {}
    passkeys.supported = true
    picks = []
    let challenge = 0
    mockGetOIDCStatus.mockReset().mockResolvedValue({ data: { enabled: false } })
    mockLogin.mockReset()
    mockFinishDiscoverableWebAuthnLogin.mockReset()
    mockFinishWebAuthnLogin.mockReset()
    mockBeginWebAuthnLogin.mockReset().mockResolvedValue({ data: { options: {}, session_token: 'mfa' } })
    mockBeginDiscoverableWebAuthnLogin.mockReset().mockImplementation(() =>
      Promise.resolve({ data: { options: {}, session_token: `s${++challenge}` } }))
    // Like the browser: pending until the person picks a passkey or it is aborted.
    passkeys.assertion.mockReset().mockImplementation((_options: unknown, { signal }: { signal: AbortSignal }) =>
      new Promise((resolve, reject) => {
        picks.push({ resolve, signal })
        signal.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')))
      }))
  })

  afterEach(() => {
    passkeys.supported = false
    vi.useRealTimers()
  })

  it('shows progress from the pick until the next page is open', async () => {
    let answer: (value: unknown) => void = () => {}
    let open: () => void = () => {}
    mockFinishDiscoverableWebAuthnLogin.mockReturnValue(new Promise((resolve) => { answer = resolve }))
    mockPush.mockReturnValue(new Promise<void>((resolve) => { open = resolve }))
    const { result: login } = withSetup(() => useLogin())
    await flushPromises()
    expect(login.loading.value).toBe(false)

    picks[0]!.resolve({ id: 'k' })
    await flushPromises()
    expect(login.loading.value).toBe(true)

    answer(signedIn)
    await flushPromises()
    expect(mockPush).toHaveBeenCalledWith('/')
    expect(login.loading.value).toBe(true)

    open()
    await flushPromises()
    expect(login.loading.value).toBe(false)
  })

  it('says that a passkey was refused and lets it be picked again', async () => {
    mockFinishDiscoverableWebAuthnLogin.mockRejectedValueOnce(refused).mockResolvedValueOnce(signedIn)
    const { result: login } = withSetup(() => useLogin())
    await flushPromises()

    picks[0]!.resolve({ id: 'k' })
    await flushPromises()
    expect(login.error.value).toContain("clé d'accès n'a pas abouti")
    expect(login.loading.value).toBe(false)

    picks[1]!.resolve({ id: 'k' })
    await flushPromises()
    expect(mockFinishDiscoverableWebAuthnLogin).toHaveBeenLastCalledWith('s2', { id: 'k' })
    expect(mockPush).toHaveBeenCalledWith('/')
  })

  it('replaces the challenge before the server forgets it', async () => {
    vi.useFakeTimers()
    const { wrapper } = withSetup(() => useLogin())
    await vi.advanceTimersByTimeAsync(0)
    await vi.advanceTimersByTimeAsync(4 * 60 * 1000)
    expect(picks).toHaveLength(2)
    expect(picks[0]!.signal.aborted).toBe(true)
    expect(picks[1]!.signal.aborted).toBe(false)

    wrapper.unmount()
    await vi.advanceTimersByTimeAsync(10 * 60 * 1000)
    expect(picks).toHaveLength(2)
    expect(picks[1]!.signal.aborted).toBe(true)
  })

  it('stays silent when no passkey was picked', async () => {
    passkeys.assertion.mockRejectedValue(new DOMException('dismissed', 'NotAllowedError'))
    const { result: login } = withSetup(() => useLogin())
    await flushPromises()
    expect(login.error.value).toBe('')
    expect(passkeys.assertion).toHaveBeenCalledTimes(1)
  })

  it('does not ask for a passkey when the form was submitted first', async () => {
    let status: (value: unknown) => void = () => {}
    mockGetOIDCStatus.mockReturnValue(new Promise((resolve) => { status = resolve }))
    mockLogin.mockReturnValue(new Promise(() => {}))
    const { result: login } = withSetup(() => useLogin())
    void login.handleLogin()
    status({ data: { enabled: false } })
    await flushPromises()
    expect(passkeys.assertion).not.toHaveBeenCalled()
  })

  it('offers passkeys again after a wrong password', async () => {
    mockLogin.mockRejectedValueOnce(refused)
    const { result: login } = withSetup(() => useLogin())
    await flushPromises()
    await login.handleLogin()
    await flushPromises()
    expect(picks).toHaveLength(2)
    expect(login.error.value).toBe('Identifiant ou mot de passe incorrect.')
  })

  it('asks for the key at once when it is the only second factor', async () => {
    mockLogin.mockResolvedValue({ data: { require_mfa: true, mfa_methods: { totp: false, webauthn: true } } })
    const { result: login } = withSetup(() => useLogin())
    await flushPromises()
    passkeys.assertion.mockRejectedValueOnce(new DOMException('The operation timed out', 'NotAllowedError'))
    await login.handleLogin()
    await flushPromises()
    expect(login.error.value).toBe('Échec de la vérification de la clé de sécurité')

    passkeys.assertion.mockResolvedValueOnce({ id: 'k' })
    mockFinishWebAuthnLogin.mockResolvedValueOnce(signedIn)
    await login.loginWithWebAuthn()
    expect(mockPush).toHaveBeenCalledWith('/')
  })

  it('leaves the choice when a code is accepted too', async () => {
    mockLogin.mockResolvedValue({ data: { require_mfa: true, mfa_methods: { totp: true, webauthn: true } } })
    const { result: login } = withSetup(() => useLogin())
    await flushPromises()
    await login.handleLogin()
    await flushPromises()
    expect(mockBeginWebAuthnLogin).not.toHaveBeenCalled()
  })

  it('does not blame the credentials when the next page fails to load', async () => {
    mockLogin.mockResolvedValue(signedIn)
    mockPush.mockRejectedValueOnce(new Error('chunk'))
    const { result: login } = withSetup(() => useLogin())
    await login.handleLogin()
    expect(login.error.value).toContain('Vous êtes connecté')
  })
})
