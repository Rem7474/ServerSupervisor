import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getApiErrorMessage } from '../../../api/client'
import { useConfirmDialog } from '../../../composables/useConfirmDialog'
import { useAuthStore } from '../../../stores/auth'
import type { OAuthGrant } from '../../../types/generated'
import { useAccess, useRevoke } from '../queries'

/** Accesses given to MCP clients, with the change of their rights and their revocation. `own` keeps those of the signed-in account. */
export function useMCPAccess(own: () => boolean) {
  const { t } = useI18n()
  const auth = useAuthStore()
  const dialog = useConfirmDialog()
  const query = useAccess()
  const revocation = useRevoke()
  const access = query.data
  const grants = computed(() => (access.value?.grants ?? []).filter((g) => !own() || g.username === auth.username))
  const loadError = computed(() => (query.error.value ? getApiErrorMessage(query.error.value, t('mcp.loadError')) : ''))
  const message = ref<{ ok: boolean; text: string } | null>(null)

  async function revoke(grant: OAuthGrant): Promise<void> {
    if (!await dialog.confirm({
      title: t('mcp.revokeTitle'),
      message: t('mcp.revokeMessage', { client: grant.client_name, user: grant.username }),
      okLabel: t('mcp.revoke'),
      destructive: true,
    })) return
    message.value = null
    try {
      await revocation.mutateAsync(grant.id)
      message.value = { ok: true, text: t('mcp.revoked', { client: grant.client_name }) }
    } catch (e: unknown) {
      message.value = { ok: false, text: getApiErrorMessage(e, t('mcp.revokeError')) }
    }
  }

  /** The access whose rights are being changed. */
  const editing = ref<OAuthGrant | null>(null)
  function edit(grant: OAuthGrant): void {
    message.value = null
    editing.value = grant
  }
  function saved(grant: OAuthGrant): void {
    editing.value = null
    message.value = { ok: true, text: t('mcp.rightsSaved', { client: grant.client_name }) }
  }
  function gone(text: string): void {
    editing.value = null
    message.value = { ok: false, text }
  }

  return { access, grants, loading: query.isPending, loadError, message, revoke, editing, edit, saved, gone }
}
