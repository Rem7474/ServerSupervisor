import { Ref, nextTick, ref } from 'vue'
import { useConfirmDialog } from './useConfirmDialog'
import { addToast } from './useGlobalToast'
import { useDateFormatter } from './useDateFormatter'
import { useHostsStore } from '../stores/hosts'
import { useAlertRulesStore } from '../stores/alertRules'
import apiClient, { getApiErrorMessage } from '../api'
import { storeToRefs } from 'pinia'
import type { Host } from '../types/host'
import type { ReleaseTracker } from '../types/tracker'
import type { AlertRule, AlertRuleCapabilities, AlertRulePayload } from '../types/alert'
import type { HostGroup } from '../types/generated'
import type { WSNotificationMessage } from '../types/ws'
import { i18n } from '../i18n'
import { can } from '../shared/auth'


interface UseAlertsPageApi {
  alertsTab: Ref<string>
  trackers: Ref<ReleaseTracker[]>
  trackersLoading: Ref<boolean>
  trackersError: Ref<string>
  rules: Ref<AlertRule[]>
  hosts: Ref<Host[]>
  hostGroups: Ref<HostGroup[]>
  loadHostGroups: () => Promise<void>
  loading: Ref<boolean>
  fetched: Ref<boolean>
  fetchError: Ref<string>
  showModal: Ref<boolean>
  saving: Ref<boolean>
  saveError: Ref<string>
  editingRule: Ref<AlertRule | null>
  capabilities: Ref<AlertRuleCapabilities | null>
  capabilitiesLoading: Ref<boolean>
  capabilitiesError: Ref<string>
  init: () => Promise<void>
  loadTrackers: () => Promise<void>
  switchToTrackers: () => Promise<void>
  startAddAlert: () => void
  startEditAlert: (rule: AlertRule) => void
  saveAlert: (payload: AlertRulePayload) => Promise<void>
  toggleEnabled: (rule: AlertRule) => Promise<void>
  deleteAlert: (rule: AlertRule) => Promise<void>
  closeModal: () => void
  formatDate: (dateStr: string | undefined) => string
  onWebSocketAlert: (payload: WSNotificationMessage) => void
}

