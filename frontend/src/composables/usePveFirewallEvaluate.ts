import { ref } from 'vue'
import api from '../api'
import { getApiErrorMessage } from '../api/client'
import type { PveFirewallEvaluation } from '../types/pveFirewall'

export interface PveFirewallQuery {
  connection_id: string
  guest: string
  src: string
  proto: string
  dport?: number
}

/** "Does this source reach this guest on this port?" against the stored rules. */
export function usePveFirewallEvaluate(fallbackError = 'Error') {
  const result = ref<PveFirewallEvaluation | null>(null)
  const loading = ref(false)
  const error = ref('')

  async function evaluate(query: PveFirewallQuery): Promise<void> {
    loading.value = true
    error.value = ''
    result.value = null
    try {
      result.value = (await api.evaluatePveFirewall(query)).data
    } catch (err: unknown) {
      error.value = getApiErrorMessage(err, fallbackError)
    } finally {
      loading.value = false
    }
  }

  return { result, loading, error, evaluate }
}
