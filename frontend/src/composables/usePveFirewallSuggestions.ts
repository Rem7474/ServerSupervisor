import { computed, ref, watch } from 'vue'
import api from '../api'
import type { PveFirewallMacro, PveFirewallScopeDetail, PveFirewallSnapshot, PveFirewallTarget } from '../types/pveFirewall'

/** Names a rule of the scope can refer to: macros, aliases, IP sets, groups. */
export function usePveFirewallSuggestions(target: () => PveFirewallTarget | null | undefined, detail: () => PveFirewallScopeDetail | null) {
  const macros = ref<PveFirewallMacro[]>([])
  const datacenter = ref<PveFirewallSnapshot | null>(null)

  const isGuest = computed(() => {
    const kind = target()?.kind
    return kind === 'lxc' || kind === 'qemu'
  })

  // Suggestions are a convenience: a failure leaves the fields free text.
  watch(
    () => [target()?.connection_id, target()?.kind] as const,
    async ([connectionId]) => {
      macros.value = []
      datacenter.value = null
      if (!connectionId) return
      try {
        macros.value = (await api.getPveFirewallMacros(connectionId)).data ?? []
      } catch {
        macros.value = []
      }
      if (!isGuest.value) return
      try {
        datacenter.value = (await api.getPveFirewallScope(connectionId, 'cluster', '')).data.snapshot ?? null
      } catch {
        datacenter.value = null
      }
    },
    { immediate: true },
  )

  const cluster = computed(() => (isGuest.value ? datacenter.value : (detail()?.snapshot ?? null)))

  const groups = computed(() => (cluster.value?.groups ?? []).map((g) => g.group))

  /** Values accepted in a source or destination field. */
  const addresses = computed(() => {
    const own = detail()?.snapshot ?? null
    // A guest names datacenter objects with the dc/ prefix.
    const prefix = isGuest.value ? 'dc/' : ''
    const out: string[] = []
    if (isGuest.value) {
      out.push(...(own?.aliases ?? []).map((a) => a.name), ...(own?.ipsets ?? []).map((s) => `+${s.name}`))
    }
    out.push(
      ...(cluster.value?.aliases ?? []).map((a) => `${prefix}${a.name}`),
      ...(cluster.value?.ipsets ?? []).map((s) => `+${prefix}${s.name}`),
    )
    return out
  })

  return { macros, groups, addresses }
}
