import { computed, ref } from 'vue'
import api from '../api'
import type { ExposureSummary } from '../types/generated'
import type { NetworkPolicyCompliance, NetworkPolicyOverview } from '../types/netpolicy'
import type { PveFirewallConnection, PveFirewallSeverity } from '../types/pveFirewall'
import { pendingThreats, type ThreatIP } from '../utils/threats'
import { can } from '../shared/auth'

/** One posture source: `null` while loading or when it could not be read. */
export interface PostureFirewall {
  counts: Record<PveFirewallSeverity, number>
  unreadable: number
}

export interface PosturePolicy {
  open: number
  pendingFlows: number
  configured: boolean
}

/** Web threats of the last 24 hours that nothing blocks yet. */
export interface PostureThreats {
  pending: number
  critical: number
  top: ThreatIP[]
}

const sumExposure = (s: ExposureSummary) => s.critical + s.high + s.medium + s.low

/**
 * The security landing page's numbers, gathered from the existing domain
 * endpoints. Each source loads independently: one failing leaves the others
 * visible and is reported as unavailable instead of as zero findings.
 */
export function useSecurityPosture() {
  const exposure = ref<ExposureSummary | null>(null)
  const firewall = ref<PostureFirewall | null>(null)
  const policy = ref<PosturePolicy | null>(null)
  const threats = ref<PostureThreats | null>(null)
  const loading = ref(false)

  async function loadExposure(): Promise<void> {
    try {
      exposure.value = (await api.getExposureSummary()).data
    } catch {
      exposure.value = null
    }
  }

  async function loadFirewall(): Promise<void> {
    try {
      const list: PveFirewallConnection[] = (await api.getPveFirewallOverview()).data ?? []
      const counts: Record<PveFirewallSeverity, number> = { high: 0, medium: 0, low: 0 }
      let unreadable = 0
      for (const c of list) {
        for (const f of c.findings) counts[f.severity]++
        unreadable += c.scopes.filter((s) => s.access_status !== 'ok').length
      }
      firewall.value = { counts, unreadable }
    } catch {
      firewall.value = null
    }
  }

  async function loadPolicy(): Promise<void> {
    try {
      const [compliance, overview] = await Promise.all([api.getNetworkPolicyCompliance(), api.getNetworkPolicy()])
      const c: NetworkPolicyCompliance = compliance.data
      const o: NetworkPolicyOverview = overview.data
      policy.value = {
        open: c.open,
        configured: c.configured,
        pendingFlows: (o.flows ?? []).filter((f) => f.status === 'pending').length,
      }
    } catch {
      policy.value = null
    }
  }

  async function loadThreats(): Promise<void> {
    if (!can('weblogs.read')) return
    try {
      const { data } = await api.getWebLogsSummary('24h', undefined, undefined, 'threats')
      const pending = pendingThreats(data?.threats?.top_ips ?? [])
      threats.value = {
        pending: pending.length,
        critical: pending.filter((ip) => ip.level === 'CRITICAL').length,
        top: pending.slice(0, 3),
      }
    } catch {
      threats.value = null
    }
  }

  async function load(): Promise<void> {
    loading.value = true
    await Promise.all([loadExposure(), loadFirewall(), loadPolicy(), loadThreats()])
    loading.value = false
  }

  /** Everything the page asks the operator to look at, for the header badge. */
  const attention = computed(
    () =>
      (exposure.value ? exposure.value.critical + exposure.value.high : 0) +
      (firewall.value ? firewall.value.counts.high : 0) +
      (policy.value ? policy.value.open : 0) +
      (threats.value ? threats.value.pending : 0),
  )
  const exposureTotal = computed(() => (exposure.value ? sumExposure(exposure.value) : 0))

  return { exposure, firewall, policy, threats, loading, attention, exposureTotal, load }
}
