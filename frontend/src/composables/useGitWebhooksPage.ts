import { computed, watch, onMounted, onUnmounted, ref, Ref, ComputedRef } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import api, { getApiErrorMessage } from '../api'
import { useConfirmDialog } from './useConfirmDialog'
import { onNotificationsMessage } from './useNotifications'
import type { WebhookFormData } from './useWebhookForm'
import { useCommandLogViewer } from './useCommandLogViewer'
import { execBadgeColor } from '../utils/statusClasses'
import { gitProviderBadgeClass } from '../utils/categoryBadges'
import { formatDate, formatDateTimeSeconds } from '../utils/formatters'
import { storeToRefs } from 'pinia'
import { useHostsStore } from '../stores/hosts'
import { gitRepoUrl } from '../utils/gitRepoLinks'

interface TrackerCmd {
  id: string
  status?: string
  output?: string
  [key: string]: unknown
}

interface ExecutionPayload {
  triggered_at?: string
  repo_name?: string
  branch?: string
  tag_name?: string
  release_name?: string
  release_url?: string
  command_id?: string
  host_name?: string
  host_id?: string
  status?: string
  version?: string
}

interface GitWebhook {
  id: string
  name: string
  provider: string
  enabled: boolean
  secret?: string
  repo_filter?: string
  branch_filter?: string
  event_filter?: string
  host_id?: string
  host_name?: string
  custom_task_id?: string
  notify_channels?: string[]
  notify_on_success?: boolean
  notify_on_failure?: boolean
  last_execution?: ExecutionPayload
  last_triggered_at?: string
  created_at?: string
}

interface ReleaseTracker {
  id: string
  name: string
  enabled: boolean
  cooldown_hours?: number
  last_release_detected_at?: string
  last_triggered_at?: string
  last_checked_at?: string
  last_error?: string
  provider: string
  repo_owner: string
  repo_name: string
  git_base_url?: string
  last_release_tag?: string
  last_execution?: ExecutionPayload
  tracker_type?: string
  docker_image?: string
  docker_tag?: string
  host_id?: string
  host_name?: string
  custom_task_id?: string
  update_action?: string
  compose_project?: string
  compose_service?: string
  notify_channels?: string[]
  created_at?: string
}

interface Host {
  id: string
  name?: string
  hostname?: string
}

interface RecentExecution extends ExecutionPayload {
  triggered_at: string
  sourceId: string
  sourceName: string
}

interface CreatedWebhook {
  id?: string
  secret?: string
}

type FormPayload = WebhookFormData

interface UseGitWebhooksPageApi {
  activeTab: Ref<string>
  hosts: Ref<Host[]>
  error: Ref<string>
  saving: Ref<boolean>
  modalError: Ref<string>
  webhooks: Ref<GitWebhook[]>
  loadingWebhooks: Ref<boolean>
  showWebhookModal: Ref<boolean>
  editingWebhook: Ref<GitWebhook | null>
  newWebhookSecret: Ref<string>
  newWebhookId: Ref<string>
  trackers: Ref<ReleaseTracker[]>
  loadingTrackers: Ref<boolean>
  showTrackerModal: Ref<boolean>
  editingTracker: Ref<ReleaseTracker | null>
  prefillDockerImage: Ref<string>
  prefillDockerTag: Ref<string>
  prefillComposeProject: Ref<string>
  recentWebhookExecutions: ComputedRef<RecentExecution[]>
  recentTrackerExecutions: ComputedRef<RecentExecution[]>
  openCreateWebhook: () => void
  openEditWebhook: (webhook: GitWebhook) => void
  closeWebhookModal: () => void
  saveWebhook: (payload: FormPayload) => Promise<void>
  toggleWebhook: (webhook: GitWebhook) => Promise<void>
  confirmDeleteWebhook: (webhook: GitWebhook) => Promise<void>
  closeSecretModal: () => void
  openCreateTracker: () => void
  openEditTracker: (tracker: ReleaseTracker) => void
  closeTrackerModal: () => void
  saveTracker: (payload: FormPayload) => Promise<void>
  toggleTracker: (tracker: ReleaseTracker) => Promise<void>
  checkNow: (tracker: ReleaseTracker) => Promise<void>
  confirmDeleteTracker: (tracker: ReleaseTracker) => Promise<void>
  loadTrackers: () => Promise<void>
  repoURL: (tracker: ReleaseTracker) => string
  providerBadge: (provider: string) => string
  execStatusBadge: (status: string) => string
  formatRelative: (dateStr: string) => string
  formatDateOnly: (dateStr?: string) => string
  isCooldownActive: (tracker: ReleaseTracker) => boolean
  cooldownRemainingLabel: (tracker: ReleaseTracker) => string
  cooldownEtaLabel: (tracker: ReleaseTracker) => string
  selectedTrackerCmd: Ref<TrackerCmd | null>
  showTrackerConsole: Ref<boolean>
  closeTrackerLogs: () => void
  openTrackerLogs: (commandId: string) => Promise<void>
}

