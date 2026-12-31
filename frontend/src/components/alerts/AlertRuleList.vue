<template>
  <div class="card">
    <div class="card-header">
      <h3 class="card-title">
        {{ t('alerts.activeRulesTitle') }}
      </h3>
    </div>

    <div
      v-if="error"
      class="alert alert-danger m-3 mb-0"
    >
      {{ error }}
    </div>

    <div
      v-if="!fetched || (loading && !rules.length)"
      class="card-body"
    >
      <LoadingSkeleton variant="table" />
    </div>

    <div
      v-else-if="rules.length === 0"
      class="card-body"
    >
      <EmptyState
        :title="t('alerts.noRulesTitle')"
        :subtitle="isAdmin ? t('alerts.noRulesSubtitleAdmin') : t('alerts.noRulesSubtitleViewer')"
        :cta-label="isAdmin ? t('alerts.createFirstAlertCta') : ''"
        @cta="$emit('add')"
      />
    </div>

    <template v-else>
      <div class="d-md-none d-flex flex-wrap align-items-center justify-content-between gap-2 p-3 border-bottom">
        <SortSelect
          v-model:sort-key="sortKey"
          v-model:direction="sortDir"
          :options="sortOptions"
        />
      </div>
      <div class="table-responsive scroll-table">
        <table
          class="table table-vcenter card-table table-mobile-md"
          role="table"
        >
          <thead class="sticky-md-top">
            <tr>
              <th>{{ t('alerts.stateColumn') }}</th>
              <th>
                <SortableHeader
                  :label="t('alerts.nameColumn')"
                  :active="sortKey === 'name'"
                  :direction="sortDir"
                  @toggle="toggleSort('name')"
                />
              </th>
              <th>{{ t('alerts.sourceHostColumn') }}</th>
              <th>
                <SortableHeader
                  :label="t('alerts.metricColumn')"
                  :active="sortKey === 'metric'"
                  :direction="sortDir"
                  @toggle="toggleSort('metric')"
                />
              </th>
              <th>{{ t('alerts.conditionColumn') }}</th>
              <th>
                <SortableHeader
                  :label="t('alerts.durationColumn')"
                  :active="sortKey === 'duration_seconds'"
                  :direction="sortDir"
                  @toggle="toggleSort('duration_seconds')"
                />
              </th>
              <th>{{ t('alerts.channelsColumn') }}</th>
              <th class="w-1">
                {{ t('alerts.actionsColumn') }}
              </th>
            </tr>
          </thead>
          <tbody role="rowgroup">
            <tr
              v-for="rule in sortedRules"
              :key="rule.id"
              class="flex-row flex-wrap"
              :class="{ 'opacity-60': !rule.enabled }"
              role="row"
            >
              <td
                class="col-3 col-md-auto order-1 text-end text-md-start"
                role="cell"
              >
                <label
                  class="form-check form-switch m-0"
                  :title="isAdmin ? '' : t('alerts.adminOnlyTitle')"
                >
                  <input
                    class="form-check-input"
                    type="checkbox"
                    :checked="rule.enabled"
                    :disabled="!isAdmin"
                    :aria-label="rule.name || t('alerts.unnamedRule')"
                    @change="$emit('toggle', rule)"
                  >
                </label>
              </td>
              <td
                class="order-first col-9 col-md-auto"
                role="cell"
              >
                <div class="d-flex flex-wrap align-items-center gap-2">
                  <span class="fw-bold">{{ rule.name || t('alerts.unnamedRule') }}</span>
                  <span
                    v-if="(rule.active_incident_count ?? 0) > 0"
                    class="badge bg-danger-lt text-danger"
                    :title="t('alerts.activeIncidentsBadge', { count: rule.active_incident_count ?? 0 }, rule.active_incident_count ?? 0)"
                  >{{ t('alerts.activeIncidentsBadge', { count: rule.active_incident_count ?? 0 }, rule.active_incident_count ?? 0) }}</span>
                </div>
                <div
                  v-if="rule.last_fired"
                  class="text-muted small d-none d-md-block"
                >
                  {{ t('alerts.lastFiredLabel', { date: formatDate(rule.last_fired) }) }}
                </div>
              </td>
              <td
                class="order-2 flex-fill"
                role="cell"
              >
                <span
                  v-if="ruleSourceType(rule) === 'agent'"
                  class="badge bg-secondary-lt text-secondary"
                  :title="agentTargetHint(rule)"
                >{{ t('alerts.agentSourceLabel', { host: agentTargetLabel(rule) }) }}</span>
                <span
                  v-else-if="ruleSourceType(rule) === 'docker'"
                  class="badge bg-teal-lt text-teal"
                >{{ dockerScopeLabel(rule) }}</span>
                <span
                  v-else-if="ruleSourceType(rule) === 'synthetic'"
                  class="badge bg-purple-lt text-purple"
                >{{ t('alerts.syntheticLabel') }}</span>
                <span
                  v-else-if="ruleSourceType(rule) === 'ups'"
                  class="badge bg-orange-lt text-orange"
                >{{ upsScopeLabel(rule) }}</span>
                <span
                  v-else
                  class="badge bg-cyan-lt text-cyan"
                >{{ proxmoxScopeLabel(rule) }}</span>
              </td>
              <td
                class="order-2 flex-fill"
                role="cell"
              >
                <span
                  class="badge"
                  :class="getMetricBadgeClass(rule.metric)"
                >{{ getMetricLabel(rule.metric) }}</span>
              </td>
              <td
                class="order-2 flex-fill"
                role="cell"
              >
                <div
                  v-if="rule.metric === 'heartbeat_timeout'"
                  class="condition-cell"
                >
                  <code>{{ rule.operator }} {{ rule.threshold_crit }}s</code>
                </div>
                <span
                  v-else-if="ruleSourceType(rule) === 'ups'"
                  class="badge"
                  :class="rule.threshold_crit === 1 ? 'bg-danger-lt text-danger' : 'bg-warning-lt text-warning'"
                >{{ rule.threshold_crit === 1 ? t('alerts.warRoomCriticalColumn') : t('alerts.warRoomWarningColumn') }}</span>
                <div
                  v-else
                  class="condition-cell d-flex flex-wrap column-gap-2 d-md-block"
                >
                  <div><code>{{ rule.operator }} {{ rule.threshold_warn }}{{ getMetricUnit(rule.metric) }} (warn)</code></div>
                  <div><code>{{ rule.operator }} {{ rule.threshold_crit }}{{ getMetricUnit(rule.metric) }} (crit)</code></div>
                  <div class="text-muted small mt-1 d-none d-md-block">
                    {{ t('alerts.clearWarnLabel') }}
                    <code v-if="rule.threshold_clear_warn != null">{{ formatClearThreshold(rule, rule.threshold_clear_warn) }}</code>
                    <span v-else>{{ autoHysteresisHint(rule, 'warn') }}</span>
                  </div>
                  <div class="text-muted small d-none d-md-block">
                    {{ t('alerts.clearCritLabel') }}
                    <code v-if="rule.threshold_clear_crit != null">{{ formatClearThreshold(rule, rule.threshold_clear_crit) }}</code>
                    <span v-else>{{ autoHysteresisHint(rule, 'crit') }}</span>
                  </div>
                </div>
              </td>
              <td
                class="order-2 flex-fill"
                :data-label="t('alerts.durationColumn')"
                role="cell"
              >
                {{ formatDurationSecs(rule.duration_seconds) }}
              </td>
              <td
                class="order-2 flex-fill"
                :class="{ 'd-none d-md-table-cell': !rule.actions?.channels?.length && !rule.actions?.command_trigger }"
                role="cell"
              >
                <span
                  v-for="channel in rule.actions?.channels"
                  :key="channel"
                  class="badge me-1"
                  :class="notificationChannelBadgeClass(channel)"
                >
                  {{ channelLabel(channel) }}
                </span>
                <span
                  v-if="rule.actions?.command_trigger"
                  class="badge bg-orange-lt text-orange me-1"
                  :title="`${rule.actions.command_trigger.module}/${rule.actions.command_trigger.action}${rule.actions.command_trigger.target ? ' -> ' + rule.actions.command_trigger.target : ''}`"
                >
                  cmd
                </span>
              </td>
              <td
                class="order-2 flex-fill"
                role="cell"
              >
                <div
                  v-if="isAdmin"
                  class="btn-group"
                >
                  <button
                    type="button"
                    class="btn btn-icon btn-sm btn-ghost-secondary"
                    :title="t('alerts.editTooltip')"
                    :aria-label="t('alerts.editRuleAriaLabel')"
                    @click="$emit('edit', rule)"
                  >
                    <IconPencil
                      :size="14"
                      class="icon"
                    />
                  </button>
                  <button
                    type="button"
                    class="btn btn-icon btn-sm btn-ghost-danger"
                    :title="t('alerts.deleteTooltip')"
                    :aria-label="t('alerts.deleteRuleAriaLabel')"
                    @click="$emit('delete', rule)"
                  >
                    <IconTrash
                      :size="14"
                      class="icon"
                    />
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import EmptyState from '../EmptyState.vue'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import SortableHeader from '../common/SortableHeader.vue'
import SortSelect from '../../shared/ui/SortSelect.vue'
import { IconPencil, IconTrash } from '@tabler/icons-vue'
import { formatDurationSecs } from '../../utils/formatters'
import { getAlertMetricMeta } from '../../utils/alertMetrics'
import { notificationChannelBadgeClass } from '../../utils/categoryBadges'
import type { AlertRule, AlertScopeOption } from '../../types/alert'

