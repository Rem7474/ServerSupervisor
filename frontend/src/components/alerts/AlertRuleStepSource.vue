<template>
  <div>
    <div class="mb-3">
      <label
        for="alert-source-name"
        class="form-label required"
      >{{ t('alerts.sourceNameLabel') }}</label>
      <input
        id="alert-source-name"
        v-model="nameModel"
        type="text"
        class="form-control"
        :placeholder="t('alerts.sourceNamePlaceholder')"
      >
    </div>

    <div class="mb-3">
      <div class="form-label required">
        {{ t('alerts.sourceDataLabel') }}
      </div>
      <div
        class="btn-group w-100 flex-wrap"
        role="group"
        :aria-label="t('common.sourceType')"
      >
        <button
          type="button"
          class="btn"
          :class="form.source_type === 'agent' ? 'btn-primary' : 'btn-outline-primary'"
          @click="emit('set-source-type', 'agent')"
        >
          {{ t('alerts.sourceTypeAgentLabel') }}
        </button>
        <button
          type="button"
          class="btn"
          :class="form.source_type === 'proxmox' ? 'btn-primary' : 'btn-outline-primary'"
          @click="emit('set-source-type', 'proxmox')"
        >
          {{ t('alerts.sourceTypeProxmoxLabel') }}
        </button>
        <button
          type="button"
          class="btn"
          :class="form.source_type === 'synthetic' ? 'btn-primary' : 'btn-outline-primary'"
          @click="emit('set-source-type', 'synthetic')"
        >
          {{ t('alerts.sourceTypeSyntheticLabel') }}
        </button>
        <button
          type="button"
          class="btn"
          :class="form.source_type === 'docker' ? 'btn-primary' : 'btn-outline-primary'"
          @click="emit('set-source-type', 'docker')"
        >
          🐳 {{ t('alerts.sourceTypeDockerLabel') }}
        </button>
        <button
          type="button"
          class="btn"
          :class="form.source_type === 'ups' ? 'btn-primary' : 'btn-outline-primary'"
          @click="emit('set-source-type', 'ups')"
        >
          {{ t('alerts.sourceTypeUPSLabel') }}
        </button>
      </div>
    </div>

    <fieldset
      v-if="form.source_type === 'agent'"
      class="mb-3"
    >
      <legend class="form-label">
        {{ t('alerts.sourceTargetLabel') }}
      </legend>
      <div
        class="btn-group w-100 mb-2"
        role="group"
        :aria-label="t('alerts.sourceTargetLabel')"
      >
        <button
          v-for="option in targetOptions"
          :key="option.value"
          type="button"
          class="btn btn-sm"
          :class="form.target_type === option.value ? 'btn-primary' : 'btn-outline-primary'"
          :aria-pressed="form.target_type === option.value"
          :disabled="!metricSupportsHostFilter && option.value !== 'all'"
          @click="setTargetType(option.value)"
        >
          {{ option.label }}
        </button>
      </div>

      <div v-if="form.target_type === 'host'">
        <label
          for="alert-source-host-id"
          class="form-label"
        >{{ t('alerts.sourceTargetHostLabel') }}</label>
        <select
          id="alert-source-host-id"
          v-model="hostIdModel"
          class="form-select"
        >
          <option
            :value="null"
            disabled
          >
            {{ t('alerts.sourceTargetHostPlaceholder') }}
          </option>
          <option
            v-for="host in hosts"
            :key="host.id"
            :value="host.id"
          >
            {{ host.name }}
          </option>
        </select>
      </div>

      <div v-else-if="form.target_type === 'group'">
        <label
          for="alert-source-host-group"
          class="form-label"
        >{{ t('alerts.sourceTargetGroupLabel') }}</label>
        <select
          id="alert-source-host-group"
          v-model="hostGroupIdModel"
          class="form-select"
        >
          <option
            :value="null"
            disabled
          >
            {{ t('alerts.sourceTargetGroupPlaceholder') }}
          </option>
          <option
            v-for="group in hostGroups"
            :key="group.id"
            :value="group.id"
          >
            {{ t('alerts.sourceTargetGroupOption', { name: group.name, count: group.member_ids.length }, group.member_ids.length) }}
          </option>
        </select>
        <small
          v-if="hostGroups.length === 0"
          class="form-hint"
        >{{ t('alerts.sourceTargetNoGroupsHint') }}</small>
      </div>

      <div v-else-if="form.target_type === 'tag'">
        <div
          v-if="availableTags.length"
          class="d-flex flex-wrap gap-2"
          role="group"
          :aria-label="t('alerts.sourceTargetTagsLabel')"
        >
          <label
            v-for="tag in availableTags"
            :key="tag"
            class="form-check form-check-inline m-0"
          >
            <input
              class="form-check-input"
              type="checkbox"
              :checked="form.target_tags.some(x => x.toLowerCase() === tag.toLowerCase())"
              @change="toggleTargetTag(tag)"
            >
            <span class="form-check-label">{{ tag }}</span>
          </label>
        </div>
        <small
          v-else
          class="form-hint"
        >{{ t('alerts.sourceTargetNoTagsHint') }}</small>
      </div>

      <small
        v-if="!metricSupportsHostFilter"
        :id="`host-filter-hint-${rule?.id || 'new'}`"
        class="form-hint"
      >{{ t('alerts.sourceHostFilterHint') }}</small>
      <small
        v-else-if="targetPreview !== null"
        class="form-hint"
        aria-live="polite"
      >{{ t('alerts.sourceTargetPreview', { count: targetPreview }, targetPreview) }}</small>
    </fieldset>


    <div class="mb-2 fw-semibold">
      {{ t('alerts.sourceChooseMetricLabel') }}
    </div>
    <div
      v-if="capabilitiesLoading"
      class="alert alert-info py-2 small mb-2"
    >
      {{ t('alerts.sourceLoadingMetricsMsg') }}
    </div>
    <div
      v-else-if="capabilitiesError"
      class="alert alert-warning py-2 small mb-2"
    >
      {{ capabilitiesError }}
    </div>
    <div
      v-if="form.host_id && hostMetricsLoading"
      class="alert alert-info py-2 small mb-2"
    >
      {{ t('alerts.sourceLoadingHostMetricsMsg') }}
    </div>
    <div
      v-else-if="form.host_id && hostMetricsError"
      class="alert alert-warning py-2 small mb-2"
    >
      {{ hostMetricsError }}
    </div>
    <div
      v-else-if="form.host_id && hostMetrics?.metrics && hostMetrics.metrics.length < (capabilities?.metrics?.length || 0)"
      class="alert alert-info py-2 small mb-2"
    >
      {{ t('alerts.sourceHostMetricsCountInfo', { n: hostMetrics?.metrics?.length ?? 0 }, hostMetrics?.metrics?.length ?? 0) }}
    </div>
    <div class="metric-grid">
      <button
        v-for="metric in metricCards"
        :key="metric.value"
        type="button"
        class="metric-card"
        :class="{ selected: form.metric === metric.value }"
        @click="emit('select-metric', metric.value)"
      >
        <span class="metric-icon">{{ metric.icon }}</span>
        <span class="metric-label">{{ metric.label }}</span>
      </button>
    </div>
    <div
      v-if="isProxmoxMetric(form.metric)"
      class="row g-2 mt-2"
    >
      <div class="col-md-4">
        <label
          for="alert-source-proxmox-scope-mode"
          class="form-label"
        >{{ t('alerts.sourceProxmoxScopeLabel') }}</label>
        <select
          id="alert-source-proxmox-scope-mode"
          v-model="proxmoxScopeModeModel"
          class="form-select"
        >
          <option value="global">
            {{ t('alerts.sourceScopeGlobalOption') }}
          </option>
          <option
            v-if="!metricAllowsGuestScope"
            value="connection"
          >
            {{ t('alerts.sourceScopeConnectionLabel') }}
          </option>
          <option
            v-if="!metricAllowsGuestScope && !form.metric.startsWith('pve_firewall_')"
            value="node"
          >
            {{ t('alerts.sourceScopeNodeLabel') }}
          </option>
          <option
            v-if="metricAllowsGuestScope"
            value="guest"
          >
            {{ t('alerts.sourceScopeGuestLabel') }}
          </option>
          <option
            v-if="metricAllowsStorageScope"
            value="storage"
          >
            {{ t('alerts.conditionsStorageColumnLabel') }}
          </option>
          <option
            v-if="metricAllowsDiskScope"
            value="disk"
          >
            {{ t('alerts.sourceScopeDiskLabel') }}
          </option>
        </select>
      </div>
      <div
        v-if="!metricAllowsGuestScope && form.proxmox_scope.scope_mode === 'connection'"
        class="col-md-8"
      >
        <label
          for="alert-source-proxmox-connection"
          class="form-label"
        >{{ t('alerts.sourceScopeConnectionLabel') }}</label>
        <select
          id="alert-source-proxmox-connection"
          v-model="proxmoxConnectionIdModel"
          class="form-select"
        >
          <option value="">
            {{ t('alerts.sourceSelectPlaceholderOption') }}
          </option>
          <option
            v-for="opt in proxmoxConnections"
            :key="opt.id"
            :value="opt.id"
          >
            {{ opt.label }}
          </option>
        </select>
      </div>
      <div
        v-if="!metricAllowsGuestScope && form.proxmox_scope.scope_mode === 'node'"
        class="col-md-8"
      >
        <label
          for="alert-source-proxmox-node"
          class="form-label"
        >{{ t('alerts.sourceScopeNodeLabel') }}</label>
        <select
          id="alert-source-proxmox-node"
          v-model="proxmoxNodeIdModel"
          class="form-select"
        >
          <option value="">
            {{ t('alerts.sourceSelectPlaceholderOption') }}
          </option>
          <option
            v-for="opt in proxmoxNodes"
            :key="opt.id"
            :value="opt.id"
          >
            {{ opt.label }}
          </option>
        </select>
      </div>
      <div
        v-if="metricAllowsGuestScope && form.proxmox_scope.scope_mode === 'guest'"
        class="col-md-8"
      >
        <label
          for="alert-source-proxmox-guest"
          class="form-label"
        >{{ t('alerts.sourceScopeGuestLabel') }}</label>
        <select
          id="alert-source-proxmox-guest"
          v-model="proxmoxGuestIdModel"
          class="form-select"
        >
          <option value="">
            {{ t('alerts.sourceSelectPlaceholderOption') }}
          </option>
          <option
            v-for="opt in proxmoxGuests"
            :key="opt.id"
            :value="opt.id"
          >
            {{ opt.label }}
          </option>
        </select>
      </div>
      <div
        v-if="metricAllowsStorageScope && form.proxmox_scope.scope_mode === 'storage'"
        class="col-md-8"
      >
        <label
          for="alert-source-proxmox-storage"
          class="form-label"
        >{{ t('alerts.conditionsStorageColumnLabel') }}</label>
        <select
          id="alert-source-proxmox-storage"
          v-model="proxmoxStorageIdModel"
          class="form-select"
        >
          <option value="">
            {{ t('alerts.sourceSelectPlaceholderOption') }}
          </option>
          <option
            v-for="opt in proxmoxStorages"
            :key="opt.id"
            :value="opt.id"
          >
            {{ opt.label }}
          </option>
        </select>
      </div>
      <div
        v-if="metricAllowsDiskScope && form.proxmox_scope.scope_mode === 'disk'"
        class="col-md-8"
      >
        <label
          for="alert-source-proxmox-disk"
          class="form-label"
        >{{ t('alerts.sourceScopeDiskLabel') }}</label>
        <select
          id="alert-source-proxmox-disk"
          v-model="proxmoxDiskIdModel"
          class="form-select"
        >
          <option value="">
            {{ t('alerts.sourceSelectPlaceholderOption') }}
          </option>
          <option
            v-for="opt in proxmoxDisks"
            :key="opt.id"
            :value="opt.id"
          >
            {{ opt.label }}
          </option>
        </select>
      </div>
      <div class="col-12">
        <small
          :id="`proxmox-scope-hint-${rule?.id || 'new'}`"
          class="form-hint d-block"
        >
          {{ t('alerts.sourceProxmoxScopeHint') }}
        </small>
      </div>
    </div>
    <div
      v-if="isDockerMetric(form.metric)"
      class="row g-2 mt-2"
    >
      <div class="col-md-4">
        <label
          for="alert-source-docker-host"
          class="form-label required"
        >{{ t('alerts.hostLabel') }}</label>
        <select
          id="alert-source-docker-host"
          :value="form.docker_scope.host_id"
          class="form-select"
          @change="onDockerHostChange"
        >
          <option value="">
            {{ t('alerts.sourceSelectHostPlaceholder') }}
          </option>
          <option
            v-for="h in dockerHosts"
            :key="h.host_id"
            :value="h.host_id"
          >
            {{ h.host_name }}
          </option>
        </select>
        <div
          v-if="dockerCapabilitiesLoading"
          class="form-hint"
        >
          {{ t('alerts.sourceDockerLoadingMsg') }}
        </div>
      </div>
      <!-- Scope selector: shown for docker_container_state, hidden for docker_compose_degraded_services (forced compose_project) -->
      <div
        v-if="form.metric !== 'docker_compose_degraded_services'"
        class="col-md-4"
      >
        <label
          for="alert-source-docker-scope-mode"
          class="form-label"
        >{{ t('alerts.sourceDockerScopeLabel') }}</label>
        <select
          id="alert-source-docker-scope-mode"
          :value="form.docker_scope.scope_mode"
          class="form-select"
          @change="onDockerScopeModeChange"
        >
          <option value="host">
            {{ t('alerts.sourceAllContainersOption') }}
          </option>
          <option value="container">
            {{ t('alerts.sourceSpecificContainerOption') }}
          </option>
        </select>
      </div>
      <div
        v-if="form.docker_scope.scope_mode === 'container' && form.docker_scope.host_id"
        class="col-md-8"
      >
        <div class="form-label required">
          {{ t('alerts.sourceContainersLabel') }}
        </div>
        <div
          v-if="(selectedDockerHost?.containers || []).length === 0"
          class="form-hint"
        >
          {{ t('alerts.sourceNoContainersMsg') }}
        </div>
        <div
          v-else
          class="border rounded p-2 d-flex flex-wrap gap-2 docker-container-checklist"
        >
          <label
            v-for="c in selectedDockerHost?.containers || []"
            :key="c.id"
            class="form-check form-check-inline mb-0"
          >
            <input
              type="checkbox"
              class="form-check-input"
              :checked="form.docker_scope.container_ids.includes(c.id)"
              @change="toggleContainer(c.id, ($event.target as HTMLInputElement).checked)"
            >
            <span class="form-check-label">
              {{ c.name }} <template v-if="c.state !== 'running'">
                ({{ getEntityStateLabel(c.state) }})
              </template>
            </span>
          </label>
        </div>
        <div
          v-if="form.docker_scope.container_ids.length === 0"
          class="text-warning small mt-1"
        >
          {{ t('alerts.sourceSelectContainerWarning') }}
        </div>
      </div>
      <div
        v-if="form.metric === 'docker_compose_degraded_services' && form.docker_scope.host_id"
        class="col-md-4"
      >
        <label
          for="alert-source-docker-project"
          class="form-label required"
        >{{ t('alerts.conditionsComposeProjectColumnLabel') }}</label>
        <select
          id="alert-source-docker-project"
          v-model="dockerProjectNameModel"
          class="form-select"
        >
          <option value="">
            {{ t('alerts.sourceSelectPlaceholderOption') }}
          </option>
          <option
            v-for="p in selectedDockerHost?.projects || []"
            :key="p.name"
            :value="p.name"
          >
            {{ p.name }} ({{ t('alerts.sourceComposeProjectServiceCount', { count: p.services.length }, p.services.length) }})
          </option>
        </select>
      </div>
      <div
        v-if="form.metric === 'docker_container_state' && form.docker_scope.scope_mode === 'host'"
        class="col-12"
      >
        <small class="form-hint">{{ t('alerts.sourceDockerHostScopeHint') }}</small>
      </div>
      <div
        v-if="form.metric === 'docker_compose_degraded_services'"
        class="col-12"
      >
        <small class="form-hint">{{ t('alerts.sourceDockerComposeScopeHint') }}</small>
      </div>
    </div>

    <div
      v-if="form.source_type === 'ups'"
      class="mt-3"
    >
      <label
        for="alert-source-ups"
        class="form-label"
      >{{ t('alerts.sourceUPSLabel') }}</label>
      <select
        id="alert-source-ups"
        class="form-select"
        :value="form.ups_scope.ups_id"
        @change="updateForm('ups_scope', { ups_id: ($event.target as HTMLSelectElement).value })"
      >
        <option value="">
          {{ t('alerts.upsAllLabel') }}
        </option>
        <option
          v-for="u in ups"
          :key="u.id"
          :value="u.id"
        >
          {{ u.label }}
        </option>
        <option
          v-if="form.ups_scope.ups_id && !(ups ?? []).some((u) => u.id === form.ups_scope.ups_id)"
          :value="form.ups_scope.ups_id"
        >
          {{ t('alerts.upsUnknownLabel') }}
        </option>
      </select>
      <small
        v-if="!ups?.length"
        class="form-hint"
      >{{ t('alerts.sourceNoUPSHint') }}</small>
    </div>

    <div
      v-if="form.metric === 'proxmox_storage_percent'"
      class="text-secondary small mt-2"
    >
      {{ t('alerts.sourceProxmoxStorageGlobalHint') }}
    </div>
    <div
      v-else-if="form.metric === 'disk_smart_status'"
      class="text-secondary small mt-2"
    >
      {{ t('alerts.sourceDiskSmartHint') }}
    </div>
    <div
      v-else-if="form.metric === 'docker_container_not_running'"
      class="text-secondary small mt-2"
    >
      {{ t('alerts.sourceDockerNotRunningHint') }}
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AgentTargetType, AlertRuleFormData, AlertRuleSource, DockerScope } from '../../composables/useAlertRuleForm'
import { collectHostTags, hostHasTag } from '../../utils/tags'
import { getAlertMetricMeta } from '../../utils/alertMetrics'
import { getEntityStateLabel } from '../../utils/statusClasses'
import type { AlertRuleCapabilities, AlertHostCapabilities, AlertScopeOption, AlertDockerHostScope } from '../../types/alert'

