import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getApiErrorMessage } from '../../../api/client'
import { useAuthStore } from '../../../stores/auth'
import type { OAuthGrant } from '../../../types/generated'
import { getWebAuthnAssertion, isWebAuthnSupported } from '../../../utils/webauthn'
import { mcpApi, type OAuthProof } from '../api'
import { useAccess, useSetRights } from '../queries'

export interface GrantRightsEvents {
  close: () => void
  saved: (grant: OAuthGrant) => void
  /** The access ended while it was being changed. */
  gone: (message: string) => void
}

/** The change of the rights of one access, against the rights that are shown. */
export function useGrantRights(opened: () => OAuthGrant | null, events: GrantRightsEvents) {
  const { t } = useI18n()
  const auth = useAuthStore()
  const access = useAccess()
  const change = useSetRights()

  /** The access as shown: a read in the background must not change it under the boxes. */
  const grant = ref<OAuthGrant | null>(null)
  const accepted = ref<string[]>([])
  const code = ref('')
  const error = ref('')
  const busy = ref(false)

  function show(next: OAuthGrant | null): void {
    grant.value = next
    const held = next?.scope.split(' ') ?? []
    accepted.value = (next?.choices ?? []).filter((s) => held.includes(s))
    code.value = ''
  }
  watch(opened, (next) => {
    error.value = ''
    show(next)
  }, { immediate: true })

  const held = computed(() => grant.value?.scope.split(' ') ?? [])
  const adding = computed(() => accepted.value.some((s) => !held.value.includes(s)))
  const changed = computed(() => adding.value
    || (grant.value?.choices ?? []).some((s) => held.value.includes(s) && !accepted.value.includes(s)))
  /** Another account's access: rights can only be taken away. */
  const othersAccess = computed(() => !!grant.value && grant.value.username !== auth.username)
  const mfa = computed(() => access.data.value?.mfa)
  const canUseKey = computed(() => !!mfa.value?.webauthn && isWebAuthnSupported())
  const hasFactor = computed(() => !!mfa.value?.totp || !!mfa.value?.webauthn)
  const canSave = computed(() => !busy.value && changed.value && accepted.value.length > 0)

  async function reload(id: string, message: string): Promise<void> {
    const { data } = await access.refetch()
    const next = data?.grants.find((g) => g.id === id)
    if (!next) {
      events.gone(message)
      return
    }
    show(next)
    error.value = message
  }

  async function send(proof: () => Promise<OAuthProof | undefined>): Promise<void> {
    const current = grant.value
    if (!current || !canSave.value) return
    busy.value = true
    error.value = ''
    try {
      await change.mutateAsync({ id: current.id, scopes: accepted.value, seenScope: current.scope, proof: await proof() })
      events.saved(current)
    } catch (e: unknown) {
      code.value = ''
      const message = getApiErrorMessage(e, t('mcp.rightsError'))
      const status = (e as { response?: { status?: number } }).response?.status
      if (status === 409 || status === 404) await reload(current.id, message)
      else error.value = message
    } finally {
      busy.value = false
    }
  }

  const save = () => send(async () => (adding.value ? { code: code.value.trim() } : undefined))
  const saveWithKey = () => send(async () => {
    const { data } = await mcpApi.beginRightsWebAuthn(grant.value!.id)
    return { session_token: data.session_token, credential: await getWebAuthnAssertion(data.options) }
  })
  const close = (): void => {
    if (!busy.value) events.close()
  }

  return { grant, accepted, code, error, busy, adding, othersAccess, mfa, canUseKey, hasFactor, canSave, save, saveWithKey, close }
}