const { t } = useI18n()

interface Host {
  id: string
  name?: string
}

function channelLabel(channel: string): string {
  if (channel === 'browser') return t('alerts.channelBrowserLabel')
  if (channel === 'smtp') return t('alerts.channelEmail')
  if (channel === 'ntfy') return t('alerts.channelNtfyShort')
  if (channel === 'notify') return t('alerts.channelNotify')
  if (channel === 'slack') return t('alerts.channelSlackLabel')
  if (channel === 'teams') return t('alerts.channelTeamsLabel')
  if (channel === 'discord') return t('alerts.channelDiscordLabel')
  return channel
}

const props = withDefaults(defineProps<{
  rules?: AlertRule[]
  hosts?: Host[]
  hostGroups?: { id: string; name: string }[]
  ups?: AlertScopeOption[]
  loading?: boolean
  fetched?: boolean
  error?: string
  isAdmin?: boolean
  formatDate: (d: string | undefined) => string
}>(), {
  rules: () => [],
  hosts: () => [],
  hostGroups: () => [],
  loading: false,
  fetched: false,
  error: '',
  isAdmin: false,
  ups: undefined,
})

defineEmits<{
  (e: 'add'): void
  (e: 'edit', rule: AlertRule): void
  (e: 'toggle', rule: AlertRule): void
  (e: 'delete', rule: AlertRule): void
}>()

