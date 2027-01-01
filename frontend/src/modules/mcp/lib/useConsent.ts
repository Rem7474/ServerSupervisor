import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getApiErrorMessage, isApiAbort } from '../../../api/client'
import { useAbortSignal } from '../../../composables/useAbortSignal'
import type { OAuthConsentRequest } from '../../../types/generated'
import { getWebAuthnAssertion, isWebAuthnSupported } from '../../../utils/webauthn'
import { mcpApi, type OAuthProof } from '../api'
import { readScopes } from './scopes'

/** The question asked when an MCP client requests access. */
export function useConsent(requestId: string, leave: (url: string) => void) {
  const { t } = useI18n()
  const signal = useAbortSignal()
  const request = ref<OAuthConsentRequest | null>(null)
  const loading = ref(true)
  const loadError = ref('')
  const error = ref('')
  const code = ref('')
  /** The rights given, among those asked for. */
  const accepted = ref<string[]>([])
  const busy = ref(false)
  const done = ref(false)

  const canUseKey = computed(() => !!request.value?.mfa.webauthn && isWebAuthnSupported())
  const hasFactor = computed(() => !!request.value?.mfa.totp || !!request.value?.mfa.webauthn)
  const canApprove = computed(() => !!request.value?.allowed && hasFactor.value)

  async function load(): Promise<void> {
    if (!requestId) {
      loadError.value = t('mcp.requestMissing')
      loading.value = false
      return
    }
    try {
      request.value = (await mcpApi.consentRequest(requestId, signal)).data
      // What may be changed is left for the account to check.
      accepted.value = readScopes(request.value.scope)
    } catch (e: unknown) {
      if (isApiAbort(e)) return
      // A bare 404 carries no message worth showing: the request is gone.
      const status = (e as { response?: { status?: number } }).response?.status
      loadError.value = status === 404 ? t('mcp.requestExpired') : getApiErrorMessage(e, t('mcp.requestError'))
    } finally {
      loading.value = false
    }
  }

  async function answer(send: () => Promise<{ data: { redirect_to: string } }>): Promise<void> {
    if (busy.value || done.value) return
    busy.value = true
    error.value = ''
    try {
      const { data } = await send()
      done.value = true
      leave(data.redirect_to)
    } catch (e: unknown) {
      code.value = ''
      error.value = getApiErrorMessage(e, t('mcp.answerError'))
    } finally {
      busy.value = false
    }
  }

  const approve = (proof: OAuthProof) => answer(() => mcpApi.approve(requestId, accepted.value, proof))
  const approveWithCode = () => approve({ code: code.value.trim() })
  const approveWithKey = () => answer(async () => {
    const { data } = await mcpApi.beginWebAuthn(requestId)
    const credential = await getWebAuthnAssertion(data.options)
    return mcpApi.approve(requestId, accepted.value, { session_token: data.session_token, credential })
  })
  const deny = () => answer(() => mcpApi.deny(requestId))

  return {
    request, loading, loadError, error, code, accepted, busy, done, canUseKey, hasFactor, canApprove,
    load, approveWithCode, approveWithKey, deny,
  }
}
