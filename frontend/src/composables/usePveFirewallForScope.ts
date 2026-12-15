import { computed, ref, watch, type Ref } from 'vue'
import api from '../api'
import { getApiErrorMessage } from '../api/client'
import type { PveFirewallFinding, PveFirewallScopeDetail, PveFirewallScopeKind } from '../types/pveFirewall'

/**
 * Firewall state of one scope (a node or a guest): its stored configuration
 * plus the findings raised on exactly that scope.
 */
export function usePveFirewallForScope(
  connectionId: Ref<string>,
  kind: Ref<PveFirewallScopeKind>,
  scopeRef: Ref<string>,
  fallbackError = 'Error',
) {
  const detail = ref<PveFirewallScopeDetail | null>(null)
  const scopeFindings = ref<PveFirewallFinding[]>([])
  const loading = ref(false)
  const error = ref('')
  let seq = 0

  const notRecorded = computed(() => !loading.value && !error.value && detail.value === null)

  async function load(): Promise<void> {
    const mine = ++seq
    if (!connectionId.value || !scopeRef.value) return
    loading.value = true
    error.value = ''
    try {
      const [scope, overview] = await Promise.all([
        api.getPveFirewallScope(connectionId.value, kind.value, scopeRef.value).catch((err: { response?: { status?: number } }) => {
          if (err?.response?.status === 404) return null
          throw err
        }),
        api.getPveFirewallOverview(connectionId.value),
      ])
      if (mine !== seq) return
      detail.value = scope?.data ?? null
      const conn = (overview.data ?? []).find((c) => c.connection_id === connectionId.value)
      scopeFindings.value = (conn?.findings ?? []).filter((f) => f.scope_kind === kind.value && f.scope_ref === scopeRef.value)
    } catch (err: unknown) {
      if (mine !== seq) return
      detail.value = null
      scopeFindings.value = []
      error.value = getApiErrorMessage(err, fallbackError)
    } finally {
      if (mine === seq) loading.value = false
    }
  }

  watch([connectionId, kind, scopeRef], () => void load())

  return { detail, scopeFindings, loading, error, notRecorded, load }
}