type SortKey = 'name' | 'metric' | 'duration_seconds'
const sortKey = ref<SortKey>('name')
const sortDir = ref<'asc' | 'desc'>('asc')

function toggleSort(key: SortKey): void {
  if (sortKey.value === key) {
    sortDir.value = sortDir.value === 'asc' ? 'desc' : 'asc'
    return
  }
  sortKey.value = key
  sortDir.value = 'asc'
}

const sortOptions = computed(() => [
  { key: 'name' as const, label: t('alerts.nameColumn') },
  { key: 'metric' as const, label: t('alerts.metricColumn') },
  { key: 'duration_seconds' as const, label: t('alerts.durationColumn') },
])

const sortedRules = computed(() => {
  const dir = sortDir.value === 'asc' ? 1 : -1
  return [...props.rules].sort((a, b) => {
    if (sortKey.value === 'duration_seconds') {
      return ((a.duration_seconds ?? 0) - (b.duration_seconds ?? 0)) * dir
    }
    const av = sortKey.value === 'metric' ? getMetricLabel(a.metric) : (a.name || '')
    const bv = sortKey.value === 'metric' ? getMetricLabel(b.metric) : (b.name || '')
    return av.toLowerCase().localeCompare(bv.toLowerCase()) * dir
  })
})

// Group definitions are admin-only: a viewer gets a short label on the badge
// and the reason in its tooltip.
function isRestrictedGroup(rule: AlertRule): boolean {
  return !props.isAdmin && rule.target_type === 'group'
    && !props.hostGroups.some((g) => g.id === rule.host_group_id)
}

