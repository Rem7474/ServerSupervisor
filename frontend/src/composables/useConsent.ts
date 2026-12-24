import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import api from '../api'
import { getApiErrorMessage, isApiAbort } from '../api/client'
import type { OAuthProof } from '../api/claudeAccess'
import type { OAuthConsentRequest } from '../types/generated'
import { getWebAuthnAssertion, isWebAuthnSupported } from '../utils/webauthn'
import { useAbortSignal } from './useAbortSignal'

/** The question asked when Claude requests access to the inventory. */
export function useConsent(requestId: string, leave: (url: string) => void) {
  const { t } = useI18n()
  const signal = useAbortSignal()
  const request = ref<OAuthConsentRequest | null>(null)
  const loading = ref(true)
  const loadError = ref('')
  const error = ref('')
  const code = ref('')
  const busy = ref(false)
  const done = ref(false)

  const canUseKey = computed(() => !!request.value?.mfa.webauthn && isWebAuthnSupported())
  const hasFactor = computed(() => !!request.value?.mfa.totp || !!request.value?.mfa.webauthn)
  const canApprove = computed(() => !!request.value?.allowed && hasFactor.value)

  async function load(): Promise<void> {
    if (!requestId) {
      loadError.value = t('claudeAccess.requestMissing')
      loading.value = false
      return
    }
    try {
      request.value = (await api.getConsentRequest(requestId, signal)).data
    } catch (e: unknown) {
      if (!isApiAbort(e)) loadError.value = getApiErrorMessage(e, t('claudeAccess.requestError'))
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
      error.value = getApiErrorMessage(e, t('claudeAccess.answerError'))
    } finally {
      busy.value = false
    }
  }

  const approve = (proof: OAuthProof) => answer(() => api.approveConsent(requestId, proof))
  const approveWithCode = () => approve({ code: code.value.trim() })
  const approveWithKey = () => answer(async () => {
    const { data } = await api.beginConsentWebAuthn(requestId)
    const credential = await getWebAuthnAssertion(data.options)
    return api.approveConsent(requestId, { session_token: data.session_token, credential })
  })
  const deny = () => answer(() => api.denyConsent(requestId))

  return {
    request, loading, loadError, error, code, busy, done, canUseKey, hasFactor, canApprove,
    load, approveWithCode, approveWithKey, deny,
  }
}
