<template>
  <div v-if="visible">
    <div
      ref="modalRef"
      class="modal modal-blur fade show d-block"
      tabindex="-1"
      role="dialog"
      aria-modal="true"
    >
      <div class="modal-dialog modal-lg modal-dialog-centered">
        <div class="modal-content">
          <div class="modal-header">
            <h5 class="modal-title">
              {{ rule ? t('alerts.editAlertModalTitle') : t('alerts.newAlertButton') }}
            </h5>
            <button
              type="button"
              :aria-label="t('common.close')"
              class="btn-close"
              @click="requestClose"
            />
          </div>
          <div class="modal-body">
            <div class="alert-steps mb-4">
              <div
                class="step-chip"
                :class="{ active: step === 1, done: step > 1 }"
              >
                <span class="step-chip-index">1</span>
                <span class="step-chip-label">{{ t('alerts.stepWhatLabel') }}</span>
              </div>
              <div
                class="step-chip"
                :class="{ active: step === 2, done: step > 2 }"
              >
                <span class="step-chip-index">2</span>
                <span class="step-chip-label">{{ t('alerts.stepConditionsLabel') }}</span>
              </div>
              <div
                class="step-chip"
                :class="{ active: step === 3 }"
              >
                <span class="step-chip-index">3</span>
                <span class="step-chip-label">{{ t('alerts.notification') }}</span>
              </div>
            </div>

            <div
              v-if="!rule && step === 1"
              class="alert-presets mb-3"
            >
              <div class="text-secondary small mb-2">
                {{ t('alerts.presetsIntroLabel') }}
              </div>
              <div class="d-flex flex-wrap gap-2">
                <button
                  v-for="preset in alertRulePresets"
                  :key="preset.key"
                  type="button"
                  class="btn btn-sm"
                  @click="applyPreset(preset)"
                >
                  {{ preset.icon }} {{ t(preset.labelKey) }}
                </button>
              </div>
            </div>

            <div v-if="step === 1">
              <AlertRuleStepSource
                v-model:form="form"
                :rule="rule"
                :hosts="hosts"
                :host-groups="hostGroups"
                :capabilities="capabilities"
                :capabilities-loading="capabilitiesLoading"
                :capabilities-error="capabilitiesError"
                :host-metrics="hostMetrics"
                :host-metrics-loading="hostMetricsLoading"
                :host-metrics-error="hostMetricsError"
                :metric-cards="metricCards"
                :metric-supports-host-filter="metricSupportsHostFilter"
                :metric-allows-guest-scope="metricAllowsGuestScope"
                :metric-allows-storage-scope="metricAllowsStorageScope"
                :metric-allows-disk-scope="metricAllowsDiskScope"
                :proxmox-connections="proxmoxConnections"
                :proxmox-nodes="proxmoxNodes"
                :proxmox-storages="proxmoxStorages"
                :proxmox-guests="proxmoxGuests"
                :proxmox-disks="proxmoxDisks"
                :docker-hosts="dockerHosts"
                :ups="ups"
                :docker-capabilities-loading="dockerCapabilitiesLoading"
                @select-metric="selectMetric"
                @set-source-type="setSourceType"
              />
            </div>

            <div v-if="step === 2">
              <AlertRuleStepConditions
                v-model:form="form"
                :rule="rule"
                :test-results="testResults"
                :has-no-data-results="hasNoDataResults"
                :can-download-test-logs="canDownloadTestLogs"
                :downloading-logs="downloadingLogs"
                :metric-unit="currentMetricUnit"
                @download-logs="downloadTestLogs"
              />
            </div>

            <div v-if="step === 3">
              <AlertRuleStepNotifications
                v-model:channel-smtp="channelSmtp"
                v-model:channel-ntfy="channelNtfy"
                v-model:channel-browser="channelBrowser"
                v-model:channel-chat="channelChat"
                v-model:command-trigger-enabled="commandTriggerEnabled"
                :form="form"
                :rule="rule"
                :test-results="testResults"
                :test-error="testError"
                :browser-permission="browserPermission"
              />
            </div>
          </div>
          <div
            v-if="error"
            class="alert alert-danger mx-3 mb-0 mt-0 py-2 small"
            role="alert"
          >
            {{ error }}
          </div>
          <div class="modal-footer">
            <div
              v-if="blockedReason"
              class="form-hint w-100 text-end"
              data-test="blocked-reason"
            >
              {{ blockedReason }}
            </div>
            <button
              type="button"
              class="btn btn-secondary alert-rule-cancel"
              @click="requestClose"
            >
              {{ t('alerts.cancelButton') }}
            </button>
            <button
              v-if="step > 1"
              type="button"
              class="btn"
              :disabled="saving"
              @click="step -= 1"
            >
              {{ t('alerts.previousButton') }}
            </button>
            <button
              v-if="step < 3"
              type="button"
              class="btn btn-primary"
              :disabled="saving || !canProceedStep"
              @click="goNextStep"
            >
              {{ t('alerts.nextButton') }}
            </button>
            <button
              v-if="step === 3"
              type="button"
              class="btn"
              :disabled="testing || saving"
              @click="testAlert"
            >
              <span
                v-if="testing"
                class="spinner-border spinner-border-sm me-2"
              />
              <IconCircleCheck
                v-else
                :size="16"
                class="icon me-1"
              />
              {{ testing ? t('alerts.testingInProgressLabel') : t('alerts.testButton') }}
            </button>
            <button
              v-if="step === 3"
              type="button"
              class="btn btn-primary"
              :disabled="saving"
              @click="submit"
            >
              <span
                v-if="saving"
                class="spinner-border spinner-border-sm me-2"
              />
              {{ rule ? t('alerts.updateButton') : t('alerts.createButton') }}
            </button>
          </div>
        </div>
      </div>
    </div>
    <div
      v-if="visible"
      class="modal-backdrop fade show"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconCircleCheck } from '@tabler/icons-vue'