interface MetricCard { value: string; label: string; icon: string }
interface HostOption { id: string; name: string; tags?: string[] | null }
interface HostGroupOption { id: string; name: string; member_ids: string[] }

const props = defineProps<{
  form: AlertRuleFormData
  rule?: { id?: number | string } | null
  hosts: HostOption[]
  hostGroups?: HostGroupOption[]
  capabilities?: Pick<AlertRuleCapabilities, 'metrics'> | null
  capabilitiesLoading?: boolean
  capabilitiesError?: string
  hostMetrics?: Pick<AlertHostCapabilities, 'metrics'> | null
  hostMetricsLoading?: boolean
  hostMetricsError?: string
  metricCards: MetricCard[]
  metricSupportsHostFilter: boolean
  metricAllowsGuestScope: boolean
  metricAllowsStorageScope: boolean
  metricAllowsDiskScope: boolean
  proxmoxConnections: AlertScopeOption[]
  proxmoxNodes: AlertScopeOption[]
  proxmoxStorages: AlertScopeOption[]
  proxmoxGuests: AlertScopeOption[]
  proxmoxDisks: AlertScopeOption[]
  dockerHosts: AlertDockerHostScope[]
  ups?: AlertScopeOption[]
  dockerCapabilitiesLoading?: boolean
}>()

