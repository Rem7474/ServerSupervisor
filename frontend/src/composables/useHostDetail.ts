import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import apiClient, { getApiErrorMessage } from '../api'
import { useHostCommandConsole } from './useHostCommandConsole'
import { useCommandStream } from './useCommandStream'
import { usePendingCommand } from './usePendingCommand'
import { useConfirmDialog } from './useConfirmDialog'
import { useWebSocket } from './useWebSocket'
import type { WSHostSnapshot } from '../types/ws'
import { confirmAptCommand } from '../utils/aptConfirm'
import { repositoryFixLabel, repositoryFixMessage } from '../utils/aptRepositories'
import type { AptRepositoryProblem } from '../types/generated'
import { i18n } from '../i18n'
import { formatBytes } from '../utils/formatters'
import { can } from '../shared/auth'

// AnyRecord is the raw shape of an untyped JSON payload received over WebSocket
// or HTTP. The composable keeps it loose because the consuming components
// (HostDockerTab, HostAptTab, HostTimelineTab, …) narrow via their own typed
// props (Container, VersionComparison, Command, UURun, UUForm) — bridged with
// `as any` casts at template boundaries. Tightening here would require
// matching every downstream prop shape; that's a follow-up refactor.
// eslint-disable-next-line @typescript-eslint/no-explicit-any -- intentional, documented display-layer shim (see comment above)
type AnyRecord = Record<string, any>

function asString(value: unknown, fallback = ''): string {
  return typeof value === 'string' ? value : value == null ? fallback : String(value)
}

function asNumber(value: unknown, fallback = 0): number {
  if (typeof value === 'number' && Number.isFinite(value)) return value
  if (typeof value === 'string' && value.trim() !== '') {
    const parsed = Number(value)
    if (Number.isFinite(parsed)) return parsed
  }
  return fallback
}

function asRecord(value: unknown): AnyRecord | null {
  return value && typeof value === 'object' && !Array.isArray(value) ? (value as AnyRecord) : null
}

function asRecordArray(value: unknown): AnyRecord[] {
  return Array.isArray(value) ? (value as AnyRecord[]) : []
}

