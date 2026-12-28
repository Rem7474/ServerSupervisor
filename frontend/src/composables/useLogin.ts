import { onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter, useRoute } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import api from '../api'
import { getApiErrorMessage } from '../api/client'
import type { MFAMethods } from '../types/webauthn'
import type { OIDCStatusResponse } from '../types/generated'
import { safeReturnPath } from '../utils/loginReturn'
import { getWebAuthnAssertion, isConditionalMediationAvailable, isWebAuthnSupported } from '../utils/webauthn'

// The server forgets a sign-in challenge after 5 minutes (webauthnSessionTTL):
// one offered by a page left open is replaced before that.
const PASSKEY_CHALLENGE_REFRESH_MS = 4 * 60 * 1000

function isRefused(e: unknown): boolean {
  return (e as { response?: { status?: number } } | null)?.response?.status === 401
}

// Deliberately does not own the username/TOTP template refs or their focus
// management: those are DOM/template concerns specific to LoginView's own
// markup, not API/business logic — the view keeps them and just reacts to
// needsMFA from here.
export function useLogin() {
  const router = useRouter()
  const route = useRoute()
  const { t } = useI18n()
  const auth = useAuthStore()

  const username = ref('')
  const password = ref('')
  const error = ref('')
  const loading = ref(false)
  const needsMFA = ref(false)
  const totpCode = ref('')
  const oidcStatus = ref<OIDCStatusResponse | null>(null)
  const oidcLoading = ref(false)
  // Increments whenever the TOTP field should regain focus (prompt just
  // appeared, or a submitted code was rejected) — the view watches this and
  // owns the actual DOM focus() call on its own template ref.
  const totpFocusRequest = ref(0)

  // Which second factors this account has registered — set once the server's
  // require_mfa response tells us, so the view can offer a passkey button
  // only when one is actually usable (and only in a WebAuthn-capable browser).
  const mfaMethods = ref<MFAMethods | null>(null)
  const webauthnAvailable = isWebAuthnSupported()
  const webauthnLoading = ref(false)

  // eslint-disable-next-line @typescript-eslint/no-explicit-any -- matches the pre-existing loose typing of the login response (see api/auth.ts's login()).
  async function completeLogin(data: any): Promise<void> {
    if (!data?.role) {
      error.value = t('auth.invalidLoginResponse')
      return
    }
    auth.setAuth(data, username.value)
    const target = data.must_change_password ? '/account' : (safeReturnPath(route.query.redirect) ?? '/')
    try {
      // Awaited so the form keeps showing progress while the account's rights
      // and the next page load.
      await router.push(target)
    } catch {
      // The credentials were accepted: never report this as a refused sign-in.
      error.value = t('auth.pageLoadFailed')
    }
  }

  // What the browser and the server say about a refused sign-in is in English and
  // terse; other failures (too many attempts, server down) keep their message.
  function signInErrorMessage(e: unknown, fallback: string): string {
    return e instanceof DOMException || isRefused(e) ? fallback : getApiErrorMessage(e, fallback)
  }

  async function handleLogin(): Promise<void> {
    // The classic form is now committed to — free up the still-pending
    // conditional get() from startConditionalWebAuthn (a browsing context
    // allows only one navigator.credentials.get() in flight at a time; left
    // unaborted, a later loginWithWebAuthn() call below would fail with
    // "a request is already pending").
    abortConditionalWebAuthn()
    loading.value = true
    error.value = ''
    let rearm = false
    try {
      const { data } = await api.login(username.value, password.value, needsMFA.value ? totpCode.value : '')

      if (data?.require_mfa) {
        needsMFA.value = true
        mfaMethods.value = data.mfa_methods || null
        totpCode.value = ''
        totpFocusRequest.value++
        // The key is the only way on: ask for it without another click.
        if (webauthnAvailable && mfaMethods.value?.webauthn && !mfaMethods.value.totp) void loginWithWebAuthn()
        return
      }

      await completeLogin(data)
    } catch (e: unknown) {
      if (needsMFA.value) {
        totpCode.value = ''
        totpFocusRequest.value++
        error.value = signInErrorMessage(e, t('auth.invalidOrExpiredCode'))
      } else {
        error.value = signInErrorMessage(e, isRefused(e) ? t('auth.invalidCredentials') : t('auth.loginError'))
        rearm = true
      }
    } finally {
      loading.value = false
    }
    if (rearm) void startConditionalWebAuthn()
  }

  // Alternative to submitting a TOTP code: verifies the account's registered
  // passkey/security key instead. Re-sends username+password because the
  // require_mfa step never issued a session — the server re-checks them
  // itself (see BeginWebAuthnLogin's doc comment).
  async function loginWithWebAuthn(): Promise<void> {
    // Defensive: same conflict as in handleLogin, in case this is ever
    // reached without it having run first.
    abortConditionalWebAuthn()
    webauthnLoading.value = true
    error.value = ''
    try {
      const begin = await api.beginWebAuthnLogin(username.value, password.value)
      const credential = await getWebAuthnAssertion(begin.data.options)
      const { data } = await api.finishWebAuthnLogin(username.value, begin.data.session_token, credential)
      await completeLogin(data)
    } catch (e: unknown) {
      error.value = signInErrorMessage(e, t('auth.securityKeyVerificationFailed'))
    } finally {
      webauthnLoading.value = false
    }
  }

  // Usernameless "conditional UI" passkey login: fires as soon as the page
  // mounts, before the user has typed anything. navigator.credentials.get()
  // with mediation "conditional" doesn't pop a modal — it just makes the
  // browser offer a matching passkey as an autofill suggestion on the
  // username field (see LoginView's autocomplete="username webauthn"); the
  // returned promise only settles once the user actually picks one (or
  // aborts it, e.g. by navigating away). One-step login: no separate
  // username/password/MFA round trip if they do.
  let conditionalAbort: AbortController | null = null
  let conditionalRefresh: ReturnType<typeof setTimeout> | undefined
  let left = false

  function abortConditionalWebAuthn(): void {
    clearTimeout(conditionalRefresh)
    conditionalAbort?.abort()
    conditionalAbort = null
  }

  async function startConditionalWebAuthn(): Promise<void> {
    abortConditionalWebAuthn()
    // The form may have been submitted, or the page left, while OIDC status loaded.
    if (!webauthnAvailable || left || loading.value || needsMFA.value) return
    const controller = new AbortController()
    conditionalAbort = controller
    if (!(await isConditionalMediationAvailable()) || controller.signal.aborted) return
    conditionalRefresh = setTimeout(() => void startConditionalWebAuthn(), PASSKEY_CHALLENGE_REFRESH_MS)

    let sessionToken: string
    let credential: Record<string, unknown>
    try {
      const begin = await api.beginDiscoverableWebAuthnLogin()
      sessionToken = begin.data.session_token
      credential = await getWebAuthnAssertion(begin.data.options, {
        mediation: 'conditional',
        signal: controller.signal,
      })
    } catch {
      // Aborted, dismissed or unavailable: nobody picked a passkey, and the
      // username/password form is still fully usable.
      return
    }
    // An extension may answer a request that was aborted.
    if (controller.signal.aborted) return

    // A passkey was picked: from here on the person is waiting for an answer.
    clearTimeout(conditionalRefresh)
    loading.value = true
    error.value = ''
    let refused = false
    try {
      const { data } = await api.finishDiscoverableWebAuthnLogin(sessionToken, credential)
      await completeLogin(data)
    } catch (e: unknown) {
      error.value = signInErrorMessage(e, t('auth.passkeyLoginFailed'))
      refused = true
    } finally {
      loading.value = false
    }
    // A challenge is used once: offer a new one so the passkey can be picked again.
    if (refused) void startConditionalWebAuthn()
  }

  function loginWithOIDC(): void {
    abortConditionalWebAuthn()
    const redirect = route.query.redirect ? `?return_to=${encodeURIComponent(String(route.query.redirect))}` : ''
    window.location.href = `/api/auth/oidc/login${redirect}`
  }

  onMounted(async () => {
    if (route.query.error) {
      const errParam = String(route.query.error)
      const errDesc = route.query.error_description ? `: ${String(route.query.error_description)}` : ''
      error.value = `${errParam}${errDesc}`
    }

    try {
      const { data } = await api.getOIDCStatus()
      oidcStatus.value = data
    } catch {
      // Ignored if OIDC status endpoint is unreachable
    }

    void startConditionalWebAuthn()
  })

  onUnmounted(() => {
    left = true
    abortConditionalWebAuthn()
  })

  return {
    username,
    password,
    error,
    loading,
    needsMFA,
    totpCode,
    totpFocusRequest,
    mfaMethods,
    webauthnAvailable,
    webauthnLoading,
    oidcStatus,
    oidcLoading,
    handleLogin,
    loginWithWebAuthn,
    loginWithOIDC,
  }
}
