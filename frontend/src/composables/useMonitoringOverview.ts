import { computed, ref } from 'vue'
import { useUptimeProbes } from './useUptimeProbes'
import { useSslCertificates } from './useSslCertificates'
import { usePagination } from './usePagination'
import { certHasIssue, matchesMonitoringSearch, mergeMonitoringRows, probeHasIssue, type MonitoringRow } from '../utils/monitoringRows'
import { useQueryParam } from '../shared/lib/useQueryParam'

const PAGE_SIZE = 25

// Merges the Monitoring page's two previously-separate tabs (uptime probes,
// SSL certificates) into one table. This composable owns only the
// sorting/pagination layer; all fetching/CRUD/modal state stays in
// useUptimeProbes/useSslCertificates so nothing is duplicated.
export function useMonitoringOverview() {
  const uptime = useUptimeProbes()
  const ssl = useSslCertificates()

  const mergedRows = computed<MonitoringRow[]>(() => mergeMonitoringRows(uptime.probes.value, ssl.certs.value))

  const search = useQueryParam<string>('q', '')
  const typeFilter = useQueryParam<'all' | 'probe' | 'ssl'>('type', 'all', ['all', 'probe', 'ssl'])
  const statusFilter = useQueryParam<'all' | 'issues'>('status', 'all', ['all', 'issues'])

  // With a type chosen, only that half of the row decides: the list then matches the figure of that type.
  function hasIssue({ probe, cert }: MonitoringRow): boolean {
    if (typeFilter.value === 'probe') return probeHasIssue(probe)
    if (typeFilter.value === 'ssl') return certHasIssue(cert)
    return probeHasIssue(probe) || certHasIssue(cert)
  }

  // Filtered before paging: the count and the next rows follow the filters.
  const filteredRows = computed(() => mergedRows.value.filter((row) => {
    if (typeFilter.value === 'probe' && !row.probe) return false
    if (typeFilter.value === 'ssl' && !row.cert) return false
    if (statusFilter.value === 'issues' && !hasIssue(row)) return false
    return matchesMonitoringSearch(row, search.value)
  }))

  type RowCol = 'name' | 'status' | 'uptime' | 'ssl_days' | 'last_checked'
  const rowSort = ref<{ col: RowCol; dir: 'asc' | 'desc' }>({ col: 'status', dir: 'asc' })

  function toggleRowSort(col: RowCol): void {
    if (rowSort.value.col === col) {
      rowSort.value = { col, dir: rowSort.value.dir === 'asc' ? 'desc' : 'asc' }
    } else {
      rowSort.value = { col, dir: 'asc' }
    }
  }

  const sortedRows = computed(() => {
    const arr = [...filteredRows.value]
    const { col, dir } = rowSort.value
    const m = dir === 'asc' ? 1 : -1
    arr.sort((a, b) => {
      switch (col) {
        case 'name':
          return m * a.name.localeCompare(b.name, 'fr')
        case 'status': {
          // Rows without a probe (SSL-only) have no uptime status at all —
          // sorted alongside disabled probes, since neither is "actionable"
          // the way a real, currently-checked outage is.
          const rank = (r: MonitoringRow) => {
            if (!r.probe) return 4
            if (!r.probe.enabled) return 3
            if (r.probe.last_status === 'down') return 0
            if (r.probe.last_status === 'up') return 1
            return 2
          }
          return m * (rank(a) - rank(b))
        }
        case 'uptime': {
          const ua = a.probe ? (uptime.probeStats.value[a.probe.id]?.uptime_percent ?? -1) : -1
          const ub = b.probe ? (uptime.probeStats.value[b.probe.id]?.uptime_percent ?? -1) : -1
          return m * (ua - ub)
        }
        case 'ssl_days': {
          const days = (r: MonitoringRow) => (r.cert?.enabled ? r.cert.days_remaining : undefined) ?? Infinity
          const da = days(a)
          const db = days(b)
          return m * (da - db)
        }
        case 'last_checked': {
          const latest = (r: MonitoringRow) => Math.max(
            r.probe?.last_checked_at ? new Date(r.probe.last_checked_at).getTime() : 0,
            r.cert?.last_checked_at ? new Date(r.cert.last_checked_at).getTime() : 0,
          )
          return m * (latest(a) - latest(b))
        }
      }
      return 0
    })
    return arr
  })

  const {
    pagedItems: pagedRows,
    footer: rowFooter,
    setPage: setRowPage,
    nextPage: nextRowPage,
  } = usePagination({ items: sortedRows, pageSize: PAGE_SIZE, resetOn: [search, typeFilter, statusFilter, rowSort] })

  // Counted in rows, like the list each figure opens.
  const downCount = computed(() => mergedRows.value.filter((r) => probeHasIssue(r.probe)).length)
  const expiringCount = computed(() => mergedRows.value.filter((r) => certHasIssue(r.cert)).length)
  const totalMonitored = computed(() => mergedRows.value.length)
  const filteredCount = computed(() => filteredRows.value.length)

  async function checkRowNow(row: MonitoringRow): Promise<void> {
    await Promise.all([
      (async () => { for (const p of row.probes) await uptime.checkProbeNow(p) })(),
      (async () => { for (const c of row.certs) await ssl.checkCertNow(c) })(),
    ])
  }

  // Uptime (30s) and SSL (60s) each auto-refresh on their own cadence
  // independently — combined into one visible toggle/timestamp for a single
  // shared PageRefreshBar instead of showing two redundant ones.
  const autoRefresh = computed<boolean>({
    get: () => uptime.autoRefresh.value,
    set: (v: boolean) => {
      uptime.autoRefresh.value = v
      ssl.autoRefresh.value = v
    },
  })
  const lastUpdatedAt = computed<Date | null>(() => {
    const u = uptime.lastUpdatedAt.value
    const s = ssl.lastUpdatedAt.value
    if (!u) return s
    if (!s) return u
    return u > s ? u : s
  })

  return {
    loading: computed(() => uptime.loadingProbes.value || ssl.loadingCerts.value),
    error: computed(() => uptime.error.value || ssl.error.value),
    downCount,
    expiringCount,
    totalMonitored,
    filteredCount,
    search,
    typeFilter,
    statusFilter,
    rowSort,
    toggleRowSort,
    pagedRows,
    rowFooter,
    setRowPage,
    nextRowPage,
    checkingProbeId: uptime.checkingProbeId,
    checkingCertId: ssl.checkingCertId,
    checkRowNow,
    probeStats: uptime.probeStats,
    probeHistory: uptime.probeHistory,
    probeBadge: uptime.probeBadge,
    probeStatusLabel: uptime.probeStatusLabel,
    uptimeBadgeClass: uptime.uptimeBadgeClass,
    certLabel: ssl.certLabel,
    certBadge: ssl.certBadge,
    autoRefresh,
    lastUpdatedAt,
    REFRESH_SEC: uptime.REFRESH_SEC,
    // probe CRUD (modal shared with the merged table's single "Nouveau
    // suivi" entry point, MonitoringOverviewPanel.vue's openCreateProbe)
    probeModalOpen: uptime.probeModalOpen,
    savingProbe: uptime.savingProbe,
    probeFormError: uptime.probeFormError,
    probeForm: uptime.probeForm,
    openCreateProbe: uptime.openCreateProbe,
    openEditProbe: uptime.openEditProbe,
    closeProbeModal: uptime.closeProbeModal,
    saveProbe: uptime.saveProbe,
    confirmDeleteProbe: uptime.confirmDeleteProbe,
    // cert CRUD — creation goes through the same shared modal (toggle to
    // "Certificat SSL" from openCreateProbe's default); only editing an
    // existing cert has its own direct entry point (openEditCert, from the
    // row's own edit button).
    certModalOpen: ssl.certModalOpen,
    savingCert: ssl.savingCert,
    certFormError: ssl.certFormError,
    certForm: ssl.certForm,
    openEditCert: ssl.openEditCert,
    closeCertModal: ssl.closeCertModal,
    saveCert: ssl.saveCert,
    confirmDeleteCert: ssl.confirmDeleteCert,
  }
}
