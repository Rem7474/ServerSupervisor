import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useConfirmDialog } from './useConfirmDialog'
import { useServerPages } from './useServerPages'
import apiClient from '../api'
import { addToast } from './useGlobalToast'
import { getApiErrorMessage } from '../api/client'
import { useStatusBadge } from './useStatusBadge'
import { commandStatusLabel } from '../utils/commandStatus'
import { moduleLabel, moduleClass, remoteCommandModuleOptions } from '../utils/moduleMeta'
import { useCommandLogViewer, patchRow } from './useCommandLogViewer'
import type { RemoteCommand, RemoteCommandWithHost } from '../types/audit'
import type { AuditLog, LoginEvent } from '../types/generated'
import { AuditCategoryAlert, AuditCategoryAuth, AuditCategoryCommand, AuditCategorySettings } from '../types/generated'
import type { SecurityData } from '../components/security/AuditSecurityPanel.vue'
import { i18n } from '../i18n'
import { can } from '../shared/auth'
import { useQueryParam } from '../shared/lib/useQueryParam'

// Values imported from the generated Go consts so they can't drift from
// server/internal/models/audit.go's category keys. A function (not a static
// array) so callers re-resolve the labels on every call — a locale switch
// would otherwise leave these frozen in whichever language was active when
// this module first loaded, same reasoning as moduleMeta.ts's
// remoteCommandModuleOptions().
export function journalCategoryOptions() {
  const { t } = i18n.global
  return [
    { value: '', label: t('account.allCategoriesOption') },
    { value: AuditCategoryAlert, label: t('account.alertsCategory') },
    { value: AuditCategoryAuth, label: t('account.authCategory') },
    { value: AuditCategorySettings, label: t('account.settingsCategory') },
    { value: AuditCategoryCommand, label: t('account.commandsTab') },
  ]
}