function agentTargetHint(rule: AlertRule): string | undefined {
  return isRestrictedGroup(rule) ? t('alerts.targetRestrictedGroupHint') : undefined
}

// Who an agent rule watches: a host, every host, a group or tags. Rules
// saved before targeting existed have no target_type (host_id decides).
function agentTargetLabel(rule: AlertRule): string {
  const target = rule.target_type || (rule.host_id ? 'host' : 'all')
  if (target === 'group') {
    const group = props.hostGroups.find((g) => g.id === rule.host_group_id)
    if (group) return t('alerts.targetGroupLabel', { name: group.name })
    return props.isAdmin ? t('alerts.targetUnknownGroupLabel') : t('alerts.targetRestrictedGroupLabel')
  }
  if (target === 'tag') {
    return t('alerts.targetTagsLabel', { tags: (rule.target_tags || []).join(', ') })
  }
  if (target === 'host' && rule.host_id) return getHostName(rule.host_id) || rule.host_id
  return t('alerts.allHostsBadge')
}

function getHostName(hostId: string | undefined): string | undefined {
  return hostId
    ? (Array.isArray(props.hosts) ? props.hosts.find((host) => host.id === hostId)?.name || hostId : hostId)
    : hostId
}

function getMetricLabel(metric: string): string {
  return getAlertMetricMeta(metric).label
}

function getMetricBadgeClass(metric: string): string {
  return getAlertMetricMeta(metric).badgeClass
}

function getMetricUnit(metric: string): string {
  return getAlertMetricMeta(metric).unit
}

function formatClearThreshold(rule: AlertRule, value: number): string {
  return `${rule.operator} ${value}${getMetricUnit(rule.metric)}`
}

function autoHysteresisHint(_rule: AlertRule, level: 'warn' | 'crit'): string {
  if (level === 'crit') {
    return t('alerts.autoResolveCrit')
  }
  return t('alerts.autoResolveOther')
}

function ruleSourceType(rule: AlertRule): string {
  if (rule?.source_type) return rule.source_type
  return String(rule?.metric || '').startsWith('proxmox_') ? 'proxmox' : 'agent'
}

function proxmoxScopeLabel(rule: AlertRule): string {
  const scope = rule?.proxmox_scope
  if (!scope || !scope.scope_mode || scope.scope_mode === 'global') return t('alerts.proxmoxCluster')
  if (scope.scope_mode === 'connection') return t('alerts.proxmoxConnection', { id: scope.connection_id || '' }).trim()
  if (scope.scope_mode === 'node') return t('alerts.proxmoxNode', { id: scope.node_id || '' }).trim()
  if (scope.scope_mode === 'guest') return t('alerts.proxmoxGuest', { id: scope.guest_id || '' }).trim()
  if (scope.scope_mode === 'storage') return t('alerts.proxmoxStorage', { id: scope.storage_id || '' }).trim()
  if (scope.scope_mode === 'disk') return t('alerts.proxmoxDisk', { id: scope.disk_id || '' }).trim()
  return t('alerts.proxmoxUnknownScope')
}

function upsScopeLabel(rule: AlertRule): string {
  const id = rule.ups_scope?.ups_id
  if (!id) return t('alerts.upsAllLabel')
  // Only an administrator receives the list of UPS a rule can name.
  if (!props.ups) return t('alerts.upsOneLabel')
  return props.ups.find((u) => u.id === id)?.label ?? t('alerts.upsUnknownLabel')
}

function dockerScopeLabel(rule: AlertRule): string {
  const scope = rule?.docker_scope
  if (!scope) return t('alerts.dockerLabel')
  if (scope.scope_mode === 'compose_project') return t('alerts.dockerComposeLabel', { project: scope.project_name || t('alerts.dockerUnknownProject') })
  if (scope.scope_mode === 'container') return t('alerts.dockerContainerLabel')
  return t('alerts.dockerAllContainersLabel')
}
</script>

<style scoped>
.condition-cell {
  line-height: 1.4;
}
</style>