export function useAlertsPage(): UseAlertsPageApi {
  const { confirm } = useConfirmDialog()
  const { formatLocaleDateTime } = useDateFormatter()
  const hostsStore = useHostsStore()
  const rulesStore = useAlertRulesStore()

  const alertsTab: Ref<string> = ref('rules')
  const trackers: Ref<ReleaseTracker[]> = ref([])
  const trackersLoading: Ref<boolean> = ref(false)
  const trackersError: Ref<string> = ref('')
  const trackersLoaded: Ref<boolean> = ref(false)
  const showModal: Ref<boolean> = ref(false)
  const saving: Ref<boolean> = ref(false)
  const saveError: Ref<string> = ref('')
  const editingRule: Ref<AlertRule | null> = ref(null)
  const capabilities: Ref<AlertRuleCapabilities | null> = ref(null)
  const capabilitiesLoading: Ref<boolean> = ref(false)
  const capabilitiesError: Ref<string> = ref('')
  const hostGroups: Ref<HostGroup[]> = ref([])

  // Host groups feed the rule target picker and the list's target labels.
  // The endpoint is admin-only like rule editing, so other roles skip the
  // call; a failure leaves the list empty (labels fall back to a generic
  // "group" wording) rather than blocking the page.
  async function loadHostGroups(): Promise<void> {
    if (!can('hosts.groups')) return
    try {
      const data = (await apiClient.getHostGroups()).data
      hostGroups.value = Array.isArray(data) ? data : []
    } catch {
      hostGroups.value = []
    }
  }

  // Expose store state (reactive refs shared across navigations)
  const { rules, loading, fetched, error: fetchError } = storeToRefs(rulesStore)
  const { hosts } = storeToRefs(hostsStore)

  async function init(): Promise<void> {
    capabilitiesLoading.value = true
    capabilitiesError.value = ''

    // The metric catalogue only feeds the rule editor.
    if (!can('alerts.manage')) {
      await Promise.allSettled([rulesStore.fetchRules(), hostsStore.fetchHosts()])
      capabilitiesLoading.value = false
      return
    }

    const [rulesResult, hostsResult, agentCapsResult, proxmoxCapsResult, syntheticCapsResult, dockerCapsResult, upsCapsResult] = await Promise.allSettled([
      rulesStore.fetchRules(),
      hostsStore.fetchHosts(),
      apiClient.getAgentAlertRuleCapabilities(),
      apiClient.getProxmoxAlertRuleCapabilities(),
      apiClient.getSyntheticAlertRuleCapabilities(),
      apiClient.getDockerAlertCapabilities(),
      apiClient.getUPSAlertCapabilities(),
      loadHostGroups(),
    ])

    if (agentCapsResult.status === 'fulfilled' && proxmoxCapsResult.status === 'fulfilled') {
      const agentMetrics = agentCapsResult.value?.data?.metrics || []
      const proxmoxMetrics = proxmoxCapsResult.value?.data?.proxmox_metrics || []
      const syntheticMetrics =
        syntheticCapsResult.status === 'fulfilled'
          ? syntheticCapsResult.value?.data?.metrics || []
          : []
      const dockerMetrics =
        dockerCapsResult.status === 'fulfilled'
          ? dockerCapsResult.value?.data?.metrics || []
          : []
      const ups = upsCapsResult.status === 'fulfilled' ? upsCapsResult.value?.data : undefined
      const proxmoxScope = proxmoxCapsResult.value?.data?.proxmox_scope || {
        modes: [],
        connections: [],
        nodes: [],
        storages: [],
        guests: [],
        disks: [],
      }
      capabilities.value = {
        metrics: [...agentMetrics, ...proxmoxMetrics, ...syntheticMetrics, ...dockerMetrics, ...(ups?.metrics || [])],
        agent_metrics: agentMetrics,
        proxmox_metrics: proxmoxMetrics,
        synthetic_metrics: syntheticMetrics,
        docker_metrics: dockerMetrics,
        proxmox_scope: proxmoxScope,
        ups: ups?.ups || [],
      }
    } else {
      capabilitiesError.value = i18n.global.t('alerts.metricCapabilitiesLoadError')
    }

    capabilitiesLoading.value = false

    if (!rulesStore.fetched && !rulesStore.loading) {
      await rulesStore.fetchRules(true)
    }

    if (rulesResult.status === 'rejected' || hostsResult.status === 'rejected') {
      // Keep existing store-managed error handling behavior.
    }
  }

  async function loadTrackers(): Promise<void> {
    trackersLoading.value = true
    trackersError.value = ''
    try {
      const response = await apiClient.getReleaseTrackers()
      trackers.value = response.data?.trackers || []
      trackersLoaded.value = true
    } catch {
      trackersError.value = i18n.global.t('alerts.versionTrackersLoadError')
    } finally {
      trackersLoading.value = false
    }
  }

  async function switchToTrackers(): Promise<void> {
    alertsTab.value = 'releases'
    if (!trackersLoaded.value) await loadTrackers()
  }

  function startAddAlert(): void {
    editingRule.value = null
    saveError.value = ''
    showModal.value = true
  }

  function startEditAlert(rule: AlertRule): void {
    editingRule.value = rule
    saveError.value = ''
    showModal.value = true
  }

  async function saveAlert(payload: AlertRulePayload): Promise<void> {
    saveError.value = ''
    saving.value = true
    try {
      if (editingRule.value) {
        await apiClient.updateAlertRule(editingRule.value.id, payload)
      } else {
        await apiClient.createAlertRule(payload)
      }
      await rulesStore.fetchRules(true)
      closeModal()
    } catch (err: unknown) {
      saveError.value = i18n.global.t('alerts.errorPrefix', { message: getApiErrorMessage(err) })
    } finally {
      saving.value = false
    }
  }

  // Disabling a rule can close its active incidents server-side — the
  // incidents-tab refresh this used to trigger directly now happens in
  // AlertsView.vue's onToggleEnabled wrapper, which owns both this composable
  // and useNotificationHistory().
  async function toggleEnabled(rule: AlertRule): Promise<void> {
    const active = rule.active_incident_count ?? 0
    if (rule.enabled && active > 0 && !await confirm({
      title: i18n.global.t('alerts.disableRuleConfirmTitle'),
      message: i18n.global.t('alerts.disableRuleConfirmMessage', { rule: rule.name || i18n.global.t('alerts.unnamedRule'), count: active }, active),
      okLabel: i18n.global.t('alerts.disableRuleConfirmOk'),
    })) {
      await redrawSwitch(rule)
      return
    }
    try {
      await apiClient.updateAlertRule(rule.id, { enabled: !rule.enabled })
      await rulesStore.fetchRules(true)
    } catch (err: unknown) {
      addToast(i18n.global.t('alerts.toggleRuleError', { message: getApiErrorMessage(err) }), 'error')
      await redrawSwitch(rule)
    }
  }

  // The checkbox already moved under the finger, and Vue only writes `checked`
  // back when the bound value changes.
  async function redrawSwitch(rule: AlertRule): Promise<void> {
    const { enabled } = rule
    rule.enabled = !enabled
    await nextTick()
    rule.enabled = enabled
  }

  async function deleteAlert(rule: AlertRule): Promise<void> {
    const confirmed = await confirm({
      title: i18n.global.t('alerts.deleteRuleConfirmTitle'),
      message: i18n.global.t('alerts.deleteRuleConfirmMessage', { name: rule.name || i18n.global.t('alerts.unnamedRule') }),
      variant: 'danger',
    })
    if (!confirmed) return

    try {
      await apiClient.deleteAlertRule(rule.id)
      await rulesStore.fetchRules(true)
    } catch (err: unknown) {
      saveError.value = i18n.global.t('alerts.deleteRuleErrorPrefix', { message: getApiErrorMessage(err) })
    }
  }

  function closeModal(): void {
    showModal.value = false
    editingRule.value = null
    saveError.value = ''
  }

  function formatDate(dateStr: string | undefined): string {
    return formatLocaleDateTime(dateStr)
  }

  // Trackers-only concern now — the incidents-relevant branches of this
  // event (alert_incident_update / new_alert / a second refresh on
  // release_tracker_*) moved to useNotificationHistory.ts, which subscribes
  // to the same shared WS feed independently (see AlertsView.vue).
  function onWebSocketAlert(payload: WSNotificationMessage): void {
    if (
      (payload.type === 'release_tracker_detected' || payload.type === 'release_tracker_execution') &&
      trackersLoaded.value
    ) {
      void loadTrackers()
    }
  }

  return {
    alertsTab,
    trackers,
    trackersLoading,
    trackersError,
    rules,
    hosts,
    hostGroups,
    loadHostGroups,
    loading: loading as Ref<boolean>,
    fetched: fetched as Ref<boolean>,
    fetchError: fetchError as Ref<string>,
    showModal,
    saving,
    saveError,
    editingRule,
    capabilities,
    capabilitiesLoading,
    capabilitiesError,
    init,
    loadTrackers,
    switchToTrackers,
    startAddAlert,
    startEditAlert,
    saveAlert,
    toggleEnabled,
    deleteAlert,
    closeModal,
    formatDate,
    onWebSocketAlert,
  }
}
