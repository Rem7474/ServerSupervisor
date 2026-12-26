import { ref } from 'vue'
import api from '../api'
import { getApiErrorMessage } from '../api/client'
import type { PveFirewallScopeDetail, PveFirewallScopeKind } from '../types/pveFirewall'

/** Loads one firewall scope's stored configuration on demand. */
export function usePveFirewallScope(fallbackError = 'Error') {
  const detail = ref<PveFirewallScopeDetail | null>(null)
  const loading = ref(false)
  const error = ref('')

  async function load(connectionId: string, kind: PveFirewallScopeKind, scopeRef: string): Promise<void> {
    loading.value = true
    error.value = ''
    detail.value = null
    try {
      detail.value = (await api.getPveFirewallScope(connectionId, kind, scopeRef)).data
    } catch (err: unknown) {
      error.value = getApiErrorMessage(err, fallbackError)
    } finally {
      loading.value = false
    }
  }

  return { detail, loading, error, load }
}
