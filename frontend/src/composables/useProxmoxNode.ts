import { ref, computed, shallowRef, watch, onMounted, onUnmounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import api from '../api'
import { getApiErrorMessage } from '../api/client'
import { useProxmoxGuestActions, type GuestPowerAction } from './useProxmoxGuestActions'
import { useConfirmDialog } from './useConfirmDialog'
import type { ProxmoxBackupJob, ProxmoxBackupRun, ProxmoxNode, ProxmoxGuest, ProxmoxTask } from '../types/proxmox'
import { getApexChartPalette, resolveApexChartColor } from '../utils/apexChartTheme'
import type { RRDChartSeries } from '../components/proxmox/RRDChartCard.vue'

interface RRDPoint { x: number; y: number }

interface SensorSourceCandidate { id: string; name?: string; hostname?: string; ip_address?: string }
interface LiveStatusUsage { used: number; total: number }
interface LiveStatus {
  wait: number
  swap: LiveStatusUsage
  rootfs: LiveStatusUsage
  [key: string]: unknown
}
interface LiveTask { host_name: string; module: string; action: string; target: string; status: string; output: string }
type GuestRef = Pick<ProxmoxGuest, 'vmid' | 'name'> & Partial<ProxmoxGuest>
interface MigrateModalState {
  open: boolean
  guest: GuestRef | null
  guestType: string
  target: string
  online: boolean
  loading: boolean
  error: string
}
interface ServiceInfo { name: string; state?: string; 'active-state'?: string; desc?: string; [key: string]: unknown }
interface GuestNetwork { [key: string]: unknown }
interface TempPoint { timestamp: string; cpu_temperature?: number; fan_rpm?: number }
interface NodeRRDPoint {
  time: number
  cpu?: number | null
  memused?: number | null
  memtotal?: number | null
  iowait?: number | null
  netin?: number | null
  netout?: number | null
}

export function useProxmoxNode() {
  const { t } = useI18n()
  const route = useRoute()
  const router = useRouter()
  // Read once: an action confirmed or polled after leaving the page must keep
  // targeting the node it was started from.
  const nodeId = String(route.params.id)
  const guestActions = useProxmoxGuestActions()
  const dialog = useConfirmDialog()
  const node = ref<ProxmoxNode | null>(null)
  const loading = ref(true)
  const error = ref('')
  const tab = ref('vms')
  watch(tab, (newTab) => {
    router.replace({ query: { ...route.query, tab: newTab } })
  })

  const sensorSourceCandidates = ref<SensorSourceCandidate[]>([])
  const sensorSourceHostId = ref('')
  const sensorSourceLoading = ref(false)
  const sensorSourceSaving = ref(false)
  const sensorSourceMsg = ref('')
  const sensorSourceOk = ref(false)
  const sensorSourceHostName = computed(() =>
    node.value?.cpu_temp_source_host_name || node.value?.fan_rpm_source_host_name || ''
  )

  const nodeTempLoading = ref(false)
  const nodeTempError = ref('')
  const nodeTempChart = shallowRef<RRDChartSeries | null>(null)
  const nodeCpuTempCurrent = ref(0)

  const nodeFanLoading = ref(false)
  const nodeFanError = ref('')
  const nodeFanChart = shallowRef<RRDChartSeries | null>(null)
  const nodeFanRPMCurrent = ref(0)

  // apt refresh
  const aptRefreshing = ref(false)
  const aptRefreshMsg = ref('')
  const aptRefreshOk = ref(false)

  // peer nodes for migration target list
  const peerNodes = ref<ProxmoxNode[]>([])

  const migrateModal = ref<MigrateModalState>({
    open: false,
    guest: null,
    guestType: 'vm',
    target: '',
    online: false,
    loading: false,
    error: '',
  })

  const liveStatus = ref<LiveStatus | null>(null)
  const liveStatusLoading = ref(false)
  const lastUpdatedAt = ref<Date | null>(null)
  const liveStatusError = ref('')
  const autoRefresh = ref(true)
  const LIVE_STATUS_REFRESH_SEC = 60

  // RRD charts
  const rrdTimeframe = ref('hour')
  const rrdTimeframeToHours: Record<string, number> = {
    hour: 1,
    day: 24,
    week: 24 * 7,
    month: 24 * 30,
    year: 24 * 365,
  }
  const rrdCpuChart = shallowRef<RRDChartSeries | null>(null)
  const rrdRamChart = shallowRef<RRDChartSeries | null>(null)
  const rrdIowaitChart = shallowRef<RRDChartSeries | null>(null)
  const rrdNetChart = shallowRef<RRDChartSeries | null>(null)
  const rrdLoading = ref(false)
  const rrdError = ref('')

  const showConsole = ref(false)
  const liveTask = ref<LiveTask | null>(null)
  const activeUpid = ref<string | null>(null)
  let pollTimer: ReturnType<typeof setInterval> | null = null
  let liveStatusTimer: ReturnType<typeof setInterval> | null = null

  const guestNetworks = ref<Record<string, GuestNetwork[]>>({})
  const guestNetworksLoading = ref(false)

  async function loadGuestNetworks(): Promise<void> {
    if (guestNetworksLoading.value || Object.keys(guestNetworks.value).length > 0) return
    guestNetworksLoading.value = true
    try {
      const res = await api.getProxmoxNodeGuestNetworks(nodeId)
      guestNetworks.value = res.data ?? {}
    } catch { /* non-bloquant */ }
    finally { guestNetworksLoading.value = false }
  }

  // NPM domains routing to each guest's own IP(s), keyed by vmid — same
  // lazy/load-once-per-mount pattern as guestNetworks above.
  const guestExposure = ref<Record<string, unknown>>({})
  const guestExposureLoading = ref(false)

  async function loadGuestExposure(): Promise<void> {
    if (guestExposureLoading.value || Object.keys(guestExposure.value).length > 0) return
    guestExposureLoading.value = true
    try {
      const res = await api.getProxmoxNodeGuestExposure(nodeId)
      guestExposure.value = res.data ?? {}
    } catch { /* non-bloquant */ }
    finally { guestExposureLoading.value = false }
  }

  // services
  const services = ref<ServiceInfo[]>([])
  const servicesLoading = ref(false)
  const servicesError = ref('')
  const svcActionMsg = ref('')
  const svcActionOk = ref(false)
  const svcActionLoading = ref<Record<string, string | null>>({})

  // backups — job configs are connection-scoped (a vzdump job can target VMs
  // across several nodes of the same cluster), so backupJobs is left
  // unfiltered; backupRuns is one row per VM and does carry node_name, so
  // nodeBackupRuns below narrows it to guests actually on this node.
  const backupJobs = ref<ProxmoxBackupJob[]>([])
  const backupRuns = ref<ProxmoxBackupRun[]>([])
  const backupsLoading = ref(false)
  const backupsError = ref('')

  const nodeBackupRuns = computed(() =>
    backupRuns.value.filter((r) => r.node_name === node.value?.node_name)
  )

  const vms = computed(() => node.value?.guests?.filter((g: ProxmoxGuest) => g.guest_type === 'vm') ?? [])
  const lxcs = computed(() => node.value?.guests?.filter((g: ProxmoxGuest) => g.guest_type === 'lxc') ?? [])

  // Re-fetches only the guest statuses after a start/shutdown/reboot — a full
  // load() also re-triggers sensor/live-status/RRD/peer-node fetches and
  // flips loading back to true (full-page skeleton), which is overkill for
  // "did this one guest's status change".
  async function refreshGuests(): Promise<void> {
    try {
      const res = await api.getProxmoxNode(nodeId)
      if (node.value) node.value.guests = res.data?.guests ?? node.value.guests
    } catch {
      // best-effort; the next manual/periodic refresh will retry
    }
  }

  async function handleGuestAction(guest: ProxmoxGuest, action: GuestPowerAction): Promise<void> {
    await guestActions.performGuestAction(guest, action, refreshGuests, {
      nodeId,
      onTask: (upid) => void startPollingTask(upid, { action, label: guest.name || `#${guest.vmid}` }),
    })
  }
  const failedTaskCount = computed(() =>
    (node.value?.tasks ?? []).filter((task: ProxmoxTask) => task.status === 'stopped' && task.exit_status && task.exit_status !== 'OK').length
  )
  async function load(): Promise<void> {
    loading.value = true
    error.value = ''
    try {
      const requestedTab = String(route.query.tab || '')
      const validTabs = ['vms', 'lxc', 'storage', 'disks', 'tasks', 'backups', 'updates', 'services', 'security', 'firewall']
      if (validTabs.includes(requestedTab)) {
        tab.value = requestedTab
      }
      const res = await api.getProxmoxNode(nodeId)
      node.value = res.data
      sensorSourceHostId.value = node.value?.cpu_temp_source_host_id || node.value?.fan_rpm_source_host_id || ''
      await loadSensorSourceCandidates()
      // fire-and-forget: live status + RRD charts + peer nodes load in parallel
      void loadLiveStatus()
      void loadRRD('hour')
      void loadPeerNodes()
      // A tab restored from a ?tab= deep link (page refresh / direct link)
      // never goes through the shell's click handler (ProxmoxNodeView's
      // onTabClick) — the only other place these lazy per-tab loaders were
      // triggered from — so VMs/LXC's per-guest network/exposure info (IP,
      // domains) and the Services list silently stayed empty after a hard
      // refresh landing directly on one of those tabs. Mirror onTabClick's
      // own logic here for whichever tab was actually restored.
      if (tab.value === 'vms' || tab.value === 'lxc') { void loadGuestNetworks(); void loadGuestExposure(); void loadBackups() }
      else if (tab.value === 'services') void loadServices()
      else if (tab.value === 'backups') void loadBackups()
    } catch (e: unknown) {
      error.value = getApiErrorMessage(e, t('proxmox.genericLoadError'))
    } finally {
      loading.value = false
    }
  }

  async function loadNodeCpuTempHistory(hours: number = rrdTimeframeToHours[rrdTimeframe.value] ?? 24): Promise<void> {
    nodeTempLoading.value = true
    nodeTempError.value = ''
    nodeTempChart.value = null
    nodeCpuTempCurrent.value = 0

    try {
      const sourceHostId = sensorSourceHostId.value || node.value?.cpu_temp_source_host_id || node.value?.fan_rpm_source_host_id
      if (!sourceHostId) {
        return
      }

      const res = await api.getProxmoxNodeCpuTempHistory(nodeId, hours)
      const points = (Array.isArray(res.data) ? res.data : []).filter((p: TempPoint) => Number(p?.cpu_temperature) > 0)
      if (!points.length) {
        return
      }

      const data: RRDPoint[] = points.map((p: TempPoint) => ({ x: new Date(p.timestamp).getTime(), y: Number(p.cpu_temperature) }))
      nodeCpuTempCurrent.value = data[data.length - 1]?.y || 0
      nodeTempChart.value = [{ name: t('proxmox.temperatureSeriesLabel'), data, color: resolveApexChartColor('--tblr-red', '#d63939') }]
    } catch (e: unknown) {
      nodeTempError.value = getApiErrorMessage(e, t('proxmox.loadCpuTempError'))
    } finally {
      nodeTempLoading.value = false
    }
  }

  async function loadNodeFanRPMHistory(hours: number = rrdTimeframeToHours[rrdTimeframe.value] ?? 24): Promise<void> {
    nodeFanLoading.value = true
    nodeFanError.value = ''
    nodeFanChart.value = null
    nodeFanRPMCurrent.value = 0

    try {
      const sourceHostId = sensorSourceHostId.value || node.value?.fan_rpm_source_host_id || node.value?.cpu_temp_source_host_id
      if (!sourceHostId) {
        return
      }

      const res = await api.getProxmoxNodeFanRPMHistory(nodeId, hours)
      const points = (Array.isArray(res.data) ? res.data : []).filter((p: TempPoint) => Number(p?.fan_rpm) > 0)
      if (!points.length) {
        return
      }

      const data: RRDPoint[] = points.map((p: TempPoint) => ({ x: new Date(p.timestamp).getTime(), y: Number(p.fan_rpm) }))
      nodeFanRPMCurrent.value = data[data.length - 1]?.y || 0
      nodeFanChart.value = [{ name: 'RPM', data, color: resolveApexChartColor('--tblr-azure', '#4299e1') }]
    } catch (e: unknown) {
      nodeFanError.value = getApiErrorMessage(e, t('proxmox.loadFanRpmError'))
    } finally {
      nodeFanLoading.value = false
    }
  }

  async function loadSensorSourceCandidates(): Promise<void> {
    sensorSourceLoading.value = true
    try {
      const res = await api.getProxmoxNodeSensorSourceCandidates(nodeId)
      sensorSourceCandidates.value = Array.isArray(res.data) ? res.data : []
    } catch {
      sensorSourceCandidates.value = []
    } finally {
      sensorSourceLoading.value = false
    }
  }

  async function saveSensorSource() {
    sensorSourceSaving.value = true
    sensorSourceMsg.value = ''
    try {
      const target = sensorSourceHostId.value || null
      const res = await api.setProxmoxNodeSensorSource(nodeId, target)
      if (node.value) {
        node.value.cpu_temp_source_host_id = res.data?.cpu_temp_source_host_id || ''
        node.value.cpu_temp_source_host_name = res.data?.cpu_temp_source_host_name || ''
        node.value.fan_rpm_source_host_id = res.data?.fan_rpm_source_host_id || ''
        node.value.fan_rpm_source_host_name = res.data?.fan_rpm_source_host_name || ''
      }
      sensorSourceHostId.value = res.data?.cpu_temp_source_host_id || res.data?.fan_rpm_source_host_id || ''
      await loadSensorSourceCandidates()
      await loadNodeCpuTempHistory(rrdTimeframeToHours[rrdTimeframe.value] ?? 24)
      await loadNodeFanRPMHistory(rrdTimeframeToHours[rrdTimeframe.value] ?? 24)
      sensorSourceMsg.value = t('proxmox.sensorSourceUpdatedMessage')
      sensorSourceOk.value = true
    } catch (e: unknown) {
      sensorSourceMsg.value = getApiErrorMessage(e, t('proxmox.genericUpdateError'))
      sensorSourceOk.value = false
    } finally {
      sensorSourceSaving.value = false
      setTimeout(() => { sensorSourceMsg.value = '' }, 4000)
    }
  }

  async function loadRRD(timeframe: string = rrdTimeframe.value): Promise<void> {
    rrdTimeframe.value = timeframe
    void loadNodeCpuTempHistory(rrdTimeframeToHours[timeframe] ?? 24)
    void loadNodeFanRPMHistory(rrdTimeframeToHours[timeframe] ?? 24)
    rrdLoading.value = true
    rrdError.value = ''
    try {
      const res = await api.getProxmoxNodeRRD(nodeId, timeframe)
      buildRRDCharts(res.data ?? [])
    } catch (e: unknown) {
      rrdError.value = getApiErrorMessage(e, t('proxmox.loadMetricsError'))
      rrdCpuChart.value = null
      rrdRamChart.value = null
      rrdIowaitChart.value = null
      rrdNetChart.value = null
    } finally {
      rrdLoading.value = false
    }
  }

  function buildRRDCharts(points: NodeRRDPoint[]): void {
    const palette = getApexChartPalette()

    const cpuData: RRDPoint[] = points
      .filter((p) => p.cpu != null)
      .map((p) => ({ x: p.time * 1000, y: (p.cpu as number) * 100 }))
    rrdCpuChart.value = cpuData.length ? [{ name: 'CPU', data: cpuData, color: palette.cpu }] : null

    // RAM: memused / memtotal are raw bytes from PVE RRD (JSON keys: memused, memtotal)
    const ramData: RRDPoint[] = points
      .filter((p) => p.memused != null && p.memtotal != null && p.memtotal > 0)
      .map((p) => ({ x: p.time * 1000, y: ((p.memused as number) / (p.memtotal as number)) * 100 }))
    rrdRamChart.value = ramData.length ? [{ name: 'RAM', data: ramData, color: palette.ram }] : null

    const iowaitData: RRDPoint[] = points
      .filter((p) => p.iowait != null)
      .map((p) => ({ x: p.time * 1000, y: (p.iowait as number) * 100 }))
    rrdIowaitChart.value = iowaitData.length ? [{ name: 'IO Wait', data: iowaitData, color: palette.disk }] : null

    const rxData: RRDPoint[] = points
      .filter((p) => p.netin != null)
      .map((p) => ({ x: p.time * 1000, y: p.netin as number }))
    const txData: RRDPoint[] = points
      .filter((p) => p.netout != null)
      .map((p) => ({ x: p.time * 1000, y: p.netout as number }))
    rrdNetChart.value = (rxData.length || txData.length) ? [
      { name: t('proxmox.netInLabel'), data: rxData, color: resolveApexChartColor('--tblr-indigo', '#4263eb') },
      { name: t('proxmox.netOutLabel'), data: txData, color: resolveApexChartColor('--tblr-pink', '#d6336c') },
    ] : null
  }

  async function loadLiveStatus(): Promise<void> {
    liveStatusLoading.value = true
    liveStatusError.value = ''
    try {
      const res = await api.getProxmoxNodeStatus(nodeId)
      liveStatus.value = res.data
      lastUpdatedAt.value = new Date()
    } catch (e: unknown) {
      const status = (e as { response?: { status?: number } }).response?.status ?? ''
      liveStatusError.value = getApiErrorMessage(e, t('proxmox.liveStatusErrorTemplate', { status }))
    } finally {
      liveStatusLoading.value = false
    }
  }


  let pollResolve: (() => void) | null = null

  function stopPolling(): void {
    if (pollTimer) clearTimeout(pollTimer)
    pollTimer = null
    // Unblock any caller awaiting startPollingTask's returned promise (e.g. a
    // button's loading state) if the poll is torn down before the task
    // actually reached a terminal state (console closed, a new task started).
    if (pollResolve) {
      pollResolve()
      pollResolve = null
    }
  }

  function closeConsole(): void {
    stopPolling()
    showConsole.value = false
    liveTask.value = null
    activeUpid.value = null
  }

  // Returns a promise that resolves once the PVE task reaches a terminal
  // state (TASK OK/ERROR) — or the poll is torn down early (see stopPolling)
  // — so a caller can await the real task duration for its own loading state,
  // not just the initial dispatch. Still fire-and-forget-safe: callers that
  // don't need that (e.g. the tasks tab's "view logs" action) can ignore the
  // returned promise exactly as before.
  function startPollingTask(upid: string, { action = '', label = '' }: { action?: string; label?: string } = {}): Promise<void> {
    stopPolling()
    activeUpid.value = upid
    liveTask.value = {
      host_name: node.value?.node_name ?? '',
      module: 'proxmox',
      action: action || upid,
      target: label || '',   // short display label, not the raw UPID
      status: 'running',
      output: '',
    }
    showConsole.value = true

    return new Promise<void>((resolve) => {
      pollResolve = resolve
      const poll = async (): Promise<void> => {
        try {
          const res = await api.getProxmoxTaskLog(nodeId, upid)
          const log = res.data
          // The server reports PVE's own task state. Inferring it from a
          // "TASK OK"/"TASK ERROR" marker in the log does not work: PVE
          // paginates the log, so that marker is absent from every page but
          // the last and a finished task would poll forever.
          const done = log.finished
          const status = done
            ? (log.exit_status === 'OK' ? 'completed' : 'failed')
            : 'running'
          const body = (log.lines ?? []).map((l) => l.t).join('\n')
          const output = log.truncated
            ? `${t('proxmox.taskLogTruncated', { shown: log.lines?.length ?? 0, total: log.total })}\n\n${body}`
            : body
          if (liveTask.value) liveTask.value = { ...liveTask.value, output, status }
          if (!done) {
            pollTimer = setTimeout(poll, 2000)
          } else if (pollResolve) {
            pollResolve = null
            resolve()
          }
        } catch {
          pollTimer = setTimeout(poll, 3000)
        }
      }
      void poll()
    })
  }

  async function triggerAptRefresh(): Promise<void> {
    aptRefreshing.value = true
    aptRefreshMsg.value = ''
    try {
      const res = await api.refreshProxmoxNodeApt(nodeId)
      const upid = res.data?.upid
      aptRefreshMsg.value = upid ? t('proxmox.taskLaunchedLogsMessage') : (res.data?.message || t('proxmox.taskLaunchedMessage'))
      aptRefreshOk.value = true
      if (upid) void startPollingTask(upid, { action: 'apt update' })
    } catch (e: unknown) {
      aptRefreshMsg.value = getApiErrorMessage(e, t('proxmox.aptUpdateLaunchError'))
      aptRefreshOk.value = false
    } finally {
      aptRefreshing.value = false
      setTimeout(() => { aptRefreshMsg.value = '' }, 6000)
    }
  }

  async function loadServices(): Promise<void> {
    if (servicesLoading.value || services.value.length > 0) return
    servicesLoading.value = true
    servicesError.value = ''
    try {
      const res = await api.getProxmoxNodeServices(nodeId)
      services.value = res.data ?? []
    } catch (e: unknown) {
      servicesError.value = getApiErrorMessage(e, t('proxmox.loadServicesError'))
    } finally {
      servicesLoading.value = false
    }
  }

  async function loadBackups(): Promise<void> {
    if (backupsLoading.value || backupJobs.value.length > 0 || backupRuns.value.length > 0) return
    backupsLoading.value = true
    backupsError.value = ''
    try {
      const connectionId = node.value?.connection_id
      const [jobsRes, runsRes] = await Promise.all([
        api.getProxmoxBackupJobs(connectionId),
        api.getProxmoxBackupRuns(connectionId),
      ])
      backupJobs.value = jobsRes.data ?? []
      backupRuns.value = runsRes.data ?? []
    } catch (e: unknown) {
      backupsError.value = getApiErrorMessage(e, t('proxmox.loadBackupsError'))
    } finally {
      backupsLoading.value = false
    }
  }

  async function svcAction(name: string, action: string): Promise<void> {
    if (action !== 'start') {
      const titles: Record<string, string> = {
        stop: t('proxmox.stopAriaLabel'),
        restart: t('proxmox.restartAriaLabel'),
        reload: t('proxmox.reloadAriaLabel'),
      }
      const ok = await dialog.confirm({
        title: titles[action] ?? action,
        message: t('proxmox.serviceActionConfirmMessage', { action, name, node: node.value?.node_name ?? nodeId }),
        variant: action === 'stop' ? 'danger' : 'warning',
      })
      if (!ok) return
    }
    svcActionMsg.value = ''
    svcActionLoading.value[name] = action
    try {
      const res = await api.proxmoxNodeServiceAction(nodeId, name, action)
      const upid = res.data?.upid
      svcActionMsg.value = upid
        ? t('proxmox.serviceActionLaunchedLogsMessage', { action, name })
        : t('proxmox.serviceActionLaunchedMessage', { action, name })
      svcActionOk.value = true
      if (upid) await startPollingTask(upid, { action: `service ${action}`, label: name })
      else setTimeout(() => loadServices(), 2000)
    } catch (e: unknown) {
      svcActionMsg.value = getApiErrorMessage(e, t('proxmox.serviceActionError', { action, name }))
      svcActionOk.value = false
    } finally {
      svcActionLoading.value[name] = null
    }
    setTimeout(() => { svcActionMsg.value = '' }, 6000)
  }

  async function loadPeerNodes(): Promise<void> {
    if (!node.value?.connection_id) return
    try {
      const res = await api.getProxmoxNodes(node.value.connection_id)
      peerNodes.value = (res.data ?? []).filter((n: ProxmoxNode) => n.node_name !== node.value?.node_name && n.status === 'online')
    } catch {
      peerNodes.value = []
    }
  }

  function openMigrateModal(guest: GuestRef, guestType: string = 'vm'): void {
    migrateModal.value = {
      open: true,
      guest,
      guestType,
      target: peerNodes.value[0]?.node_name ?? '',
      online: false,
      loading: false,
      error: '',
    }
  }

  async function submitMigration(): Promise<void> {
    const m = migrateModal.value
    if (!m.target || !m.guest) return
    m.loading = true
    m.error = ''
    try {
      const res = await api.migrateProxmoxGuest(nodeId, m.guest.vmid, {
        target: m.target,
        guest_type: m.guestType,
        online: m.online,
      })
      const upid = res.data?.upid
      migrateModal.value.open = false
      if (upid) {
        void startPollingTask(upid, { action: 'migrate', label: `${m.guest.name || m.guest.vmid} → ${m.target}` })
      }
    } catch (e: unknown) {
      m.error = getApiErrorMessage(e, t('proxmox.migrationLaunchError'))
    } finally {
      m.loading = false
    }
  }

  onMounted(() => {
    void load()
    liveStatusTimer = setInterval(() => { if (autoRefresh.value) void loadLiveStatus() }, LIVE_STATUS_REFRESH_SEC * 1000)
  })
  onUnmounted(() => {
    stopPolling()
    if (liveStatusTimer) clearInterval(liveStatusTimer)
  })

  return {
    node,
    loading,
    error,
    tab,
    sensorSourceCandidates,
    sensorSourceHostId,
    sensorSourceLoading,
    sensorSourceSaving,
    sensorSourceMsg,
    sensorSourceOk,
    sensorSourceHostName,
    saveSensorSource,
    nodeTempLoading,
    nodeTempError,
    nodeTempChart,
    nodeCpuTempCurrent,
    nodeFanLoading,
    nodeFanError,
    nodeFanChart,
    nodeFanRPMCurrent,
    aptRefreshing,
    aptRefreshMsg,
    aptRefreshOk,
    triggerAptRefresh,
    peerNodes,
    migrateModal,
    openMigrateModal,
    submitMigration,
    liveStatus,
    liveStatusLoading,
    lastUpdatedAt,
    liveStatusError,
    autoRefresh,
    LIVE_STATUS_REFRESH_SEC,
    rrdTimeframe,
    rrdCpuChart,
    rrdRamChart,
    rrdIowaitChart,
    rrdNetChart,
    rrdLoading,
    rrdError,
    loadRRD,
    showConsole,
    liveTask,
    activeUpid,
    closeConsole,
    startPollingTask,
    guestNetworks,
    guestNetworksLoading,
    loadGuestNetworks,
    guestExposure,
    guestExposureLoading,
    loadGuestExposure,
    services,
    servicesLoading,
    servicesError,
    svcActionMsg,
    svcActionOk,
    svcActionLoading,
    loadServices,
    svcAction,
    backupJobs,
    backupRuns,
    nodeBackupRuns,
    backupsLoading,
    backupsError,
    loadBackups,
    vms,
    lxcs,
    failedTaskCount,
    guestActionLoading: guestActions.actionLoading,
    handleGuestAction,
  }
}
