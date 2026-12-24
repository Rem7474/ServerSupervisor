import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { inventoryApi as api } from '../api'
import { getApiErrorMessage, isApiAbort } from '../../../api/client'
import type { InventoryAgent } from '../../../types/generated'
import { useAbortSignal } from '../../../composables/useAbortSignal'
import { useConfirmDialog } from '../../../composables/useConfirmDialog'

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
  const signal = useAbortSignal()
  const dialog = useConfirmDialog()
  const agents = ref<InventoryAgent[]>([])
  const loading = ref(false)
  const error = ref('')
  const success = ref('')

  const showDialog = ref(false)
  const name = ref('')
  const token = ref('')
  const saving = ref(false)
  const dialogError = ref('')

  async function load(): Promise<void> {
    loading.value = true
    try {
      agents.value = (await api.getInventoryAgents(signal)).data ?? []
    } catch (e: unknown) {
      if (!isApiAbort(e)) error.value = getApiErrorMessage(e, t('inventory.agentsLoadError'))
    } finally {
      loading.value = false
    }
  }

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
    saving.value = true
    dialogError.value = ''
    try {
      token.value = (await api.createInventoryAgent(name.value.trim())).data.token
      await load()
    } catch (e: unknown) {
      dialogError.value = getApiErrorMessage(e, t('inventory.agentSaveError'))
    } finally {
      saving.value = false
    }
  }

  async function run(action: () => Promise<unknown>, message: string): Promise<void> {
    error.value = ''
    success.value = ''
    try {
      await action()
      success.value = message
      await load()
    } catch (e: unknown) {
      error.value = getApiErrorMessage(e, t('inventory.agentSaveError'))
    }
  }

  async function renew(agent: InventoryAgent): Promise<void> {
    if (!await dialog.confirm({
      title: t('inventory.renewTitle'),
      message: t('inventory.renewMessage', { name: agent.name }),
      okLabel: t('inventory.renewButton'),
    })) return
    await run(async () => {
      const { data } = await api.renewInventoryToken(agent.target_id)
      name.value = agent.name
      dialogError.value = ''
      token.value = data.token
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
    await run(() => api.revokeInventoryToken(agent.target_id), t('inventory.revoked', { name: agent.name }))
  }

  async function remove(agent: InventoryAgent): Promise<void> {
    if (!await dialog.confirm({
      title: t('inventory.deleteTitle'),
      message: t('inventory.deleteMessage', { name: agent.name }),
      okLabel: t('common.delete'),
      variant: 'danger',
      destructive: true,
    })) return
    await run(() => api.deleteInventoryAgent(agent.target_id), t('inventory.deleted', { name: agent.name }))
  }

  return {
    agents, loading, error, success, showDialog, name, token, saving, dialogError,
    load, openCreate, closeDialog, create, renew, revoke, remove,
  }
}