const emit = defineEmits<{
  (e: 'select-metric', value: string): void
  (e: 'set-source-type', value: AlertRuleSource): void
  (e: 'update:form', value: AlertRuleFormData): void
}>()

const { t } = useI18n()

// ── Shared form-field emit helpers ───────────────────────────────────
// The `form` prop is owned by the parent (AlertRuleModal, via
// useAlertRuleForm). This component never mutates it in place — every
// field write emits a whole-object replacement for the parent to apply
// (bound as `v-model:form` there), which also keeps sibling reads (e.g.
// AlertRuleStepConditions) consistent.

function updateForm<K extends keyof AlertRuleFormData>(key: K, value: AlertRuleFormData[K]): void {
  emit('update:form', { ...props.form, [key]: value })
}

function updateProxmoxScope<K extends keyof AlertRuleFormData['proxmox_scope']>(
  key: K,
  value: AlertRuleFormData['proxmox_scope'][K],
): void {
  emit('update:form', { ...props.form, proxmox_scope: { ...props.form.proxmox_scope, [key]: value } })
}

function updateDockerScope<K extends keyof DockerScope>(key: K, value: DockerScope[K]): void {
  emit('update:form', { ...props.form, docker_scope: { ...props.form.docker_scope, [key]: value } })
}

function fieldModel<K extends keyof AlertRuleFormData>(key: K) {
  return computed<AlertRuleFormData[K]>({
    get: () => props.form[key],
    set: (value) => updateForm(key, value),
  })
}