import apiClient from '../../api'
import AlertRuleStepSource from './AlertRuleStepSource.vue'
import AlertRuleStepConditions from './AlertRuleStepConditions.vue'
import AlertRuleStepNotifications from './AlertRuleStepNotifications.vue'
import { useAlertRuleForm, type AlertRuleInput, type AlertRuleSource } from '../../composables/useAlertRuleForm'
import type {
  AlertRule, AlertRulePayload as ApiAlertRulePayload, AlertRuleCapabilities, AlertMetricCapability,
  AlertDockerCapabilities, AlertDockerHostScope, AlertHostCapabilities,
} from '../../types/alert'
import { useModalChrome } from '../../composables/useModalChrome'
import { useUnsavedGuard } from '../../composables/useUnsavedGuard'
import { ALERT_METRIC_ORDER, getAlertMetricMeta, isUPSMetric } from '../../utils/alertMetrics'
import { ALERT_RULE_PRESETS, type AlertRulePreset } from '../../utils/alertRulePresets'
import { getApiErrorMessage } from '../../api/client'

interface Host {
  id: string
  name: string
  tags?: string[] | null
}

interface HostGroupOption {
  id: string
  name: string
  member_ids: string[]
}

interface TestResult {
  host_id: string
  host_name: string
  has_data: boolean
  current_value: number
  would_fire: boolean
}

interface TestResults {
  any_fires?: boolean
  evaluated_at?: string
  results?: TestResult[]
}

const props = withDefaults(defineProps<{
  visible?: boolean
  rule?: AlertRule | null
  hosts?: Host[]
  hostGroups?: HostGroupOption[]
  capabilities?: AlertRuleCapabilities | null
  capabilitiesLoading?: boolean
  capabilitiesError?: string
  saving?: boolean
  error?: string
}>(), {
  visible: false,
  rule: null,
  hosts: () => [],
  hostGroups: () => [],
  capabilities: null,
  capabilitiesLoading: false,
  capabilitiesError: '',
  saving: false,
  error: '',
})

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'submit', payload: ApiAlertRulePayload): void
}>()

const { t } = useI18n()

const modalRef = ref<HTMLElement | null>(null)
useModalChrome(modalRef, () => props.visible, { onClose: requestClose })

const browserPermission = ref<NotificationPermission | 'unsupported'>(
  typeof Notification !== 'undefined' ? Notification.permission : 'unsupported'
)
const step = ref(1)
const hostMetrics = ref<AlertHostCapabilities | null>(null)
const hostMetricsLoading = ref(false)
const hostMetricsError = ref('')

