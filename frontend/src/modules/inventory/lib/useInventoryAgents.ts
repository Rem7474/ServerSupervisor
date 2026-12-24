import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getApiErrorMessage } from '../../../api/client'
import type { InventoryAgent } from '../../../types/generated'
import { useConfirmDialog } from '../../../composables/useConfirmDialog'
import { useAgentWrites, useAgents } from '../queries'

export type InventoryAccess = 'active' | 'revoked' | 'none'

export function inventoryAccess(agent: InventoryAgent): InventoryAccess {
  if (agent.token_prefix) return 'active'
  return agent.enroll_blocked ? 'revoked' : 'none'
}

/**
 * Machines allowed to send their inventory. A new token is returned once and
 * kept only until its dialog is closed.
 */
export function useInventoryAgents() {
  const { t } = useI18n()
  const dialog = useConfirmDialog()
  const query = useAgents()
  const writes = useAgentWrites()
  const agents = computed(() => query.data.value ?? [])
  const actionError = ref('')
  const error = computed(() => actionError.value
    || (query.error.value ? getApiErrorMessage(query.error.value, t('inventory.agentsLoadError')) : ''))
  const success = ref('')

  const showDialog = ref(false)
  const name = ref('')
  const token = ref('')
  const saving = writes.create.isPending
  const dialogError = ref('')

  function openCreate(): void {
    name.value = ''
    token.value = ''
    dialogError.value = ''
    showDialog.value = true
  }

  function closeDialog(): void {
    showDialog.value = false
    token.value = ''
  }

  async function create(): Promise<void> {
    if (!name.value.trim() || saving.value) return
    dialogError.value = ''
    try {
      token.value = await writes.create.mutateAsync(name.value.trim())
    } catch (e: unknown) {
      dialogError.value = getApiErrorMessage(e, t('inventory.agentSaveError'))
    }
  }

  async function run(action: () => Promise<unknown>, message: string): Promise<void> {
    actionError.value = ''
    success.value = ''
    try {
      await action()
      success.value = message
    } catch (e: unknown) {
      actionError.value = getApiErrorMessage(e, t('inventory.agentSaveError'))
    }
  }

  async function renew(agent: InventoryAgent): Promise<void> {
    if (!await dialog.confirm({
      title: t('inventory.renewTitle'),
      message: t('inventory.renewMessage', { name: agent.name }),
      okLabel: t('inventory.renewButton'),
    })) return
    await run(async () => {
      const renewed = await writes.renew.mutateAsync(agent.target_id)
      name.value = agent.name
      dialogError.value = ''
      token.value = renewed
      showDialog.value = true
    }, '')
  }

  async function revoke(agent: InventoryAgent): Promise<void> {
    if (!await dialog.confirm({
      title: t('inventory.revokeTitle'),
      message: t('inventory.revokeMessage', { name: agent.name }),
      okLabel: t('inventory.revokeButton'),
      destructive: true,
    })) return
    await run(() => writes.revoke.mutateAsync(agent.target_id), t('inventory.revoked', { name: agent.name }))
  }

  async function remove(agent: InventoryAgent): Promise<void> {
    if (!await dialog.confirm({
      title: t('inventory.deleteTitle'),
      message: t('inventory.deleteMessage', { name: agent.name }),
      okLabel: t('common.delete'),
      variant: 'danger',
      destructive: true,
    })) return
    await run(() => writes.remove.mutateAsync(agent.target_id), t('inventory.deleted', { name: agent.name }))
  }

  return {
    agents, loading: query.isPending, error, success, showDialog, name, token, saving, dialogError,
    openCreate, closeDialog, create, renew, revoke, remove,
  }
}