function proxmoxScopeModel<K extends keyof AlertRuleFormData['proxmox_scope']>(key: K) {
  return computed<AlertRuleFormData['proxmox_scope'][K]>({
    get: () => props.form.proxmox_scope[key],
    set: (value) => updateProxmoxScope(key, value),
  })
}

function dockerScopeModel<K extends keyof DockerScope>(key: K) {
  return computed<DockerScope[K]>({
    get: () => props.form.docker_scope[key],
    set: (value) => updateDockerScope(key, value),
  })
}

const nameModel = fieldModel('name')
const hostIdModel = fieldModel('host_id')
const hostGroupIdModel = fieldModel('host_group_id')

const hostGroups = computed(() => props.hostGroups ?? [])
// Host tags plus the tags the rule already targets: a tag no host carries any
// more stays listed (checked) so it can still be seen and unticked.
const availableTags = computed(() => collectHostTags([...props.hosts, { tags: props.form.target_tags }]))

const targetOptions = computed<{ value: AgentTargetType; label: string }[]>(() => [
  { value: 'all', label: t('alerts.targetAll') },
  { value: 'host', label: t('alerts.targetHost') },
  { value: 'group', label: t('alerts.targetGroup') },
  { value: 'tag', label: t('alerts.targetTag') },
])

// Switching the target type drops the fields the new type does not use, in
// the same emit, so a stale host/group/tag never rides along to the server.
function setTargetType(value: AgentTargetType): void {
  emit('update:form', {
    ...props.form,
    target_type: value,
    host_id: value === 'host' ? props.form.host_id : null,
    host_group_id: value === 'group' ? props.form.host_group_id : null,
    target_tags: value === 'tag' ? props.form.target_tags : [],
  })
}