const metricCards = computed(() => {
  const metricSource = form.value.source_type || 'agent'

  // If a specific host is selected, use that host's filtered metrics
  if (metricSource === 'agent' && form.value.host_id && hostMetrics.value?.metrics) {
    return hostMetrics.value.metrics.map((metric) => ({
      value: metric.metric,
      label: metric.label,
      icon: metric.icon || getAlertMetricMeta(metric.metric).icon,
    }))
  }

  function matchesSource(metricName: string): boolean {
    const cat = getAlertMetricMeta(metricName).category
    if (metricSource === 'proxmox') return cat === 'proxmox'
    if (metricSource === 'synthetic') return cat === 'synthetic'
    if (metricSource === 'docker') return cat === 'docker'
    if (metricSource === 'ups') return cat === 'ups'
    return cat === 'host'
  }

  // Otherwise, use global capabilities (all hosts)
  const fromCapabilities = props.capabilities?.metrics
  if (Array.isArray(fromCapabilities) && fromCapabilities.some((metric) => matchesSource(metric.metric))) {
    return fromCapabilities
      .filter((metric: AlertMetricCapability) => matchesSource(metric.metric))
      .map((metric: AlertMetricCapability) => ({
        value: metric.metric,
        label: metric.label,
        icon: metric.icon || getAlertMetricMeta(metric.metric).icon,
      }))
  }

  return ALERT_METRIC_ORDER
    .filter(matchesSource)
    .map((metric) => ({ value: metric, label: getAlertMetricMeta(metric).label, icon: getAlertMetricMeta(metric).icon }))
})

const proxmoxConnections = computed(() => props.capabilities?.proxmox_scope?.connections || [])
const proxmoxNodes = computed(() => props.capabilities?.proxmox_scope?.nodes || [])
const proxmoxStorages = computed(() => props.capabilities?.proxmox_scope?.storages || [])
const proxmoxGuests = computed(() => props.capabilities?.proxmox_scope?.guests || [])
const proxmoxDisks = computed(() => props.capabilities?.proxmox_scope?.disks || [])

const dockerCapabilities = ref<AlertDockerCapabilities | null>(null)
const dockerCapabilitiesLoading = ref(false)
const dockerHosts = computed<AlertDockerHostScope[]>(() => dockerCapabilities.value?.hosts || [])

const ups = computed(() => props.capabilities?.ups || [])

const metricMetaByKey = computed<Record<string, AlertMetricCapability>>(() => {
  const items = props.capabilities?.metrics || []
  return Object.fromEntries(items.map((item) => [item.metric, item]))
})

const metricAllowsStorageScope = computed(() => form.value.metric === 'proxmox_storage_percent')
const metricAllowsGuestScope = computed(() => form.value.metric === 'proxmox_guest_cpu_percent' || form.value.metric === 'proxmox_guest_memory_percent')
const metricAllowsDiskScope = computed(() => form.value.metric === 'proxmox_disk_failed_count' || form.value.metric === 'proxmox_disk_min_wearout_percent')

const metricSupportsHostFilter = computed(() => {
  const supports = metricMetaByKey.value?.[form.value.metric]?.supports_host_filter
  return supports !== false
})
const {
  form,
  channelSmtp,
  channelNtfy,
  channelBrowser,
  channelChat,
  commandTriggerEnabled,
  hydrateFormFromRule,
  onMetricChange,
  buildPayload,
} = useAlertRuleForm()

const testing = ref(false)
const testResults = ref<TestResults | null>(null)
const testError = ref('')
const downloadingLogs = ref(false)

const hasNoDataResults = computed(() => testResults.value?.results?.some((result: TestResult) => !result.has_data) || false)
const canDownloadTestLogs = computed(
  () => !!testResults.value && form.value.metric === 'proxmox_auth_failures_recent'
)

