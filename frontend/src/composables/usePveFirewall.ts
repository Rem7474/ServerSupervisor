import { computed, ref } from 'vue'
import api from '../api'
import { getApiErrorMessage } from '../api/client'
import type { ProxmoxGuest } from '../types/generated'
import type {
  PveFirewallConnection,
  PveFirewallFinding,
  PveFirewallScopeStatus,
  PveFirewallSeverity,
} from '../types/pveFirewall'

export const PVE_FIREWALL_SEVERITIES: PveFirewallSeverity[] = ['high', 'medium', 'low']

export interface PveFirewallFindingRow extends PveFirewallFinding {
  connectionId: string
  connectionName: string
  /** Guest name or node name when known, otherwise the raw scope ref. */
  scopeLabel: string
}

/**
 * Proxmox firewall overview across every connection: findings flattened with
 * their connection, scopes whose configuration could not be read, severity
 * counts and the connection / severity filters.
 */
export function usePveFirewall(fallbackError = 'Error') {
  const connections = ref<PveFirewallConnection[]>([])
  const guests = ref<ProxmoxGuest[]>([])
  const loading = ref(false)
  const error = ref('')
  const connectionFilter = ref('')
  const severityFilter = ref<PveFirewallSeverity | ''>('')

  // Guest scope refs are "node/vmid"; everything else is the node or the cluster.
  const guestNames = computed(() => {
    const names = new Map<string, string>()
    for (const g of guests.value) names.set(`${g.connection_id}:${g.node_name}/${g.vmid}`, g.name)
    return names
  })

  function scopeLabel(connectionId: string, kind: string, ref: string): string {
    if (kind === 'lxc' || kind === 'qemu') {
      const name = guestNames.value.get(`${connectionId}:${ref}`)
      return name ? `${name} (${ref})` : ref
    }
    // The cluster scope has no name of its own.
    return ref || (kind === 'cluster' ? 'Cluster' : ref)
  }

  const visibleConnections = computed(() =>
    connections.value.filter((c) => !connectionFilter.value || c.connection_id === connectionFilter.value),
  )

  const allFindings = computed<PveFirewallFindingRow[]>(() =>
    visibleConnections.value.flatMap((c) =>
      c.findings.map((f) => ({
        ...f,
        connectionId: c.connection_id,
        connectionName: c.name,
        scopeLabel: scopeLabel(c.connection_id, f.scope_kind, f.scope_ref),
      })),
    ),
  )

  const counts = computed(() => {
    const out: Record<PveFirewallSeverity, number> = { high: 0, medium: 0, low: 0 }
    for (const f of allFindings.value) out[f.severity]++
    return out
  })

  const findings = computed(() => {
    const rank = (s: PveFirewallSeverity) => PVE_FIREWALL_SEVERITIES.indexOf(s)
    return allFindings.value
      .filter((f) => !severityFilter.value || f.severity === severityFilter.value)
      .sort((a, b) => rank(a.severity) - rank(b.severity) || a.scopeLabel.localeCompare(b.scopeLabel))
  })

  /** Scopes the token could not read: a finding-free scope is not necessarily safe. */
  const unreadableScopes = computed(() =>
    visibleConnections.value.flatMap((c) =>
      c.scopes
        .filter((s: PveFirewallScopeStatus) => s.access_status !== 'ok')
        .map((s) => ({ ...s, connectionId: c.connection_id, connectionName: c.name, scopeLabel: scopeLabel(c.connection_id, s.kind, s.ref) })),
    ),
  )

  const scopes = computed(() =>
    visibleConnections.value.flatMap((c) =>
      c.scopes.map((s) => ({ ...s, connectionId: c.connection_id, connectionName: c.name, scopeLabel: scopeLabel(c.connection_id, s.kind, s.ref) })),
    ),
  )

  async function load(): Promise<void> {
    loading.value = true
    error.value = ''
    try {
      const [overview, guestRes] = await Promise.all([
        api.getPveFirewallOverview(),
        api.getProxmoxGuests().catch(() => ({ data: [] as ProxmoxGuest[] })),
      ])
      connections.value = overview.data ?? []
      guests.value = guestRes.data ?? []
    } catch (err: unknown) {
      error.value = getApiErrorMessage(err, fallbackError)
    } finally {
      loading.value = false
    }
  }

  return {
    connections, guests, loading, error, connectionFilter, severityFilter,
    findings, counts, scopes, unreadableScopes, load,
  }
}