function toggleTargetTag(tag: string): void {
  const has = props.form.target_tags.some(x => x.toLowerCase() === tag.toLowerCase())
  updateForm('target_tags', has
    ? props.form.target_tags.filter(x => x.toLowerCase() !== tag.toLowerCase())
    : [...props.form.target_tags, tag])
}

// Number of hosts the tag/group target covers right now (null for host/all).
const targetPreview = computed<number | null>(() => {
  if (props.form.target_type === 'tag') {
    if (props.form.target_tags.length === 0) return null
    return props.hosts.filter(h => props.form.target_tags.some(tag => hostHasTag(h, tag))).length
  }
  if (props.form.target_type === 'group') {
    const group = hostGroups.value.find(g => g.id === props.form.host_group_id)
    return group ? group.member_ids.length : null
  }
  return null
})
const proxmoxScopeModeModel = proxmoxScopeModel('scope_mode')
const proxmoxConnectionIdModel = proxmoxScopeModel('connection_id')
const proxmoxNodeIdModel = proxmoxScopeModel('node_id')
const proxmoxGuestIdModel = proxmoxScopeModel('guest_id')
const proxmoxStorageIdModel = proxmoxScopeModel('storage_id')
const proxmoxDiskIdModel = proxmoxScopeModel('disk_id')
const dockerProjectNameModel = dockerScopeModel('project_name')