const canProceedStep = computed(() => {
  if (step.value === 1) {
    const hasBase = !!form.value.metric && !!form.value.name?.trim()
    if (!hasBase) return false
    if (form.value.source_type === 'agent') {
      // "All hosts" needs nothing more; the other targets need their pick.
      if (form.value.target_type === 'host') return !!form.value.host_id
      if (form.value.target_type === 'group') return !!form.value.host_group_id
      if (form.value.target_type === 'tag') return form.value.target_tags.length > 0
      return true
    }
    // Synthetic rules are global by construction — no scope to validate.
    if (form.value.source_type === 'synthetic') return true
    // No UPS named means every UPS.
    if (form.value.source_type === 'ups') return isUPSMetric(form.value.metric)

    if (form.value.source_type === 'docker') {
      const ds = form.value.docker_scope
      if (!ds?.host_id) return false
      if (ds.scope_mode === 'container') return !!ds.container_id
      if (ds.scope_mode === 'compose_project') return !!ds.project_name
      return true
    }

    const scope = form.value.proxmox_scope || { scope_mode: 'global' }
    if (scope.scope_mode === 'connection') return !!scope.connection_id
    if (scope.scope_mode === 'node') return !!scope.node_id
    if (scope.scope_mode === 'guest') return !!scope.guest_id
    if (scope.scope_mode === 'storage') return !!scope.storage_id
    if (scope.scope_mode === 'disk') return !!scope.disk_id
    return true
  }
  if (step.value === 2) {
    if (form.value.metric === 'heartbeat_timeout') {
      return Number.isFinite(Number(form.value.threshold_crit))
    }

    return Number.isFinite(Number(form.value.threshold_warn)) && Number.isFinite(Number(form.value.threshold_crit))
  }
  return true
})

const blockedReason = computed(() => {
  if (canProceedStep.value) return ''
  if (step.value === 2) return t('alerts.blockedThresholds')
  if (!form.value.name?.trim()) return t('alerts.blockedName')
  return form.value.metric ? t('alerts.blockedTarget') : t('alerts.blockedMetric')
})

// A new step starts at its top, whichever of the two boxes scrolls.
watch(step, () => {
  modalRef.value?.scrollTo?.({ top: 0 })
  modalRef.value?.querySelector('.modal-body')?.scrollTo?.({ top: 0 })
}, { flush: 'post' })

const { guardedClose } = useUnsavedGuard(modalRef, () => ({
  form: form.value,
  channels: [channelSmtp.value, channelNtfy.value, channelBrowser.value, channelChat.value],
  command: commandTriggerEnabled.value,
}))

function requestClose(): void {
  void guardedClose(close)
}

let autoTestTimer: ReturnType<typeof setTimeout> | null = null

watch(
  () => [props.visible, props.rule],
  () => {
    if (!props.visible) {
      if (autoTestTimer) clearTimeout(autoTestTimer)
      testResults.value = null
      testError.value = ''
      step.value = 1
      return
    }
    testResults.value = null
    testError.value = ''
    hydrateFormFromRule(props.rule as unknown as AlertRuleInput | null)
    step.value = 1
  },
  { immediate: true, deep: true }
)

watch(
  () => form.value.source_type,
  async (sourceType) => {
    if (sourceType !== 'docker' || dockerCapabilities.value) return
    dockerCapabilitiesLoading.value = true
    try {
      const response = await apiClient.getDockerAlertCapabilities()
      dockerCapabilities.value = response.data
    } catch {
      dockerCapabilities.value = { metrics: [], hosts: [] }
    } finally {
      dockerCapabilitiesLoading.value = false
    }
  }
)

watch(
  () => form.value.host_id,
  async (hostId) => {
    if (!hostId) {
      // "All hosts" selected — clear host-specific metrics
      hostMetrics.value = null
      hostMetricsLoading.value = false
      hostMetricsError.value = ''
      return
    }

    // Load metrics filtered for this specific host
    hostMetricsLoading.value = true
    hostMetricsError.value = ''
    try {
      const response = await apiClient.getHostCapabilities(hostId)
      hostMetrics.value = response.data
    } catch (_error) {
      hostMetricsError.value = t('alerts.hostMetricsLoadError')
      hostMetrics.value = null
    } finally {
      hostMetricsLoading.value = false
    }
  }
)