// Backs AuditLogsView.vue (command history + admin connexions/security tabs).
// NOTE: this file previously held a small, unused `fetchAuditLogs` scaffold
// (GET /v1/audit/logs via apiClient.getAuditLogs) with no callers anywhere in
// the app — it predates AuditLogsView.vue's actual data needs (command
// history + login/security admin endpoints) and has been replaced below.
export function useAuditLogs() {
  const { t } = useI18n()
  const { getStatusBadgeClass } = useStatusBadge()

  const route = useRoute()
  const router = useRouter()
  const canViewCommands = computed(() => can('commands.read'))
  const moduleFilterOptions = computed(() => remoteCommandModuleOptions())
  const journalCategoryFilterOptions = computed(() => journalCategoryOptions())

  function resolveTab(raw: unknown): 'commands' | 'logins' | 'audit-log' {
    const val = Array.isArray(raw) ? raw[0] : raw
    if (val === 'logins' && can('audit.read')) return 'logins'
    if (val === 'audit-log' && can('audit.read')) return 'audit-log'
    return 'commands'
  }

  const activeTab = ref<string>(resolveTab(route.query.tab))

  watch(activeTab, (tab) => {
    if (route.query.tab !== tab) {
      router.replace({ query: { ...route.query, tab } })
    }
  })

  watch(
    () => route.query.tab,
    (nextTab) => {
      const target = resolveTab(nextTab)
      if (target === activeTab.value) return
      if (target === 'logins') void switchToConnexions()
      else if (target === 'audit-log') void switchToJournal()
      else void switchToCommandes()
    }
  )

  // ── Commands history ─────────────────────────────────────────────────────────
  const cmdsLimit = 50
  const cmdSearch = useQueryParam<string>('q', '')
  const cmdStatusFilter = useQueryParam<string>('status', '')
  const cmdModuleFilter = useQueryParam<string>('module', '')
  const cmdSortBy = ref('created_at')
  const cmdSortDir = ref('desc')
  const lastCmdFetchAt = ref(0)

  function cmdFilters() {
    return {
      search: cmdSearch.value.trim() || undefined,
      module: cmdModuleFilter.value || undefined,
      status: cmdStatusFilter.value || undefined,
    }
  }

  const cmdPages = useServerPages<RemoteCommandWithHost>({
    pageSize: cmdsLimit,
    keyOf: (c) => c.id,
    filters: cmdFilters,
    read: async (page) => {
      const res = await apiClient.getCommandsHistory(page, cmdsLimit, cmdFilters())
      return { items: res.data?.commands || [], total: res.data?.total || 0 }
    },
    onError: (_, step) => {
      if (step === 'more') addToast(t('common.loadError'), 'error')
      else cmds.value = []
    },
  })
  const { rows: cmds, page: cmdsPage, loading: cmdsLoading, totalPages: totalCmdsPages } = cmdPages
  const cmdsTotal = computed(() => cmdPages.total.value ?? 0)

  // Client-side sort only (server already returns filtered+paginated, just re-sort current page)
  const sortedCmds = computed(() => {
    const arr = [...cmds.value]
    const dir = cmdSortDir.value === 'asc' ? 1 : -1
    arr.sort((a, b) => {
      const key = cmdSortBy.value
      if (key === 'created_at') {
        const av = new Date(a.created_at || 0).getTime()
        const bv = new Date(b.created_at || 0).getTime()
        return (av < bv ? -1 : av > bv ? 1 : 0) * dir
      }
      const av = key === 'command' ? cmdLabel(a) : ((a as unknown as Record<string, unknown>)[key] || '')
      const bv = key === 'command' ? cmdLabel(b) : ((b as unknown as Record<string, unknown>)[key] || '')
      return String(av).toLowerCase().localeCompare(String(bv).toLowerCase()) * dir
    })
    return arr
  })

  const hasActiveCommands = computed(() =>
    cmds.value.some((c) => c.status === 'pending' || c.status === 'running')
  )

  function toggleCmdSort(key: string): void {
    if (cmdSortBy.value === key) {
      cmdSortDir.value = cmdSortDir.value === 'asc' ? 'desc' : 'asc'
      return
    }
    cmdSortBy.value = key
    cmdSortDir.value = key === 'created_at' ? 'desc' : 'asc'
  }

  // The order applies to the rows that are loaded: another one starts again.
  watch([cmdSortBy, cmdSortDir], () => {
    if (cmdPages.isPhone.value && cmds.value.length > cmdsLimit) void fetchCmds()
  })

  let searchDebounceTimer: ReturnType<typeof setTimeout> | null = null
  function onSearchUpdate(val: string): void {
    cmdSearch.value = val
    if (searchDebounceTimer) clearTimeout(searchDebounceTimer)
    searchDebounceTimer = setTimeout(() => { void fetchCmds() }, 350)
  }

  function onFilterChange(): void {
    void fetchCmds()
  }

  const cancellingId = ref<string | null>(null)
  let auditPollTimer: ReturnType<typeof setInterval> | null = null

  // Keeps the command list row in step with the console while it streams.
  function syncCmdInList(commandId: string, status: string, output?: string): void {
    patchRow(cmds, (c) => c.id === commandId, { status, ...(output ? { output } : {}) })
  }

  const {
    selected: selectedCmd,
    visible: showLogViewer,
    show: showCommand,
    close: closeLogViewer,
  } = useCommandLogViewer<RemoteCommand>({ onStatus: syncCmdInList })

  // ── Connexions (admin) ───────────────────────────────────────────────────────
  const connexionsLimit = 50
  const security = ref<SecurityData>({ stats: null, blocked_ips: [], top_failed_ips: [] })
  const lastConnFetchAt = ref(0)

  const connexionPages = useServerPages<LoginEvent>({
    pageSize: connexionsLimit,
    keyOf: (e) => e.id,
    read: async (page) => {
      const res = await apiClient.getLoginEventsAdmin(page, connexionsLimit)
      return { items: res.data?.events || [], total: res.data?.total || 0 }
    },
    onError: (_, step) => {
      if (step === 'more') {
        addToast(t('common.loadError'), 'error')
        return
      }
      connexions.value = []
      connexionPages.total.value = 0
    },
  })
  const {
    rows: connexions, page: connexionsPage, loading: connexionsLoading, totalPages: totalConnexionsPages,
  } = connexionPages
  const connexionsTotal = computed(() => connexionPages.total.value ?? 0)

  const dialog = useConfirmDialog()
  const secPeriodOptions = computed(() => [
    { hours: 24, label: '24h' },
    { hours: 168, label: t('account.sevenDaysLabel') },
    { hours: 720, label: t('account.thirtyDaysLabel') },
  ])
  const securityPeriod = ref(24)
  const securityPeriodLabel = computed(() => secPeriodOptions.value.find((p) => p.hours === securityPeriod.value)?.label ?? '24h')
  const unblockingIP = ref('')

  function statusLabel(status: string): string {
    return commandStatusLabel(status)
  }

  function cmdLabel(cmd: RemoteCommand): string {
    const parts = [cmd.action]
    if (cmd.target) parts.push(cmd.target)
    return parts.filter(Boolean).join(' ')
  }

  function formatDuration(startedAt: string | null | undefined, endedAt: string | null | undefined): string {
    if (!startedAt || !endedAt) return '—'
    const diff = Math.max(0, Math.round((new Date(endedAt).getTime() - new Date(startedAt).getTime()) / 1000))
    if (diff < 60) return `${diff}s`
    const m = Math.floor(diff / 60), s = diff % 60
    return s > 0 ? `${m}m ${s}s` : `${m}m`
  }

  function statusClass(status: string | undefined): string {
    return getStatusBadgeClass(status, 'badge bg-warning-lt text-warning')
  }

  // Re-opening the selected row only brings the console back; it keeps
  // following the stream it already has.
  function openLogViewer(cmd: RemoteCommand): void {
    if (selectedCmd.value?.id === cmd.id) {
      showLogViewer.value = true
      return
    }
    showCommand(cmd)
  }

  // ── Data fetching ─────────────────────────────────────────────────────────────
  async function afterCmdRead(read: Promise<boolean>): Promise<void> {
    if (!await read) return
    lastCmdFetchAt.value = Date.now()
    await reconcileCommandStatuses()
  }

  const fetchCmds = (page = 1): Promise<void> => afterCmdRead(cmdPages.load(page))
  const refreshCmds = (): Promise<void> => afterCmdRead(cmdPages.refresh())
  const moreCmds = async (): Promise<void> => {
    if (await cmdPages.more()) await reconcileCommandStatuses()
  }

  async function reconcileCommandStatuses(): Promise<void> {
    const ids: string[] = []
    for (const c of cmds.value) {
      if (c.status === 'pending' || c.status === 'running') {
        ids.push(c.id)
      }
    }
    if (selectedCmd.value?.id && !ids.includes(selectedCmd.value.id)) {
      ids.push(selectedCmd.value.id)
    }
    if (!ids.length) return

    const snapshots = await Promise.allSettled(ids.map((id) => apiClient.getCommandStatus(id)))
    if (!snapshots.length) return

    const patchById: Record<string, RemoteCommand> = {}
    snapshots.forEach((result, idx) => {
      if (result.status !== 'fulfilled') return
      const cmd = result.value?.data
      if (!cmd?.id) return
      patchById[ids[idx]] = cmd
    })

    if (!Object.keys(patchById).length) return

    cmds.value = cmds.value.map((c) => {
      const snap = patchById[c.id]
      if (!snap) return c
      const isActive = snap.status === 'running' || snap.status === 'pending'
      return {
        ...c,
        status: snap.status || c.status,
        // Don't overwrite streamed output with empty DB value while command is active
        output: isActive ? c.output : (snap.output ?? c.output),
        started_at: snap.started_at || c.started_at,
        ended_at: snap.ended_at || c.ended_at,
      }
    })

    const current = selectedCmd.value
    if (current?.id && patchById[current.id]) {
      const snap = patchById[current.id]
      const isActive = snap.status === 'running' || snap.status === 'pending'
      selectedCmd.value = {
        ...current,
        ...snap,
        // Preserve streamed output accumulated from WebSocket while command is still active
        output: isActive ? current.output : (snap.output ?? current.output),
      }
    }
  }

  async function fetchSecuritySummary(): Promise<void> {
    try {
      const res = await apiClient.getSecuritySummary(securityPeriod.value)
      security.value = res.data || { stats: null, blocked_ips: [], top_failed_ips: [] }
    } catch {
      security.value = { stats: null, blocked_ips: [], top_failed_ips: [] }
    }
  }

  async function fetchConnexions(events: Promise<boolean>): Promise<void> {
    await Promise.all([events, fetchSecuritySummary()])
    lastConnFetchAt.value = Date.now()
  }

  async function switchToCommandes(): Promise<void> {
    activeTab.value = 'commands'
    if (!cmdPages.loaded.value) await fetchCmds()
  }

  async function switchToConnexions(): Promise<void> {
    if (!can('audit.read')) {
      await switchToCommandes()
      return
    }
    activeTab.value = 'logins'
    if (!connexionPages.loaded.value) await fetchConnexions(connexionPages.load())
  }

  // ── Journal d'audit (raw audit_logs, admin only) ────────────────────────────────
  const journalLimit = 50
  const journalExporting = ref(false)
  const journalCategoryFilter = useQueryParam<string>('category', '')
  const journalFrom = useQueryParam<string>('from', '')
  const journalTo = useQueryParam<string>('to', '')

  function journalFilters() {
    return {
      category: journalCategoryFilter.value || undefined,
      from: journalFrom.value || undefined,
      to: journalTo.value || undefined,
    }
  }

  // No total count from the API (GetAuditLogs doesn't run a COUNT): a full
  // page means there might be more.
  const journalPages = useServerPages<AuditLog>({
    pageSize: journalLimit,
    keyOf: (log) => log.id,
    filters: journalFilters,
    read: async (page) => {
      const res = await apiClient.getAuditLogs(page, journalLimit, journalFilters())
      return { items: res.data?.logs || [] }
    },
    onError: (err) => addToast(getApiErrorMessage(err, t('account.couldNotLoadJournalError')), 'error'),
  })
  const { rows: journalLogs, page: journalPage, loading: journalLoading, hasMore: journalHasMore } = journalPages

  async function switchToJournal(): Promise<void> {
    if (!can('audit.read')) {
      await switchToCommandes()
      return
    }
    activeTab.value = 'audit-log'
    if (!journalPages.loaded.value) await journalPages.load()
  }

  function selectJournalPage(page: number): void {
    if (page < 1 || page === journalPage.value) return
    void journalPages.load(page)
  }

  watch([journalCategoryFilter, journalFrom, journalTo], () => { void journalPages.load() })

  async function exportJournal(): Promise<void> {
    journalExporting.value = true
    try {
      const response = await apiClient.exportAuditLogs({
        category: journalCategoryFilter.value || undefined,
        from: journalFrom.value || undefined,
        to: journalTo.value || undefined,
      })
      const blob = response.data instanceof Blob ? response.data : new Blob([response.data as BlobPart], { type: 'text/csv' })
      const url = URL.createObjectURL(blob)
      const link = document.createElement('a')
      link.href = url
      link.download = `audit-logs-${new Date().toISOString().slice(0, 19).replace(/[:T]/g, '-')}.csv`
      link.click()
      setTimeout(() => URL.revokeObjectURL(url), 1000)
    } catch (err: unknown) {
      addToast(getApiErrorMessage(err, t('account.exportJournalFailedError')), 'error')
    } finally {
      journalExporting.value = false
    }
  }

  // ── Pagination ────────────────────────────────────────────────────────────────
  function selectCmdsPage(page: number): void {
    if (page === cmdsPage.value) return
    closeLogViewer()
    void fetchCmds(page)
  }

  function selectConnexionsPage(page: number): void {
    if (page === connexionsPage.value) return
    void fetchConnexions(connexionPages.load(page))
  }

  async function setSecurityPeriod(hours: number): Promise<void> {
    securityPeriod.value = hours
    try {
      const res = await apiClient.getSecuritySummary(hours)
      security.value = res.data || { stats: null, blocked_ips: [], top_failed_ips: [] }
    } catch { /* keep stale data */ }
  }

  async function cancelCmd(cmd: RemoteCommandWithHost): Promise<void> {
    const ok = await dialog.confirm({
      title: t('account.cancelCommandConfirmTitle'),
      message: t('account.cancelCommandConfirmMessage', { command: `${cmd.module} ${cmdLabel(cmd)}`, host: cmd.host_name || cmd.host_id }),
      okLabel: t('account.cancelCommandConfirmOk'),
      cancelLabel: t('account.cancelCommandKeep'),
      variant: 'warning',
    })
    if (!ok) return
    const { id } = cmd
    cancellingId.value = id
    try {
      await apiClient.cancelCommand(id)
      cmds.value = cmds.value.map((c) => (c.id === id ? { ...c, status: 'cancelled' } : c))
      addToast(t('account.commandCancelledMessage'), 'success')
    } catch (err: unknown) {
      addToast(getApiErrorMessage(err, t('account.couldNotCancelError')), 'error')
    } finally {
      cancellingId.value = null
    }
  }

  async function unblockIP(ip: string): Promise<void> {
    const ok = await dialog.confirm({
      title: t('account.unblockIpConfirmTitle'),
      message: t('account.removeIpFromBlocklistMessage', { ip }),
      variant: 'warning',
    })
    if (!ok) return
    unblockingIP.value = ip
    try {
      await apiClient.unblockIP(ip)
      const res = await apiClient.getSecuritySummary(securityPeriod.value)
      security.value = res.data || { stats: null, blocked_ips: [], top_failed_ips: [] }
    } catch { /* ignore */ } finally {
      unblockingIP.value = ''
    }
  }

  onMounted(async () => {
    if (route.query.module) cmdModuleFilter.value = String(route.query.module)
    const initialTab = resolveTab(route.query.tab)
    if (initialTab === 'logins') await switchToConnexions()
    else if (initialTab === 'audit-log') await switchToJournal()
    else await switchToCommandes()
    const cmdId = route.query.command
    if (cmdId) {
      try {
        const res = await apiClient.getCommandStatus(String(cmdId))
        if (res.data?.id) openLogViewer(res.data)
      } catch { /* ignore — command may not exist */ }
    }
  })
  onMounted(() => {
    auditPollTimer = setInterval(() => {
      if (activeTab.value === 'commands') {
        const now = Date.now()
        const refreshMs = hasActiveCommands.value ? 5000 : 30000
        if (now - lastCmdFetchAt.value >= refreshMs) {
          void refreshCmds()
        }
      } else if (activeTab.value === 'logins' && can('audit.read')) {
        const now = Date.now()
        if (now - lastConnFetchAt.value >= 30000) {
          void fetchConnexions(connexionPages.refresh())
        }
      }
    }, 5000)
  })

  onUnmounted(() => {
    if (searchDebounceTimer) clearTimeout(searchDebounceTimer)
    if (auditPollTimer) {
      clearInterval(auditPollTimer)
      auditPollTimer = null
    }
  })

  return {
    canViewCommands,
    activeTab,
    switchToCommandes,
    switchToConnexions,
    switchToJournal,
    journalLogs,
    journalPage,
    journalLoading,
    journalExporting,
    journalHasMore,
    journalFooter: journalPages.footer,
    moreJournal: journalPages.more,
    journalCategoryFilter,
    journalFrom,
    journalTo,
    selectJournalPage,
    exportJournal,
    cmds,
    cmdsPage,
    cmdsTotal,
    cmdsLoading,
    totalCmdsPages,
    cmdsFooter: cmdPages.footer,
    moreCmds,
    cmdSearch,
    cmdStatusFilter,
    cmdModuleFilter,
    cmdSortBy,
    cmdSortDir,
    sortedCmds,
    toggleCmdSort,
    onSearchUpdate,
    onFilterChange,
    selectedCmd,
    showLogViewer,
    openLogViewer,
    closeLogViewer,
    cancellingId,
    cancelCmd,
    selectCmdsPage,
    connexions,
    connexionsPage,
    connexionsTotal,
    connexionsLoading,
    totalConnexionsPages,
    selectConnexionsPage,
    connexionsFooter: connexionPages.footer,
    moreConnexions: connexionPages.more,
    security,
    secPeriodOptions,
    securityPeriod,
    securityPeriodLabel,
    setSecurityPeriod,
    unblockingIP,
    unblockIP,
    moduleLabel,
    moduleClass,
    moduleFilterOptions,
    journalCategoryFilterOptions,
    statusLabel,
    cmdLabel,
    formatDuration,
    statusClass,
  }
}