export function useGitWebhooksPage(): UseGitWebhooksPageApi {
  const { t } = useI18n()
  const dialog = useConfirmDialog()
  const route = useRoute()
  const router = useRouter()

  const activeTab: Ref<string> = ref((route.query.tab as string) || 'webhooks')

  watch(activeTab, (tab) => {
    router.replace({ query: { ...route.query, tab } })
  })
  // Shared, TTL-cached host list (stores/hosts) rather than a private copy.
  const { hosts } = storeToRefs(useHostsStore())
  const error: Ref<string> = ref('')
  const saving: Ref<boolean> = ref(false)
  const modalError: Ref<string> = ref('')
  const webhooks: Ref<GitWebhook[]> = ref([])
  const loadingWebhooks: Ref<boolean> = ref(false)
  const showWebhookModal: Ref<boolean> = ref(false)
  const editingWebhook: Ref<GitWebhook | null> = ref(null)
  const newWebhookSecret: Ref<string> = ref('')
  const newWebhookId: Ref<string> = ref('')
  const trackers: Ref<ReleaseTracker[]> = ref([])
  const loadingTrackers: Ref<boolean> = ref(false)
  const showTrackerModal: Ref<boolean> = ref(false)
  const editingTracker: Ref<ReleaseTracker | null> = ref(null)

  const prefillDockerImage: Ref<string> = ref('')
  const prefillDockerTag: Ref<string> = ref('')
  const prefillComposeProject: Ref<string> = ref('')
  const nowTick: Ref<number> = ref(Date.now())
  let cooldownTimer: number | null = null
  let runningRefreshTimer: number | null = null
  let unsubscribeNotifications: (() => void) | null = null
  let trackersInFlight = false
  let webhooksInFlight = false

  const recentWebhookExecutions: ComputedRef<RecentExecution[]> = computed(() =>
    webhooks.value
      .filter((webhook) => webhook.last_execution)
      .map((webhook) => {
        const execution = webhook.last_execution as ExecutionPayload
        return {
          ...execution,
          triggered_at: execution.triggered_at || new Date(0).toISOString(),
          sourceId: webhook.id,
          sourceName: webhook.name,
          repo_name: execution.repo_name || webhook.repo_filter || webhook.name,
          branch: execution.branch || webhook.branch_filter || '',
        }
      })
      .sort((left, right) => new Date(right.triggered_at).getTime() - new Date(left.triggered_at).getTime())
  )

  const recentTrackerExecutions: ComputedRef<RecentExecution[]> = computed(() =>
    trackers.value
      .filter((tracker) => tracker.last_execution)
      .map((tracker) => {
        const execution = tracker.last_execution as ExecutionPayload
        return {
          ...execution,
          triggered_at: execution.triggered_at || new Date(0).toISOString(),
          sourceId: tracker.id,
          sourceName: tracker.name,
          tag_name: execution.tag_name || tracker.last_release_tag,
          release_name: execution.release_name || tracker.name,
          command_id: execution.command_id,
          host_name: (tracker as unknown as Record<string, string>).host_name || (tracker as unknown as Record<string, string>).host_id || '',
          host_id: (tracker as unknown as Record<string, string>).host_id || '',
        }
      })
      .sort((left, right) => new Date(right.triggered_at).getTime() - new Date(left.triggered_at).getTime())
  )

  function parseCreatedWebhook(response: unknown): CreatedWebhook {
    if (typeof response !== 'object' || response === null) return {}
    const data = (response as { data?: { webhook?: CreatedWebhook } }).data
    return data?.webhook ?? {}
  }

  onMounted(async () => {
    cooldownTimer = window.setInterval(() => {
      nowTick.value = Date.now()
    }, 60000)

    unsubscribeNotifications = onNotificationsMessage((payload) => {
      if (payload.type === 'release_tracker_detected' || payload.type === 'release_tracker_execution') {
        void loadTrackers()
      } else if (payload.type === 'webhook_execution') {
        void loadWebhooks()
      }
    })

    if (route.query.docker_image) {
      prefillDockerImage.value = String(route.query.docker_image)
      prefillDockerTag.value = String(route.query.docker_tag || 'latest')
      prefillComposeProject.value = String(route.query.compose_project || '')
      activeTab.value = 'trackers'
      await Promise.all([loadWebhooks(), loadTrackers(), loadHosts()])
      ensureRunningRefresh()
      openCreateTracker()
      return
    }
    await Promise.all([loadWebhooks(), loadTrackers(), loadHosts()])
    ensureRunningRefresh()
  })

  onUnmounted(() => {
    if (cooldownTimer !== null) {
      window.clearInterval(cooldownTimer)
      cooldownTimer = null
    }
    unsubscribeNotifications?.()
    unsubscribeNotifications = null
    stopRunningRefresh()
  })

  function hasRunningTrackerExecution(): boolean {
    return trackers.value.some((tracker) => {
      const status = (tracker.last_execution as ExecutionPayload | undefined)?.status
      return status === 'pending' || status === 'running'
    })
  }

  function stopRunningRefresh(): void {
    if (runningRefreshTimer !== null) {
      window.clearInterval(runningRefreshTimer)
      runningRefreshTimer = null
    }
  }

  function ensureRunningRefresh(): void {
    if (!hasRunningTrackerExecution()) {
      stopRunningRefresh()
      return
    }
    if (runningRefreshTimer !== null) return
    // Safety fallback while an execution is running; live updates arrive via
    // /api/v1/ws/notifications (release_tracker_execution).
    runningRefreshTimer = window.setInterval(() => {
      if (!hasRunningTrackerExecution()) {
        stopRunningRefresh()
        return
      }
      if (document.hidden || trackersInFlight) return
      void loadTrackers()
    }, 15_000)
  }

  async function loadWebhooks(): Promise<void> {
    if (webhooksInFlight) return
    webhooksInFlight = true
    if (!webhooks.value.length) loadingWebhooks.value = true
    try {
      error.value = ''
      const response = await api.getGitWebhooks()
      webhooks.value = response.data.webhooks || []
    } catch (err: unknown) {
      error.value = getApiErrorMessage(err, t('webhooks.loadWebhooksError'))
    } finally {
      loadingWebhooks.value = false
      webhooksInFlight = false
    }
  }

  async function loadTrackers(): Promise<void> {
    if (trackersInFlight) return
    trackersInFlight = true
    if (!trackers.value.length) loadingTrackers.value = true
    try {
      error.value = ''
      const response = await api.getReleaseTrackers()
      trackers.value = response.data.trackers || []
      ensureRunningRefresh()
    } catch (err: unknown) {
      error.value = getApiErrorMessage(err, t('webhooks.loadTrackersError'))
    } finally {
      loadingTrackers.value = false
      trackersInFlight = false
    }
  }

  async function loadHosts(): Promise<void> {
    await useHostsStore().fetchHosts()
  }

  function openCreateWebhook(): void {
    editingWebhook.value = null
    modalError.value = ''
    showWebhookModal.value = true
  }

  function openEditWebhook(webhook: GitWebhook): void {
    editingWebhook.value = webhook
    modalError.value = ''
    showWebhookModal.value = true
  }

  function closeWebhookModal(): void {
    showWebhookModal.value = false
    editingWebhook.value = null
    modalError.value = ''
  }

  async function saveWebhook(payload: FormPayload): Promise<void> {
    saving.value = true
    modalError.value = ''
    try {
      if (editingWebhook.value) {
        await api.updateGitWebhook(editingWebhook.value.id, payload)
      } else {
        const response = await api.createGitWebhook(payload)
        const created = parseCreatedWebhook(response)
        if (created?.secret) {
          newWebhookId.value = created.id || ''
          newWebhookSecret.value = created.secret
        }
      }
      closeWebhookModal()
      await loadWebhooks()
    } catch (err: unknown) {
      modalError.value = getApiErrorMessage(err, t('common.error'))
    } finally {
      saving.value = false
    }
  }

  async function toggleWebhook(webhook: GitWebhook): Promise<void> {
    try {
      await api.updateGitWebhook(webhook.id, { ...webhook, enabled: !webhook.enabled })
      await loadWebhooks()
    } catch (err: unknown) {
      error.value = getApiErrorMessage(err, t('common.error'))
    }
  }

  async function confirmDeleteWebhook(webhook: GitWebhook): Promise<void> {
    const ok = await dialog.confirm({
      title: t('webhooks.deleteWebhookConfirmTitle', { name: webhook.name }),
      message: t('webhooks.deleteAssociatedExecutionsWarning'),
      variant: 'danger',
    })
    if (!ok) return
    try {
      await api.deleteGitWebhook(webhook.id)
      await loadWebhooks()
    } catch (err: unknown) {
      error.value = getApiErrorMessage(err, t('webhooks.deleteError'))
    }
  }

  function closeSecretModal(): void {
    newWebhookSecret.value = ''
    newWebhookId.value = ''
  }

  function openCreateTracker(): void {
    editingTracker.value = null
    modalError.value = ''
    showTrackerModal.value = true
  }

  function openEditTracker(tracker: ReleaseTracker): void {
    prefillDockerImage.value = ''
    prefillDockerTag.value = ''
    prefillComposeProject.value = ''
    editingTracker.value = tracker
    modalError.value = ''
    showTrackerModal.value = true
  }

  function closeTrackerModal(): void {
    showTrackerModal.value = false
    editingTracker.value = null
    modalError.value = ''
    prefillDockerImage.value = ''
    prefillDockerTag.value = ''
    prefillComposeProject.value = ''
  }

  async function saveTracker(payload: FormPayload): Promise<void> {
    saving.value = true
    modalError.value = ''
    try {
      if (editingTracker.value) {
        await api.updateReleaseTracker(editingTracker.value.id, payload)
      } else {
        await api.createReleaseTracker(payload)
      }
      closeTrackerModal()
      await loadTrackers()
    } catch (err: unknown) {
      modalError.value = getApiErrorMessage(err, t('common.error'))
    } finally {
      saving.value = false
    }
  }

  async function toggleTracker(tracker: ReleaseTracker): Promise<void> {
    try {
      await api.updateReleaseTracker(tracker.id, { ...tracker, enabled: !tracker.enabled })
      await loadTrackers()
    } catch (err: unknown) {
      error.value = getApiErrorMessage(err, t('common.error'))
    }
  }

  async function checkNow(tracker: ReleaseTracker): Promise<void> {
    try {
      await api.checkReleaseTrackerNow(tracker.id)
      setTimeout(() => loadTrackers(), 2000)
    } catch (err: unknown) {
      error.value = getApiErrorMessage(err, t('common.error'))
    }
  }

  async function confirmDeleteTracker(tracker: ReleaseTracker): Promise<void> {
    const ok = await dialog.confirm({
      title: t('webhooks.deleteTrackerConfirmTitle', { name: tracker.name }),
      message: t('webhooks.deleteAssociatedExecutionsWarning'),
      variant: 'danger',
    })
    if (!ok) return
    try {
      await api.deleteReleaseTracker(tracker.id)
      await loadTrackers()
    } catch (err: unknown) {
      error.value = getApiErrorMessage(err, t('webhooks.deleteError'))
    }
  }

  function repoURL(tracker: ReleaseTracker): string {
    return gitRepoUrl(tracker)
  }

  function providerBadge(provider: string): string {
    return gitProviderBadgeClass(provider)
  }

  function execStatusBadge(status: string): string {
    return execBadgeColor(status)
  }

  function formatRelative(dateStr: string): string {
    return formatDateTimeSeconds(dateStr)
  }

  function formatDateOnly(dateStr?: string): string {
    return formatDate(dateStr)
  }

  function cooldownRemainingMs(tracker: ReleaseTracker): number {
    const hours = Number(tracker.cooldown_hours || 0)
    if (!hours || hours <= 0 || !tracker.last_release_detected_at) return 0

    const detectedAt = new Date(tracker.last_release_detected_at).getTime()
    if (!Number.isFinite(detectedAt)) return 0

    if (tracker.last_triggered_at) {
      const triggeredAt = new Date(tracker.last_triggered_at).getTime()
      if (Number.isFinite(triggeredAt) && triggeredAt >= detectedAt) return 0
    }

    const endsAt = detectedAt + (hours * 60 * 60 * 1000)
    return Math.max(0, endsAt - nowTick.value)
  }

  function isCooldownActive(tracker: ReleaseTracker): boolean {
    return cooldownRemainingMs(tracker) > 0
  }

  function cooldownRemainingLabel(tracker: ReleaseTracker): string {
    const ms = cooldownRemainingMs(tracker)
    if (ms <= 0) return '0m'
    const totalMinutes = Math.ceil(ms / 60000)
    const days = Math.floor(totalMinutes / (24 * 60))
    const hours = Math.floor((totalMinutes % (24 * 60)) / 60)
    const minutes = totalMinutes % 60
    if (days > 0) return `${days}${t('webhooks.daySuffix')} ${hours}h`
    if (hours > 0) return `${hours}h ${minutes}m`
    return `${minutes}m`
  }

  function cooldownEtaLabel(tracker: ReleaseTracker): string {
    const hours = Number(tracker.cooldown_hours || 0)
    if (!hours || hours <= 0 || !tracker.last_release_detected_at) return '-'
    const detectedAt = new Date(tracker.last_release_detected_at).getTime()
    if (!Number.isFinite(detectedAt)) return '-'
    const eta = new Date(detectedAt + (hours * 60 * 60 * 1000))
    return formatDateTimeSeconds(eta)
  }

  // ── Tracker "live console" (command output streaming) ──────────────────────
  const {
    selected: selectedTrackerCmd,
    visible: showTrackerConsole,
    showById: showTrackerCommand,
    close: closeTrackerLogs,
  } = useCommandLogViewer<TrackerCmd>()



  // A vanished command history entry leaves the page as it is.
  async function openTrackerLogs(commandId: string): Promise<void> {
    await showTrackerCommand(commandId)
  }

  return {
    activeTab,
    hosts,
    error,
    saving,
    modalError,
    webhooks,
    loadingWebhooks,
    showWebhookModal,
    editingWebhook,
    newWebhookSecret,
    newWebhookId,
    trackers,
    loadingTrackers,
    showTrackerModal,
    editingTracker,
    prefillDockerImage,
    prefillDockerTag,
    prefillComposeProject,
    recentWebhookExecutions,
    recentTrackerExecutions,
    openCreateWebhook,
    openEditWebhook,
    closeWebhookModal,
    saveWebhook,
    toggleWebhook,
    confirmDeleteWebhook,
    closeSecretModal,
    openCreateTracker,
    openEditTracker,
    closeTrackerModal,
    saveTracker,
    toggleTracker,
    checkNow,
    confirmDeleteTracker,
    loadTrackers,
    repoURL,
    providerBadge,
    execStatusBadge,
    formatRelative,
    formatDateOnly,
    isCooldownActive,
    cooldownRemainingLabel,
    cooldownEtaLabel,
    selectedTrackerCmd,
    showTrackerConsole,
    closeTrackerLogs,
    openTrackerLogs,
  }
}