watch(
  () => [
    form.value.source_type,
    form.value.target_type,
    form.value.host_id,
    form.value.host_group_id,
    form.value.target_tags.join(','),
    form.value.metric,
    form.value.operator,
    form.value.threshold_warn,
    form.value.threshold_crit,
    form.value.threshold_clear_warn,
    form.value.threshold_clear_crit,
    form.value.duration,
    form.value.proxmox_scope?.scope_mode,
    form.value.proxmox_scope?.connection_id,
    form.value.proxmox_scope?.node_id,
    form.value.proxmox_scope?.guest_id,
    form.value.proxmox_scope?.storage_id,
    form.value.proxmox_scope?.disk_id,
    form.value.docker_scope?.host_id,
    form.value.docker_scope?.scope_mode,
    form.value.docker_scope?.container_id,
    form.value.docker_scope?.project_name,
    form.value.ups_scope?.ups_id,
  ],
  () => {
    if (!props.visible) return
    if (step.value !== 2) return
    if (autoTestTimer) clearTimeout(autoTestTimer)
    autoTestTimer = setTimeout(testAlert, 600)
  }
)

watch(
  () => step.value,
  (currentStep) => {
    if (!props.visible) return
    if (currentStep !== 2) return
    if (autoTestTimer) clearTimeout(autoTestTimer)
    autoTestTimer = setTimeout(testAlert, 100)
  }
)

watch(
  () => metricSupportsHostFilter.value,
  (supportsHost) => {
    if (!supportsHost || form.value.source_type === 'proxmox') {
      // A global metric (not tied to a host) can only target every host.
      form.value.target_type = 'all'
      form.value.host_id = null
      form.value.host_group_id = null
      form.value.target_tags = []
    }
  }
)

watch(
  () => form.value.proxmox_scope?.scope_mode,
  (mode) => {
    const scope = form.value.proxmox_scope
    if (!scope) return
    if (mode !== 'connection') scope.connection_id = ''
    if (mode !== 'node') scope.node_id = ''
    if (mode !== 'guest' || !metricAllowsGuestScope.value) scope.guest_id = ''
    if (mode !== 'storage' || !metricAllowsStorageScope.value) scope.storage_id = ''
    if (mode !== 'disk' || !metricAllowsDiskScope.value) scope.disk_id = ''
  }
)

watch(
  () => metricCards.value,
  (cards) => {
    if (!Array.isArray(cards) || cards.length === 0) return
    const current = form.value.metric
    const exists = cards.some((item: { value: string }) => item.value === current)
    if (!exists && cards.length > 0) {
      // Selected metric is no longer available for this host
      form.value.metric = cards[0].value
      onMetricChange()
    }
  },
  { deep: true }
)

onUnmounted(() => {
  if (autoTestTimer) clearTimeout(autoTestTimer)
})

// The form payload keeps explicit nulls for cleared hysteresis values and
// scopes (the server treats null as "unset"), where the API type only says
// optional — convert in this one place.
function apiPayload(): ApiAlertRulePayload {
  return buildPayload() as unknown as ApiAlertRulePayload
}

async function submit() {
  if (channelBrowser.value && typeof Notification !== 'undefined' && Notification.permission !== 'granted') {
    browserPermission.value = await Notification.requestPermission()
  }
  emit('submit', apiPayload())
}

async function testAlert(): Promise<void> {
  if (!props.visible) return
  testing.value = true
  testResults.value = null
  testError.value = ''
  try {
    const response = await apiClient.testAlertRule(apiPayload())
    testResults.value = response.data
  } catch (err: unknown) {
    testResults.value = null
    testError.value = getApiErrorMessage(err, t('alerts.testRuleFailedError'))
  } finally {
    testing.value = false
  }
}

function formatDownloadTimestamp(date: Date): string {
  const iso = date.toISOString().replace(/\..+$/, '')
  return iso.replace(/[:T]/g, '-')
}

async function downloadTestLogs(): Promise<void> {
  if (downloadingLogs.value || !canDownloadTestLogs.value) return
  downloadingLogs.value = true
  try {
    const response = await apiClient.downloadAlertRuleTestLogs(apiPayload())
    const blob = response.data instanceof Blob ? response.data : new Blob([response.data], { type: 'text/plain' })
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = `proxmox-auth-failures-${formatDownloadTimestamp(new Date())}.log`
    link.click()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  } catch (err: unknown) {
    testError.value = getApiErrorMessage(err, t('alerts.downloadLogsFailedError'))
  } finally {
    downloadingLogs.value = false
  }
}

function close(): void {
  emit('close')
}

function selectMetric(metric: string): void {
  form.value.metric = metric
  onMetricChange()
}

