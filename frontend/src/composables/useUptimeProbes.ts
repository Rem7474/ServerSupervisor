import { ref, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import api from '../api'
import { npmApi } from '../api/npm'
import type { UptimeProbe } from '../types/uptime'
import { useConfirmDialog } from './useConfirmDialog'
import { getApiErrorMessage } from '../api/client'
import { probeStatusClass } from '../utils/statusClasses'
import { probeHasIssue } from '../utils/monitoringRows'
import { useAutoRefresh } from './useAutoRefresh'

type Probe = UptimeProbe

interface HeartbeatTick {
  id: string | number
  checked_at: string
  success: boolean
}

// How many recent ticks the compact per-row heartbeat bar shows — smaller
// than the single-probe detail page's HEARTBEAT_BAR_SIZE (50) since this
// renders once per row in a list instead of as the page's own focal point.
const ROW_HEARTBEAT_SIZE = 20

export interface ProbeForm {
  id: string
  name: string
  type: string
  target: string
  interval_sec: number
  timeout_sec: number
  expected_status: number
  expected_body_regex: string
  follow_redirects: boolean
  verify_tls: boolean
  enabled: boolean
  slo_target: number
}

const REFRESH_SEC = 30
/** Mirrors models.DefaultSLOTarget on the server. */
export const DEFAULT_SLO_TARGET = 99.9

export interface UseUptimeProbesOptions {
  /**
   * Fetch each probe's 24h uptime percentage (`probeStats`). Costs one request
   * per probe on top of the list, so consumers that never read `probeStats`
   * must opt out: `ExposureDomainsPanel` renders a status badge and a
   * heartbeat bar only, and on a fleet with ~50 probes the stats fan-out it
   * used to trigger was 50 requests whose results were discarded.
   */
  withStats?: boolean
}

export function useUptimeProbes(options: UseUptimeProbesOptions = {}) {
  const { withStats = true } = options
  const { t } = useI18n()
  const dialog = useConfirmDialog()

  const { autoRefresh, lastUpdatedAt } = useAutoRefresh(() => fetchProbes(), { intervalSec: REFRESH_SEC })
  const error = ref('')

  const probes = ref<Probe[]>([])
  const loadingProbes = ref(false)
  const probeStats = ref<Record<string, { uptime_percent: number }>>({})
  const probeHistory = ref<Record<string, HeartbeatTick[]>>({})
  const checkingProbeId = ref('')

  const downCount = computed(() => probes.value.filter(probeHasIssue).length)

  function probeBadge(p: Probe): string {
    return probeStatusClass(p.enabled ? p.last_status : null)
  }

  function probeStatusLabel(p: Probe): string {
    if (!p.enabled) return t('monitoring.pausedLabel')
    if (p.last_status === 'up') return 'UP'
    if (p.last_status === 'down') return 'DOWN'
    return t('monitoring.probeStatusUnknown')
  }

  function uptimeBadgeClass(pct: number): string {
    if (pct >= 99) return 'bg-success-lt text-success'
    if (pct >= 95) return 'bg-warning-lt text-warning'
    return 'bg-danger-lt text-danger'
  }

  async function fetchProbes(): Promise<void> {
    loadingProbes.value = true
    try {
      const { data } = await api.getUptimeProbes()
      probes.value = data?.probes || []
      lastUpdatedAt.value = new Date()
      error.value = ''
      if (withStats) void fetchAllProbeStats()
      void fetchAllProbeHistory()
    } catch (e: unknown) {
      error.value = getApiErrorMessage(e, t('monitoring.probeLoadError'))
    } finally {
      loadingProbes.value = false
    }
  }

  async function fetchAllProbeStats(): Promise<void> {
    const results = await Promise.allSettled(
      probes.value.map((p) => api.getUptimeStats(p.id, 24).then((r) => ({ id: p.id, data: r.data })))
    )
    const map: Record<string, { uptime_percent: number }> = {}
    for (const r of results) {
      if (r.status === 'fulfilled') {
        map[r.value.id] = { uptime_percent: r.value.data?.uptime_percent ?? 0 }
      }
    }
    probeStats.value = map
  }

  // Powers the compact per-row heartbeat bar on the merged Monitoring
  // overview (see useMonitoringOverview.ts) — one extra request per probe,
  // same fan-out pattern fetchAllProbeStats already uses.
  async function fetchAllProbeHistory(): Promise<void> {
    const results = await Promise.allSettled(
      probes.value.map((p) => api.getUptimeHistory(p.id, ROW_HEARTBEAT_SIZE).then((r) => ({ id: p.id, data: r.data })))
    )
    const map: Record<string, HeartbeatTick[]> = {}
    for (const r of results) {
      if (r.status === 'fulfilled') {
        // API returns newest-first; reverse so the bar reads left(oldest)-to-right(now).
        map[r.value.id] = [...(r.value.data?.results || [])].reverse()
      }
    }
    probeHistory.value = map
  }

  async function checkProbeNow(p: Probe): Promise<void> {
    checkingProbeId.value = p.id
    try {
      await api.checkUptimeProbeNow(p.id)
      await fetchProbes()
    } catch (e: unknown) {
      error.value = getApiErrorMessage(e, t('monitoring.checkFailedError'))
    } finally {
      checkingProbeId.value = ''
    }
  }

  // probe form
  const probeModalOpen = ref(false)
  const savingProbe = ref(false)
  const probeFormError = ref('')
  const probeForm = ref<ProbeForm>(emptyProbeForm())

  function emptyProbeForm(): ProbeForm {
    return { id: '', name: '', type: 'http', target: '', interval_sec: 60, timeout_sec: 10,
      expected_status: 200, expected_body_regex: '', follow_redirects: true, verify_tls: true, enabled: true,
      slo_target: DEFAULT_SLO_TARGET }
  }

  function openCreateProbe(): void {
    probeForm.value = emptyProbeForm()
    probeFormError.value = ''
    probeModalOpen.value = true
  }

  function openEditProbe(p: Probe): void {
    probeForm.value = {
      id: p.id, name: p.name, type: p.type, target: p.target,
      interval_sec: p.interval_sec, timeout_sec: p.timeout_sec,
      expected_status: p.expected_status, expected_body_regex: p.expected_body_regex || '',
      follow_redirects: p.follow_redirects, verify_tls: p.verify_tls, enabled: p.enabled,
      slo_target: p.slo_target || DEFAULT_SLO_TARGET,
    }
    probeFormError.value = ''
    probeModalOpen.value = true
  }

  function closeProbeModal(): void {
    probeModalOpen.value = false
    savingProbe.value = false
  }

  async function saveProbe(): Promise<void> {
    savingProbe.value = true
    probeFormError.value = ''
    try {
      const { id: _id, ...body } = probeForm.value
      if (probeForm.value.id) {
        await api.updateUptimeProbe(probeForm.value.id, body)
      } else {
        await api.createUptimeProbe(body)
      }
      closeProbeModal()
      await fetchProbes()
    } catch (e: unknown) {
      probeFormError.value = getApiErrorMessage(e, t('monitoring.saveErrorGeneric'))
    } finally {
      savingProbe.value = false
    }
  }

  async function confirmDeleteProbe(p: Probe): Promise<void> {
    // p.npm_proxy_host_id is only ever set when an NPM proxy host's
    // monitoring toggle created this probe — the FK is ON DELETE SET NULL,
    // not RESTRICT. Deleting the probe alone would leave that toggle showing
    // "enabled" with nothing behind it, so this also flips the NPM-side flag
    // off first — one action does both instead of leaving a second manual
    // step in NPM.
    const ok = await dialog.confirm({
      title: t('monitoring.deleteProbeConfirmTitle'),
      message: p.npm_proxy_host_id
        ? t('monitoring.deleteProbeConfirmMessageNpm', { name: p.name, domain: p.npm_proxy_host_domain })
        : t('monitoring.deleteProbeConfirmMessagePlain', { name: p.name }),
      okLabel: t('monitoring.deleteButton'),
      destructive: true,
    })
    if (!ok) return
    try {
      if (p.npm_proxy_host_id) {
        await npmApi.updateProxyHost(p.npm_proxy_host_id, { uptime_monitoring_enabled: false })
      }
      await api.deleteUptimeProbe(p.id)
      await fetchProbes()
    } catch (e: unknown) {
      error.value = getApiErrorMessage(e, t('monitoring.deleteFailedError'))
    }
  }

  onMounted(() => { void fetchProbes() })

  return {
    REFRESH_SEC,
    autoRefresh,
    lastUpdatedAt,
    error,
    probes,
    loadingProbes,
    probeStats,
    probeHistory,
    checkingProbeId,
    downCount,
    probeBadge,
    probeStatusLabel,
    uptimeBadgeClass,
    checkProbeNow,
    probeModalOpen,
    savingProbe,
    probeFormError,
    probeForm,
    openCreateProbe,
    openEditProbe,
    closeProbeModal,
    saveProbe,
    confirmDeleteProbe,
  }
}
