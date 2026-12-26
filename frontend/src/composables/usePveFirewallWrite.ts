import { ref } from 'vue'
import { getApiErrorMessage } from '../api/client'
import { useConfirmDialog } from './useConfirmDialog'

interface ApiFailure {
  response?: { status?: number; data?: { code?: string; error?: string } }
}

/**
 * Runs a firewall write. When the server answers that the change needs a
 * confirmation (it can cut access to Proxmox), asks the user and sends it again
 * confirmed.
 */
export function usePveFirewallWrite(confirmTitle: string, fallbackError = 'Error') {
  const saving = ref(false)
  const error = ref('')
  const confirmDialog = useConfirmDialog()

  async function write(op: (confirmLockout: boolean) => Promise<unknown>): Promise<boolean> {
    saving.value = true
    error.value = ''
    try {
      try {
        await op(false)
      } catch (err: unknown) {
        const data = (err as ApiFailure)?.response?.data
        if (data?.code !== 'confirmation_required') throw err
        const confirmed = await confirmDialog.confirm({
          title: confirmTitle,
          message: data.error,
          variant: 'danger',
          destructive: true,
        })
        if (!confirmed) return false
        await op(true)
      }
      return true
    } catch (err: unknown) {
      error.value = getApiErrorMessage(err, fallbackError)
      return false
    } finally {
      saving.value = false
    }
  }

  return { saving, error, write }
}