// The UPS preset only makes sense once a UPS is known.
const alertRulePresets = computed(() => ALERT_RULE_PRESETS.filter((p) => !isUPSMetric(p.metric) || ups.value.length > 0))

function applyPreset(preset: AlertRulePreset): void {
  form.value.metric = preset.metric
  onMetricChange()
  form.value.name = t(preset.labelKey)
  form.value.operator = preset.operator
  form.value.threshold_warn = preset.thresholdWarn
  form.value.threshold_crit = preset.thresholdCrit
  form.value.duration = preset.duration
  channelBrowser.value = true
}

function setSourceType(sourceType: string): void {
  form.value.source_type = sourceType as AlertRuleSource
  const currentCat = getAlertMetricMeta(form.value.metric).category
  const wantedCat = sourceType === 'proxmox' ? 'proxmox' : sourceType === 'synthetic' ? 'synthetic' : sourceType === 'docker' ? 'docker' : sourceType === 'ups' ? 'ups' : 'host'

  // Host filter only applies to agent rules.
  if (sourceType !== 'agent') {
    form.value.host_id = null
  }

  if (currentCat !== wantedCat) {
    const first = metricCards.value[0]
    if (first?.value) {
      form.value.metric = first.value
      onMetricChange()
    }
  }
}

function goNextStep(): void {
  if (!canProceedStep.value || step.value >= 3) return
  step.value += 1
}

function getMetricUnit(metric: string): string {
  return metricMetaByKey.value?.[metric]?.unit || getAlertMetricMeta(metric).unit
}

const currentMetricUnit = computed(() => getMetricUnit(form.value.metric))
</script>

<style scoped>
.alert-steps {
  display: grid;
  gap: 0.75rem;
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

/* This app is dark-only (data-bs-theme="dark" fixed in index.html), so a
   single un-scoped rule set is the actual styling — no [data-bs-theme='dark']
   selector needed (a prior light/dark split here left the two states out of
   sync: the "light" values below were dead, always shadowed by a
   higher-specificity dark override with different colors). */
.step-chip {
  align-items: center;
  background: var(--ss-chip-idle-bg);
  border: 1px solid var(--ss-chip-idle-border);
  border-radius: 0.6rem;
  color: var(--ss-chip-idle-text);
  display: flex;
  font-weight: 600;
  gap: 0.5rem;
  justify-content: center;
  min-height: 44px;
  padding: 0.4rem 0.6rem;
}

/* No --ss-* token matches this stepper's stronger-contrast highlight
   (deliberately higher opacity than --ss-accent-blue-bg, which is tuned for
   a subtler badge background) — a one-off exception rather than
   introducing a new token for a single use site. */
.step-chip.active {
  background: rgba(33, 118, 210, 0.28);
  border-color: var(--ss-accent-blue);
  color: var(--ss-accent-blue-text);
}

/* Same rationale as .step-chip.active above, vs. --ss-success-bg. */
.step-chip.done {
  background: rgba(56, 142, 99, 0.24);
  border-color: var(--ss-success-border);
  color: var(--ss-success-text);
}

.step-chip-index {
  background: rgba(255, 255, 255, 0.16);
  border-radius: 999px;
  display: inline-flex;
  font-size: 0.85rem;
  font-weight: 700;
  height: 24px;
  justify-content: center;
  width: 24px;
  /* stylelint-disable-next-line color-no-hex -- no existing --ss-* token
     matches this pale-blue index-badge text; a one-off exception rather
     than introducing a new token for a single use site. */
  color: #d6e4fb;
}


/* One line: numbers only, and the name of the step being filled. */
@media (max-width: 767.98px) {
  .alert-steps {
    display: flex;
    gap: 0.5rem;
  }

  .step-chip.active {
    flex: 1;
  }

  .step-chip:not(.active) .step-chip-label {
    display: none;
  }
}

@media (max-width: 575.98px) {
  .alert-presets .d-flex {
    flex-wrap: nowrap !important;
    overflow-x: auto;
  }

  .alert-presets .btn {
    flex: 0 0 auto;
  }

  .modal-footer .btn.alert-rule-cancel {
    margin-right: auto;
    border-color: transparent;
    background: transparent;
    box-shadow: none;
    color: var(--tblr-secondary);
  }
}
</style>






