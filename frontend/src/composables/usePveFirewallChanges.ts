import { ref } from 'vue'
import api from '../api'
import { getApiErrorMessage } from '../api/client'
import type { PveFirewallChange } from '../types/pveFirewall'

/** Recorded firewall configuration changes of one Proxmox connection. */
export function usePveFirewallChanges(fallbackError = 'Error') {
  const changes = ref<PveFirewallChange[]>([])
  const loading = ref(false)
  const error = ref('')
  let seq = 0

  async function load(connectionId: string): Promise<void> {
    const mine = ++seq
    if (!connectionId) {
      changes.value = []
      return
    }
    loading.value = true
    error.value = ''
    try {
      const res = await api.getPveFirewallChanges(connectionId)
      if (mine === seq) changes.value = res.data ?? []
    } catch (err: unknown) {
      if (mine === seq) {
        changes.value = []
        error.value = getApiErrorMessage(err, fallbackError)
      }
    } finally {
      if (mine === seq) loading.value = false
    }
  }

  return { changes, loading, error, load }
}