function isProxmoxMetric(metric: string): boolean {
  return getAlertMetricMeta(metric).category === 'proxmox'
}

function isDockerMetric(metric: string): boolean {
  return getAlertMetricMeta(metric).category === 'docker'
}

const selectedDockerHost = computed(() =>
  props.dockerHosts.find(h => h.host_id === props.form.docker_scope?.host_id) ?? null
)

// Changing the host or the scope mode resets the container/project
// selection in the same atomic update as the field itself — reading
// `event.target.value` directly (rather than the prop, which may not have
// propagated back down yet at this point in the native change handler)
// keeps the whole docker_scope patch consistent in one emit.
function onDockerHostChange(event: Event): void {
  const hostId = (event.target as HTMLSelectElement).value
  emit('update:form', {
    ...props.form,
    docker_scope: {
      ...props.form.docker_scope,
      host_id: hostId,
      container_id: '',
      container_ids: [],
      project_name: '',
    },
  })
}

function onDockerScopeModeChange(event: Event): void {
  const scopeMode = (event.target as HTMLSelectElement).value
  emit('update:form', {
    ...props.form,
    docker_scope: {
      ...props.form.docker_scope,
      scope_mode: scopeMode,
      container_id: '',
      container_ids: [],
      project_name: '',
    },
  })
}