export function useHostDetail() {
  const route = useRoute()
  const router = useRouter()
  const hostId = String(route.params.id)

  const dialog = useConfirmDialog()
  const canRunApt = computed(() => can('apt.run', { hostId }))

  const requestedTab = typeof route.query.tab === 'string' ? route.query.tab : 'overview'
  const activeTab = ref<string>(requestedTab)

  watch(activeTab, (tab) => {
    router.replace({ query: { ...route.query, tab } })
  })
  const isEditing = ref(false)
  const tasksCount = ref(0)
  const customTasksCount = ref(0)
  const aptCmdLoading = ref('')
  const agentUpdateLoading = ref(false)

  const host = ref<AnyRecord | null>(null)
  const metrics = ref<AnyRecord | null>(null)
  const metricsUpdatedAt = ref(0)
  const containers = ref<AnyRecord[]>([])
  const versionComparisons = ref<AnyRecord[]>([])
  const aptStatus = ref<AnyRecord | null>(null)
  const cmdHistory = ref<AnyRecord[]>([])
  const diskMetrics = ref<AnyRecord | null>(null)
  const diskHealth = ref<AnyRecord | null>(null)
  const networkFlows = ref<AnyRecord | null>(null)
  const latestAgentVersion = ref('')

  const uuStatus = ref<AnyRecord | null>(null)
  const uuRuns = ref<AnyRecord[] | null>(null)
  const uuLoading = ref('')
  const uuForm = ref<AnyRecord | null>(null)
  const uuFormSyncedSnapshot = ref<string | null>(null)

  const proxmoxLink = ref<AnyRecord | null>(null)
  const linkSaving = ref(false)

  // Overview tab: this host's own active incidents, so a link arriving here
  // (from an alert email/ntfy push, or just browsing) doesn't have to guess
  // "why am I here" — AlertsView links back the same way via
  // AlertIncidentList's notificationRoute(). No dedicated host filter exists
  // on GET /notifications, so this filters client-side over a bounded fetch.
  const hostActiveIncidents = ref<AnyRecord[]>([])
  const incidentsLoading = ref(false)

  async function loadHostIncidents(): Promise<void> {
    incidentsLoading.value = true
    try {
      const res = await apiClient.getNotifications({ status: 'active', limit: 100 })
      const all = (res.data?.notifications || []) as AnyRecord[]
      hostActiveIncidents.value = all.filter((n) => asString(n.host_id) === hostId)
    } catch {
      hostActiveIncidents.value = []
    } finally {
      incidentsLoading.value = false
    }
  }

  const effectiveMetrics = computed(() => {
    const m = metrics.value
    const link = proxmoxLink.value
    if (!m || !link || asString(link.status) !== 'confirmed') return m

    const src = asString(link.metrics_source, 'auto')
    const memAlloc = asNumber(link.mem_alloc, 0)
    const useProxmox = src === 'proxmox' || (src === 'auto' && memAlloc > 0)

    if (!useProxmox) return m

    const cpuPct = asNumber(link.cpu_usage, 0) * 100
    const memUsed = asNumber(link.mem_usage, 0)
    const memTotal = memAlloc
    return {
      ...m,
      cpu_usage_percent: cpuPct,
      // cpu_cores otherwise keeps whatever the agent last reported — stale or
      // 0 once metrics_source=proxmox tells the agent to stop sending metrics
      // entirely (skip_metrics). cpu_alloc is a float (LXC can have fractional
      // vCPU limits); rounded since the CORES display expects a whole number.
      cpu_cores: Math.round(asNumber(link.cpu_alloc, 0)),
      memory_used: memUsed,
      memory_total: memTotal,
      memory_percent: memTotal > 0 ? (memUsed / memTotal) * 100 : 0,
    }
  })

  const effectiveMetricsSource = computed(() => {
    const link = proxmoxLink.value
    if (!link || asString(link.status) !== 'confirmed') return 'agent'
    const src = asString(link.metrics_source, 'auto')
    if (src === 'proxmox') return 'proxmox'
    if (src === 'auto' && asNumber(link.mem_alloc, 0) > 0) return 'proxmox'
    return 'agent'
  })
  const showLinkForm = ref(false)
  const showLinkButton = ref(false)
  const linkCandidates = ref<AnyRecord[]>([])
  const linkCandidatesLoading = ref(false)
  const selectedCandidate = ref('')

  const { liveCommand, showConsole, openCommand: _openCommand, closeConsole, updateCommand } = useHostCommandConsole()
  const { openCommandStream, closeStream } = useCommandStream()
  const pendingCommand = usePendingCommand()

  function syncUUFormFromStatus(status: AnyRecord | null): void {
    if (!status) return
    const cfg = (status.config ?? {}) as Record<string, unknown>
    const next = {
      enabled: status.enabled ?? false,
      config: {
        security_only: cfg.security_only ?? true,
        auto_reboot: cfg.auto_reboot ?? false,
        auto_reboot_time: cfg.auto_reboot_time ?? '02:00',
        remove_unused: cfg.remove_unused ?? false,
      },
    }
    uuForm.value = next
    uuFormSyncedSnapshot.value = JSON.stringify(next)
  }

  // True when the form still matches the last value it was synced from — i.e. the user
  // hasn't started editing it yet, so it's safe to overwrite with a fresher live status
  // without clobbering an in-progress edit.
  function isUUFormUntouched(): boolean {
    if (!uuForm.value) return true
    return uuFormSyncedSnapshot.value === JSON.stringify(uuForm.value)
  }

  function openCommand(rawCmd: AnyRecord) {
    _openCommand({ ...rawCmd, host_name: host.value?.hostname })
  }

  function openUULog(run: AnyRecord) {
    if (!run || !run.log_snippet) return
    openCommand({
      id: '',
      module: 'apt',
      action: 'unattended-upgrades',
      target: 'run',
      status: run.had_error ? 'failed' : 'completed',
      output: run.log_snippet,
      created_at: run.run_at,
      host_id: hostId,
    })
  }

  function connectStream(commandId: string) {
    openCommandStream(commandId, {
      onInit: (p: AnyRecord) => {
        const current = liveCommand.value
        if (!current) return
        updateCommand({ ...current, status: asString(p.status, current.status), output: asString(p.output) })
        nextTick(() => {})
      },
      onChunk: (p: AnyRecord) => {
        const current = liveCommand.value
        if (!current) return
        updateCommand({ ...current, output: (current.output || '') + asString(p.chunk) })
      },
      onStatus: (p: AnyRecord) => {
        const current = liveCommand.value
        if (!current) return
        const nextStatus = asString(p.status, current.status)
        updateCommand({ ...current, status: nextStatus })
        if (nextStatus === 'completed' || nextStatus === 'failed') {
          void loadCmdHistoryRefresh()
          if (current.module === 'apt') {
            const action = asString(current.action)
            if (['install_uu', 'configure_uu', 'toggle_uu', 'run_uu'].includes(action)) {
              void loadUUData()
            }
          }
        }
      },
    })
  }

  watch(
    () => liveCommand.value?.id,
    (id: string | number | undefined) => {
      if (!id || !showConsole.value) return
      connectStream(String(id))
    }
  )

  watch(showConsole, (show) => {
    if (!show) {
      closeStream()
    } else if (liveCommand.value?.id) {
      connectStream(String(liveCommand.value.id))
    }
  })

  function closeConsoleAndStream() {
    closeStream()
    closeConsole()
  }

  function clearConsoleOutput() {
    if (liveCommand.value) updateCommand({ ...liveCommand.value, output: '' })
  }

  const { wsStatus, wsError, retryCount, reconnect } = useWebSocket<WSHostSnapshot>(
    `/api/v1/ws/hosts/${hostId}`,
    (payload) => {
      if (payload.type !== 'host_detail') return
      host.value = asRecord(payload.host)
      metrics.value = asRecord(payload.metrics)
      metricsUpdatedAt.value = Date.now()
      containers.value = asRecordArray(payload.containers)
      versionComparisons.value = asRecordArray(payload.version_comparisons)
      aptStatus.value = asRecord(payload.apt_status)
      if ('uu_status' in payload) {
        uuStatus.value = asRecord(payload.uu_status)
        // The "Activé" badge always reflects uuStatus (assigned above, live). Only
        // re-sync the editable form when the user hasn't started editing it, so the
        // badge and the toggle can't drift apart, but an in-progress edit survives a
        // live update.
        if (isUUFormUntouched()) {
          syncUUFormFromStatus(uuStatus.value)
        }
      }
      if ('uu_runs' in payload) {
        uuRuns.value = asRecordArray(payload.uu_runs)
      }
      if ('proxmox_link' in payload) {
        proxmoxLink.value = asRecord(payload.proxmox_link)
      }
    },
    { debounceMs: 200 }
  )

  async function sendAptCmd(command: string) {
    const label = host.value?.hostname || hostId
    const confirmed = await confirmAptCommand(command, label, 1, host.value?.status === 'offline' ? [label] : [])
    if (!confirmed) return

    aptCmdLoading.value = command
    try {
      const response = await apiClient.sendAptCommand([hostId], command)
      if (response.data?.commands?.length > 0) {
        const cmd = response.data.commands[0]
        if (cmd.command_id) {
          openCommand({ id: cmd.command_id, module: 'apt', action: command, status: 'pending', output: '' })
          await pendingCommand.track(cmd.command_id)
        }
      }
    } catch (e: unknown) {
      await dialog.confirm({
        title: i18n.global.t('common.errorTitle'),
        message: getApiErrorMessage(e),
        variant: 'danger',
      })
    } finally {
      aptCmdLoading.value = ''
    }
  }

  async function fixAptRepository(problem: AptRepositoryProblem) {
    const confirmed = await dialog.confirm({
      title: repositoryFixLabel(problem),
      message: repositoryFixMessage(problem),
      variant: problem.fix === 'disable' ? 'danger' : 'warning',
    })
    if (!confirmed) return

    aptCmdLoading.value = `fix:${problem.id}`
    try {
      const { data } = await apiClient.fixAptRepository(hostId, problem.id, problem.fix ?? '')
      if (data?.command_id) {
        openCommand({ id: data.command_id, module: 'apt', action: 'repair_repository', status: 'pending', output: '' })
        await pendingCommand.track(data.command_id)
      }
    } catch (e: unknown) {
      await dialog.confirm({ title: i18n.global.t('common.errorTitle'), message: getApiErrorMessage(e), variant: 'danger' })
    } finally {
      aptCmdLoading.value = ''
    }
  }

  function isAgentUpToDate(version: string) {
    if (!version || !latestAgentVersion.value) return false
    return version === latestAgentVersion.value
  }

  const canUpdateAgent = computed(() => {
    const version = asString(host.value?.agent_version)
    return can('hosts.agent.update', { hostId }) && !!version && !!latestAgentVersion.value && !isAgentUpToDate(version)
  })

  async function loadComplete() {
    try {
      const res = await apiClient.getHostComplete(hostId)
      const d = res.data
      if (d.host) host.value = d.host
      if (d.metrics) metrics.value = d.metrics
      if (d.containers) containers.value = d.containers
      if (d.apt_status) aptStatus.value = d.apt_status
      if (d.disk_metrics) diskMetrics.value = d.disk_metrics
      if (d.disk_health) diskHealth.value = d.disk_health
      if (d.network_flows) networkFlows.value = d.network_flows
      if (d.command_history) cmdHistory.value = d.command_history
      if (d.latest_agent_version) latestAgentVersion.value = d.latest_agent_version

      // A command (apt/UU/agent update) can still be running from before
      // this view last mounted — the live console's WS stream dies with
      // whatever component instance opened it (useCommandStream's
      // onUnmounted), so a fresh mount otherwise shows nothing for an
      // in-progress command until the next full data reload. Resume
      // watching it, mirroring useBackup.ts's loadBackupData() fix.
      // Guarded on showConsole so this never fires mid-way through this
      // same instance's own already-open console.
      if (!showConsole.value) {
        const latest = cmdHistory.value[0]
        if (latest?.status === 'running') {
          openCommand(latest)
        }
      }
    } catch {
      // Non-critical — WS will populate live data
    }
  }

  async function loadUUData() {
    try {
      const [statusRes, runsRes] = await Promise.all([
        apiClient.getUUStatus(hostId),
        apiClient.getUURuns(hostId),
      ])
      uuStatus.value = statusRes.data || null
      uuRuns.value = runsRes.data || []
      // Initialise the editable form from server state
      syncUUFormFromStatus(uuStatus.value)
    } catch {
      // non-critical
    }
  }

  async function handleUUInstall() {
    uuLoading.value = 'install'
    try {
      const res = await apiClient.installUU(hostId)
      const commandId = res.data?.command_id
      if (commandId) {
        openCommand({ id: commandId, module: 'apt', action: 'install_uu', status: 'pending', output: '' })
        await pendingCommand.track(commandId)
      }
    } catch (e: unknown) {
      await dialog.confirm({ title: i18n.global.t('common.errorTitle'), message: getApiErrorMessage(e), variant: 'danger' })
    } finally {
      uuLoading.value = ''
    }
  }

  async function handleUUConfigure(form: AnyRecord) {
    uuLoading.value = 'configure'
    try {
      const res = await apiClient.updateUU(hostId, form as { enabled: boolean; config: object })
      // ConfigureUU dispatches two agent commands (configure_uu, then
      // toggle_uu) and returns immediately with status "pending" — the change
      // isn't actually applied yet. Awaiting the dispatch HTTP round-trip
      // alone (the previous behaviour) cleared the spinner and reloaded from
      // the DB before the agent had run either command, so the reload just
      // wrote the still-stale server state straight back over the form the
      // user had just edited — the toggle/labels "reverting". Track both
      // commands to their real terminal state first (standalone, no console
      // popup — see usePendingCommand's doc comment), same as
      // handleUUInstall/handleUURunNow already do.
      const commandIds = (res.data?.command_ids ?? []) as string[]
      await Promise.all(commandIds.map((id) => pendingCommand.track(id)))
      await loadUUData()
    } catch (e: unknown) {
      await dialog.confirm({ title: i18n.global.t('common.errorTitle'), message: getApiErrorMessage(e), variant: 'danger' })
    } finally {
      uuLoading.value = ''
    }
  }

  async function handleUURunNow() {
    uuLoading.value = 'run'
    try {
      const res = await apiClient.runUUNow(hostId)
      const commandId = res.data?.command_id
      if (commandId) {
        openCommand({ id: commandId, module: 'apt', action: 'run_uu', status: 'pending', output: '' })
        await pendingCommand.track(commandId)
      }
    } catch (e: unknown) {
      await dialog.confirm({ title: i18n.global.t('common.errorTitle'), message: getApiErrorMessage(e), variant: 'danger' })
    } finally {
      uuLoading.value = ''
    }
  }

  async function loadCmdHistoryRefresh() {
    try {
      const res = await apiClient.getHostCommandHistory(hostId)
      cmdHistory.value = res.data?.commands || []
    } catch {
      cmdHistory.value = []
    }
  }

  async function deleteHost() {
    const requiredText = asString(host.value?.hostname) || asString(host.value?.name) || undefined
    const confirmed = await dialog.confirm({
      title: i18n.global.t('host.deleteHostConfirmTitle'),
      message: i18n.global.t('host.deleteHostConfirmMessage'),
      variant: 'danger',
      requiredText,
    })

    if (!confirmed) return

    try {
      await apiClient.deleteHost(hostId)
      router.push('/')
    } catch (e: unknown) {
      await dialog.confirm({
        title: i18n.global.t('common.errorTitle'),
        message: getApiErrorMessage(e),
        variant: 'danger',
      })
    }
  }

  async function sendAgentUpdate() {
    if (!canUpdateAgent.value) return

    const version = asString(latestAgentVersion.value)
    const confirmed = await dialog.confirm({
      title: i18n.global.t('host.agentUpdateConfirmTitle'),
      message: i18n.global.t('host.agentUpdateConfirmMessage', { version, host: String(host.value?.hostname || host.value?.name || hostId) }),
      variant: 'warning',
    })

    if (!confirmed) return

    agentUpdateLoading.value = true
    try {
      const response = await apiClient.updateHostAgent(hostId)
      const commandId = response.data?.command_id
      if (commandId) {
        openCommand({
          id: commandId,
          module: 'agent',
          action: 'update',
          status: 'pending',
          output: '',
        })
        await pendingCommand.track(commandId)
      }
    } catch (e: unknown) {
      await dialog.confirm({
        title: i18n.global.t('common.errorTitle'),
        message: getApiErrorMessage(e),
        variant: 'danger',
      })
    } finally {
      agentUpdateLoading.value = false
    }
  }

  async function loadProxmoxLink() {
    try {
      const res = await apiClient.getHostProxmoxLink(hostId)
      proxmoxLink.value = asRecord(res.data)
      if (!proxmoxLink.value) {
        const cands = await apiClient.getHostProxmoxCandidates(hostId).catch(() => ({ data: [] }))
        showLinkButton.value = (cands.data?.length ?? 0) > 0
      }
    } catch {
      proxmoxLink.value = null
      showLinkButton.value = false
    }
  }

  async function confirmLink() {
    if (!proxmoxLink.value) return
    const linkId = asString(proxmoxLink.value.id)
    if (!linkId) return
    linkSaving.value = true
    try {
      const res = await apiClient.updateProxmoxLink(linkId, { status: 'confirmed' })
      proxmoxLink.value = asRecord(res.data)
    } finally {
      linkSaving.value = false
    }
  }

  async function ignoreLink() {
    if (!proxmoxLink.value) return
    const linkId = asString(proxmoxLink.value.id)
    if (!linkId) return
    linkSaving.value = true
    try {
      await apiClient.updateProxmoxLink(linkId, { status: 'ignored' })
      proxmoxLink.value = null
      showLinkButton.value = true
    } finally {
      linkSaving.value = false
    }
  }

  async function changeMetricsSource(source: 'agent' | 'proxmox' | 'auto') {
    if (!proxmoxLink.value) return
    const linkId = asString(proxmoxLink.value.id)
    if (!linkId) return
    linkSaving.value = true
    try {
      const res = await apiClient.updateProxmoxLink(linkId, { metrics_source: source })
      proxmoxLink.value = asRecord(res.data)
    } finally {
      linkSaving.value = false
    }
  }

  async function deleteLink() {
    if (!proxmoxLink.value) return
    const linkId = asString(proxmoxLink.value.id)
    if (!linkId) return

    const confirmed = await dialog.confirm({
      title: i18n.global.t('host.deleteProxmoxLinkConfirmTitle'),
      message: i18n.global.t('host.deleteProxmoxLinkConfirmMessage'),
      variant: 'danger',
    })
    if (!confirmed) return

    linkSaving.value = true
    try {
      await apiClient.deleteProxmoxLink(linkId)
      proxmoxLink.value = null
      showLinkButton.value = true
    } finally {
      linkSaving.value = false
    }
  }

  async function openLinkForm() {
    showLinkForm.value = true
    if (linkCandidates.value.length > 0) return
    linkCandidatesLoading.value = true
    try {
      const res = await apiClient.getHostProxmoxCandidates(hostId)
      linkCandidates.value = res.data || []
    } finally {
      linkCandidatesLoading.value = false
    }
  }

  async function createManualLink() {
    if (!selectedCandidate.value) return
    linkSaving.value = true
    try {
      const res = await apiClient.createProxmoxLink({
        guest_id: selectedCandidate.value,
        host_id: hostId,
        status: 'confirmed',
        metrics_source: 'auto',
      })
      proxmoxLink.value = res.data
      showLinkForm.value = false
      showLinkButton.value = false
      selectedCandidate.value = ''
    } finally {
      linkSaving.value = false
    }
  }

  function formatBytesLink(bytes: number) {
    return formatBytes(bytes || 0)
  }

  const hostPerms = ref<AnyRecord[]>([])
  const permLoading = ref(false)
  const addPermModal = ref(false)
  const newPermUsername = ref('')
  const newPermLevel = ref('viewer')
  const permSaving = ref(false)
  const permError = ref('')
  const allUsers = ref<AnyRecord[]>([])

  const availableUsers = computed(() =>
    allUsers.value.filter((u: AnyRecord) => u.role !== 'admin' && !hostPerms.value.some((p: AnyRecord) => p.username === u.username))
  )

  async function loadHostPerms() {
    if (!can('hosts.permissions')) return
    permLoading.value = true
    try {
      const [permsRes, usersRes] = await Promise.all([apiClient.getHostPermissions(hostId), apiClient.getUsers()])
      hostPerms.value = permsRes.data || []
      allUsers.value = usersRes.data || []
    } finally {
      permLoading.value = false
    }
  }

  function openAddPermission() {
    newPermUsername.value = ''
    newPermLevel.value = 'viewer'
    permError.value = ''
    addPermModal.value = true
  }

  async function savePermission() {
    permSaving.value = true
    permError.value = ''
    try {
      await apiClient.setHostPermission(hostId, newPermUsername.value, newPermLevel.value)
      addPermModal.value = false
      await loadHostPerms()
    } catch (e: unknown) {
      permError.value = getApiErrorMessage(e, i18n.global.t('common.saveError'))
    } finally {
      permSaving.value = false
    }
  }

  async function revokePermission(username: string) {
    const confirmed = await dialog.confirm({
      title: i18n.global.t('host.revokePermissionConfirmTitle'),
      message: i18n.global.t('host.revokePermissionConfirmMessage', { username }),
      variant: 'danger',
    })
    if (!confirmed) return

    try {
      await apiClient.deleteHostPermission(hostId, username)
      await loadHostPerms()
    } catch {
      // ignore
    }
  }

  onMounted(() => {
    void loadComplete()
    void loadProxmoxLink()
    void loadHostPerms()
    void loadUUData()
    void loadHostIncidents()
  })

  return {
    hostId,
    canRunApt,
    activeTab,
    isEditing,
    tasksCount,
    customTasksCount,
    aptCmdLoading,
    agentUpdateLoading,
    host,
    containers,
    metricsUpdatedAt,
    versionComparisons,
    aptStatus,
    cmdHistory,
    diskMetrics,
    diskHealth,
    networkFlows,
    proxmoxLink,
    linkSaving,
    hostActiveIncidents,
    incidentsLoading,
    effectiveMetrics,
    effectiveMetricsSource,
    showLinkForm,
    showLinkButton,
    linkCandidates,
    linkCandidatesLoading,
    selectedCandidate,
    liveCommand,
    showConsole,
    wsStatus,
    wsError,
    retryCount,
    reconnect,
    openCommand,
    sendAptCmd,
    fixAptRepository,
    sendAgentUpdate,
    latestAgentVersion,
    isAgentUpToDate,
    canUpdateAgent,
    deleteHost,
    loadCmdHistoryRefresh,
    confirmLink,
    ignoreLink,
    changeMetricsSource,
    deleteLink,
    openLinkForm,
    createManualLink,
    closeConsoleAndStream,
    clearConsoleOutput,
    formatBytesLink,
    hostPerms,
    permLoading,
    addPermModal,
    newPermUsername,
    newPermLevel,
    permSaving,
    permError,
    availableUsers,
    openAddPermission,
    savePermission,
    revokePermission,
    uuStatus,
    uuRuns,
    uuForm,
    uuLoading,
    handleUUInstall,
    handleUUConfigure,
    handleUURunNow,
    openUULog,
  }
}
