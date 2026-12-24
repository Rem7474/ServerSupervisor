import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import api from '../api'
import { getApiErrorMessage, isApiAbort } from '../api/client'
import type { OAuthAccess, OAuthGrant } from '../types/generated'
import { useAbortSignal } from './useAbortSignal'
import { useConfirmDialog } from './useConfirmDialog'

/** Accesses given to Claude, with their revocation. */
export function useClaudeAccess() {
  const { t } = useI18n()
  const signal = useAbortSignal()
  const dialog = useConfirmDialog()
  const access = ref<OAuthAccess | null>(null)
  const loading = ref(false)
  const error = ref('')
  const success = ref('')

  async function load(): Promise<void> {
    loading.value = true
    try {
      access.value = (await api.getClaudeAccess(signal)).data
    } catch (e: unknown) {
      if (!isApiAbort(e)) error.value = getApiErrorMessage(e, t('claudeAccess.loadError'))
    } finally {
      loading.value = false
    }
  }

  async function revoke(grant: OAuthGrant): Promise<void> {
    if (!await dialog.confirm({
      title: t('claudeAccess.revokeTitle'),
      message: t('claudeAccess.revokeMessage', { client: grant.client_name, user: grant.username }),
      okLabel: t('claudeAccess.revoke'),
      destructive: true,
    })) return
    error.value = ''
    success.value = ''
    try {
      await api.revokeClaudeAccess(grant.id)
      success.value = t('claudeAccess.revoked', { client: grant.client_name })
      await load()
    } catch (e: unknown) {
      error.value = getApiErrorMessage(e, t('claudeAccess.revokeError'))
    }
  }

  return { access, loading, error, success, load, revoke }
}