function toggleContainer(containerId: string, checked: boolean): void {
  const current = props.form.docker_scope.container_ids
  const next = checked
    ? (current.includes(containerId) ? current : [...current, containerId])
    : current.filter((id) => id !== containerId)
  updateDockerScope('container_ids', next)
}
</script>

<style scoped>
.metric-grid {
  display: grid;
  gap: 0.8rem;
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

/* This app is dark-only (data-bs-theme="dark" fixed in index.html), so a
   single un-scoped rule set is the actual styling — no [data-bs-theme='dark']
   selector needed (a light/dark split here left the two states out of sync:
   the "light" values below were dead, always shadowed by a
   higher-specificity dark override with different colors — same pattern
   already cleaned up in AlertRuleModal's step chips). */
.metric-card {
  align-items: center;
  background: var(--ss-chip-idle-bg);
  border: 1px solid var(--ss-chip-idle-border);
  border-radius: 0.8rem;
  cursor: pointer;
  display: flex;
  flex-direction: column;
  gap: 0.35rem;
  justify-content: center;
  min-height: 90px;
  padding: 0.8rem;
  transition: all 0.15s ease;
}

.metric-card:hover {
  border-color: var(--ss-accent-blue-soft);
  box-shadow: 0 2px 10px rgba(66, 132, 245, 0.18);
}

.metric-card.selected {
  background: linear-gradient(160deg, rgba(33, 118, 210, 0.34) 0%, rgba(18, 79, 150, 0.2) 100%);
  border-color: var(--ss-accent-blue);
  box-shadow: inset 0 0 0 1px var(--ss-accent-blue);
}

.metric-icon {
  font-size: 1.2rem;
  line-height: 1;
}

.docker-container-checklist {
  max-height: 12rem;
  overflow-y: auto;
}

.metric-label {
  color: var(--tblr-body-color);
  font-size: 0.92rem;
  font-weight: 600;
}

@media (max-width: 768px) {
  .metric-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
