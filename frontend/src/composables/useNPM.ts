import { ref, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { npmApi } from '../api/npm'
import { refreshProxyDomains } from '../modules/topology/public'
import type { NPMProxyHostEnriched } from '../types/npm'
import { getApiErrorMessage } from '../api/client'
import { useConfirmDialog } from './useConfirmDialog'
import { compareStrings } from '../utils/formatters'
import { useAutoRefresh } from './useAutoRefresh'
import { useQueryParam } from '../shared/lib/useQueryParam'

export type NPMSortKey = 'connection_name' | 'domain' | 'forward' | 'npm_enabled' | 'uptime_status' | 'ssl_days_remaining'

const NPM_REFRESH_SEC = 30

// What a proxy host reads only counts while its monitoring is on: a switched-off one keeps old values.
export function activeUptimeStatus(host: NPMProxyHostEnriched): string | undefined {
  return host.uptime_monitoring_enabled ? host.uptime_status : undefined
}

export function activeSslDays(host: NPMProxyHostEnriched): number | undefined {
  return host.ssl_monitoring_enabled ? host.ssl_days_remaining ?? undefined : undefined
}

export type NPMMonitoringField = 'uptime_monitoring_enabled' | 'ssl_monitoring_enabled'

// Flips the flag right away and puts it back if the server refuses.
export async function saveMonitoringFlag(
  host: NPMProxyHostEnriched,
  field: NPMMonitoringField,
  value: boolean,
): Promise<NPMProxyHostEnriched> {
  const prev = host[field]
  host[field] = value
  try {
    return (await npmApi.updateProxyHost(host.id, { [field]: value })).data
  } catch (e: unknown) {
    host[field] = prev
    throw e
  }
}

export function useNPM() {
  const { t } = useI18n()
  const dialog = useConfirmDialog()
  const hosts = ref<NPMProxyHostEnriched[]>([])
  const loading = ref(true)
  const loadError = ref('')
  const actionError = ref('')
  const toggling = ref<Record<string, boolean>>({})
  const togglingNPM = ref<Record<string, boolean>>({})
  // A tick is skipped while a monitoring toggle is in flight (it reloads on its own).
  const { autoRefresh, lastUpdatedAt } = useAutoRefresh(() => load(), { intervalSec: NPM_REFRESH_SEC, skip: () => hasPendingToggle.value })
  const hasPendingToggle = computed(() =>
    Object.values(toggling.value).some(Boolean) || Object.values(togglingNPM.value).some(Boolean)
  )
  // Matches the backend's default ORDER BY c.name ASC, domain_names[1] ASC
  // (db_npm.go) until the user picks a column.
  const sortKey = ref<NPMSortKey>('connection_name')
  const sortDir = ref<'asc' | 'desc'>('asc')

  function toggleSort(key: NPMSortKey): void {
    if (sortKey.value === key) {
      sortDir.value = sortDir.value === 'asc' ? 'desc' : 'asc'
    } else {
      sortKey.value = key
      sortDir.value = 'asc'
    }
  }

  const search = useQueryParam<string>('q', '')

  // Matches the domains, the forward target and the connection name.
  const filteredHosts = computed(() => {
    const q = search.value.trim().toLowerCase()
    if (!q) return hosts.value
    return hosts.value.filter((h) =>
      [...h.domain_names, `${h.forward_host}:${h.forward_port}`, h.connection_name]
        .some((v) => v.toLowerCase().includes(q)),
    )
  })

  const sortedHosts = computed(() => {
    const dir = sortDir.value === 'asc' ? 1 : -1
    return [...filteredHosts.value].sort((a, b) => {
      switch (sortKey.value) {
        case 'domain':
          return dir * compareStrings(a.domain_names[0] || '', b.domain_names[0] || '')
        case 'forward':
          return dir * compareStrings(`${a.forward_host}:${a.forward_port}`, `${b.forward_host}:${b.forward_port}`, { numeric: true })
        case 'npm_enabled':
          return dir * (Number(a.npm_enabled) - Number(b.npm_enabled))
        case 'uptime_status': {
          // Down first, then up, then unmonitored — matches what an operator
          // scanning for trouble actually wants to see first.
          const ranks: Record<string, number> = { down: 0, up: 1 }
          const rank = (h: NPMProxyHostEnriched) => ranks[activeUptimeStatus(h) ?? ''] ?? 2
          return dir * (rank(a) - rank(b))
        }
        case 'ssl_days_remaining':
          return dir * ((activeSslDays(a) ?? Infinity) - (activeSslDays(b) ?? Infinity))
        default:
          return dir * a.connection_name.localeCompare(b.connection_name, 'fr')
      }
    })
  })

  // A proxy host actively routing real traffic (npm_enabled) with no uptime
  // probe watching it is a monitoring blind spot — nothing would notice if
  // it went down. Surfaced as a row highlight, not just a toggle state.
  function needsAttention(host: NPMProxyHostEnriched): boolean {
    return host.npm_enabled && !host.uptime_monitoring_enabled
  }

  async function load(): Promise<void> {
    loading.value = true
    loadError.value = ''
    try {
      const res = await npmApi.listAllProxyHosts()
      hosts.value = res.data.proxy_hosts ?? []
      lastUpdatedAt.value = new Date()
    } catch (e: unknown) {
      loadError.value = getApiErrorMessage(e, t('npm.couldNotLoadProxyHostsError'))
    } finally {
      loading.value = false
    }
  }

  // toggleNPM appelle NPM pour activer/désactiver le proxy host dans NPM lui-même.
  async function toggleNPM(host: NPMProxyHostEnriched, value: boolean): Promise<void> {
    const prev = host.npm_enabled
    host.npm_enabled = value
    if (!value) {
      // Optimisme : si on désactive NPM, monitoring s'éteint aussi
      host.monitoring_enabled = false
      host.uptime_monitoring_enabled = false
      host.ssl_monitoring_enabled = false
    }

    if (!value) {
      // Désactiver un proxy host coupe immédiatement son routage réel dans NPM —
      // seule direction de ce toggle qui mérite une confirmation.
      const confirmed = await dialog.confirm({
        title: t('npm.disableProxyHostConfirmTitle'),
        message: t('npm.disableProxyHostConfirmMessage', { name: host.domain_names?.[0] || host.id }),
        variant: 'warning',
      })
      if (!confirmed) {
        // Reassigner explicitement (même hors erreur API) pour resynchroniser
        // la case à cocher native, dont l'état DOM a déjà changé au clic.
        host.npm_enabled = prev
        host.monitoring_enabled = prev
        host.uptime_monitoring_enabled = prev
        host.ssl_monitoring_enabled = prev
        return
      }
    }

    togglingNPM.value[host.id] = true
    actionError.value = ''
    try {
      const res = await npmApi.setNPMEnabled(host.id, value)
      const idx = hosts.value.findIndex(h => h.id === host.id)
      if (idx !== -1) hosts.value[idx] = res.data
      void refreshProxyDomains()
    } catch (e: unknown) {
      // Rollback
      host.npm_enabled = prev
      if (!value) {
        host.monitoring_enabled = prev
        host.uptime_monitoring_enabled = prev
        host.ssl_monitoring_enabled = prev
      }
      actionError.value = getApiErrorMessage(e, value ? t('npm.enableProxyHostFailedError') : t('npm.disableProxyHostFailedError'))
      setTimeout(() => { actionError.value = '' }, 5000)
    } finally {
      togglingNPM.value[host.id] = false
    }
  }

  // toggle gère les flags de monitoring ServerSupervisor (uptime/SSL).
  async function toggle(host: NPMProxyHostEnriched, field: NPMMonitoringField, value: boolean): Promise<void> {
    toggling.value[host.id] = true
    actionError.value = ''
    try {
      const saved = await saveMonitoringFlag(host, field, value)
      const idx = hosts.value.findIndex(h => h.id === host.id)
      if (idx !== -1) hosts.value[idx] = saved
    } catch (e: unknown) {
      actionError.value = getApiErrorMessage(e, t('npm.updateMonitoringError'))
      setTimeout(() => { actionError.value = '' }, 5000)
    } finally {
      toggling.value[host.id] = false
    }
  }

  onMounted(() => { void load() })

  return {
    hosts,
    sortedHosts,
    search,
    sortKey,
    sortDir,
    loading,
    loadError,
    actionError,
    toggling,
    togglingNPM,
    autoRefresh,
    lastUpdatedAt,
    NPM_REFRESH_SEC,
    load,
    toggleNPM,
    toggle,
    toggleSort,
    needsAttention,
  }
}
