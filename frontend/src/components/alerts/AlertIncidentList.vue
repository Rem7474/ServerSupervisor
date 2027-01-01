<template>
  <div class="card">
    <!-- The tab already names this card: a phone keeps the screen for the filters and the list. -->
    <div class="card-header d-none d-md-flex flex-column flex-lg-row align-items-start align-items-lg-center justify-content-between gap-3">
      <div>
        <h3 class="card-title mb-1">
          {{ t('alerts.notificationHistoryPageTitle') }}
        </h3>
        <div class="text-muted small">
          {{ t('alerts.incidentListSubtitle') }}
        </div>
      </div>
      <div class="d-flex flex-wrap align-items-center gap-2">
        <BadgePill
          v-if="activeIncidentCount > 0"
          :text="t('alerts.activeIncidentsBadge', { count: activeIncidentCount }, activeIncidentCount)"
          tone="danger"
          compact
        />
        <BadgePill
          :text="incidentCountLabel"
          tone="secondary"
          compact
        />
      </div>
    </div>

    <div class="card-body border-bottom py-3">
      <div class="row g-2 g-md-3 align-items-end">
        <div class="col-12 col-xl-4">
          <label
            :for="`${uid}-1`"
            class="form-label text-muted small mb-2 d-none d-md-block"
          >
            {{ t('alerts.searchLabel') }}
          </label>
          <div class="input-icon">
            <span class="input-icon-addon">
              <IconSearch
                :size="16"
                class="icon"
              />
            </span>
            <input
              :id="`${uid}-1`"
              v-model="searchQuery"
              type="text"
              class="form-control"
              :placeholder="t('alerts.incidentSearchPlaceholder')"
              :aria-label="t('alerts.searchLabel')"
              autocapitalize="none"
              autocorrect="off"
              spellcheck="false"
              enterkeyhint="search"
            >
            <button
              v-if="searchQuery"
              class="btn btn-icon"
              type="button"
              :aria-label="t('alerts.clearSearchAriaLabel')"
              @click="clearSearch"
            >
              <IconX
                :size="16"
                class="icon"
              />
            </button>
          </div>
        </div>
        <div class="col-12 col-xl-8">
          <div class="d-flex flex-wrap gap-2 d-md-none">
            <select
              class="form-select w-auto flex-fill"
              :value="filterType"
              :aria-label="t('alerts.typeFilterLabel')"
              @change="setTypeFilter(($event.target as HTMLSelectElement).value)"
            >
              <option
                v-for="opt in TYPE_FILTERS"
                :key="opt.value"
                :value="opt.value"
              >
                {{ opt.value === 'all' ? `${t('alerts.typeFilterLabel')} ${t(opt.labelKey)}` : t(opt.labelKey) }}
              </option>
            </select>
            <select
              class="form-select w-auto flex-fill"
              :value="filterStatus"
              :aria-label="t('alerts.statusFilterLabel')"
              @change="setStatusFilter(($event.target as HTMLSelectElement).value)"
            >
              <option
                v-for="opt in STATUS_FILTERS"
                :key="opt.value"
                :value="opt.value"
              >
                {{ t(opt.labelKey) }}
              </option>
            </select>
          </div>
          <div class="d-none d-md-flex flex-wrap align-items-center justify-content-xl-end gap-3">
            <div class="d-flex flex-wrap align-items-center gap-2">
              <span class="text-muted small me-1 fw-semibold">{{ t('alerts.typeFilterLabel') }}</span>
              <button
                v-for="opt in TYPE_FILTERS"
                :key="opt.value"
                type="button"
                class="btn btn-sm rounded-pill"
                :class="filterType === opt.value ? opt.activeClass : 'btn-ghost-secondary'"
                @click="setTypeFilter(opt.value)"
              >
                {{ t(opt.labelKey) }}
              </button>
            </div>
            <div class="vr opacity-50 d-none d-xl-block" />
            <div class="d-flex flex-wrap align-items-center gap-2">
              <span class="text-muted small me-1 fw-semibold">{{ t('alerts.statusFilterLabel') }}</span>
              <button
                v-for="opt in STATUS_FILTERS"
                :key="opt.value"
                type="button"
                class="btn btn-sm rounded-pill"
                :class="filterStatus === opt.value ? opt.activeClass : 'btn-ghost-secondary'"
                @click="setStatusFilter(opt.value)"
              >
                {{ t(opt.labelKey) }}
              </button>
            </div>
          </div>
        </div>
        <div class="col-12 d-flex flex-wrap align-items-center gap-2">
          <span class="text-muted small me-1 d-none d-md-inline">
            {{ t('alerts.quickActionsLabel') }}
          </span>
          <button
            type="button"
            class="btn btn-sm btn-ghost-secondary"
            :disabled="markingRead"
            @click="$emit('mark-all-read')"
          >
            <IconCheck
              :size="16"
              class="icon me-1"
            />
            {{ t('alerts.markAllReadButton') }}
          </button>
          <button
            type="button"
            class="btn btn-sm btn-ghost-secondary"
            :title="groupByHost ? t('alerts.showChronologicalTitle') : t('alerts.groupByHostLabel')"
            @click="groupByHost = !groupByHost"
          >
            <IconStack2
              v-if="!groupByHost"
              :size="14"
              class="icon me-1"
            />
            <IconList
              v-else
              :size="14"
              class="icon me-1"
            />
            {{ groupByHost ? t('alerts.chronologicalViewLabel') : t('alerts.groupByHostLabel') }}
          </button>
          <button
            v-if="hasActiveFilters"
            class="btn btn-sm"
            type="button"
            @click="resetFilters"
          >
            {{ t('alerts.resetButton') }}
          </button>
          <span class="d-none d-md-inline ms-auto text-secondary small text-nowrap">
            {{ incidentCountLabel }}
          </span>
        </div>
      </div>
    </div>

    <div
      v-if="loading && !incidents.length"
      class="card-body"
    >
      <LoadingSkeleton variant="list" />
    </div>
    <div
      v-else-if="error"
      class="card-body text-center py-5 text-danger"
    >
      {{ error }}
    </div>
    <div
      v-else-if="incidents.length === 0"
      class="card-body"
    >
      <EmptyState
        :icon="IconBell"
        :title="t('alerts.noNotificationsTitle')"
        :subtitle="t('alerts.noNotificationsSubtitle')"
      />
    </div>
    <div
      v-else-if="filteredIncidents.length === 0"
      class="card-body"
    >
      <EmptyState
        :icon="IconBell"
        :title="t('alerts.noMatchTitle')"
        :subtitle="t('alerts.noMatchSubtitle')"
        :cta-label="hasActiveFilters ? t('alerts.resetButton') : ''"
        @cta="resetFilters"
      />
    </div>
    <template v-else>
      <PhoneListHeader :label="incidentCountLabel">
        <SortSelect
          v-model:sort-key="sortKey"
          v-model:direction="sortDir"
          class="btn-sm"
          :options="sortOptions"
        />
      </PhoneListHeader>
      <div class="table-responsive scroll-table">
        <table
          class="table table-vcenter card-table table-mobile-md"
          role="table"
        >
          <thead class="sticky-md-top">
            <tr>
              <th class="w-1">
                {{ t('alerts.stateColumn') }}
              </th>
              <th>{{ t('alerts.typeColumn') }}</th>
              <th>{{ t('alerts.elementColumn') }}</th>
              <th>{{ t('alerts.sourceColumn') }}</th>
              <th>{{ t('alerts.detailsColumn') }}</th>
              <th>
                <SortableHeader
                  :label="t('alerts.triggeredColumn')"
                  :active="sortKey === 'triggered_at'"
                  :direction="sortDir"
                  @toggle="toggleSort('triggered_at')"
                />
              </th>
              <th>
                <SortableHeader
                  :label="t('alerts.completedColumn')"
                  :active="sortKey === 'resolved_at'"
                  :direction="sortDir"
                  @toggle="toggleSort('resolved_at')"
                />
              </th>
              <th class="w-1" />
            </tr>
          </thead>
          <tbody role="rowgroup">
            <template
              v-for="row in displayRows"
              :key="row.kind === 'group-header' ? `host-${row.hostKey}` : row.item.id"
            >
              <tr
                v-if="row.kind === 'group-header'"
                role="row"
              >
                <td
                  role="cell"
                  colspan="8"
                  class="bg-body-tertiary"
                >
                  <button
                    type="button"
                    class="btn btn-link btn-sm text-decoration-none d-flex align-items-center gap-2 p-0 w-100 text-start"
                    @click="toggleHostGroup(row.hostKey)"
                  >
                    <component
                      :is="isHostCollapsed(row.hostKey) ? IconChevronRight : IconChevronDown"
                      :size="16"
                      class="icon"
                    />
                    <span class="fw-medium text-body">{{ row.hostName }}</span>
                    <BadgePill
                      :text="String(row.count)"
                      tone="secondary"
                      compact
                    />
                    <BadgePill
                      v-if="row.activeCount > 0"
                      :text="t('alerts.activeIncidentsBadge', { count: row.activeCount }, row.activeCount)"
                      tone="danger"
                      compact
                    />
                  </button>
                </td>
              </tr>
              <template v-else>
                <tr
                  v-if="!groupByHost && row.item._showSeparator"
                  role="row"
                >
                  <td
                    role="cell"
                    colspan="8"
                    class="text-md-center text-muted small py-1 border-top"
                  >
                    {{ t('alerts.olderThan7DaysSeparator') }}
                  </td>
                </tr>
                <tr
                  class="flex-row"
                  :class="{ 'text-muted': row.item._isOld }"
                  role="row"
                >
                  <td
                    class="d-none d-md-table-cell"
                    role="cell"
                  >
                    <BadgePill
                      :tone="notificationStateTone(row.item)"
                      :text="notificationStateLabel(row.item)"
                      compact
                    />
                  </td>
                  <td
                    class="d-none d-md-table-cell"
                    role="cell"
                  >
                    <BadgePill
                      :tone="notificationTypeTone(row.item)"
                      :text="notificationTypeLabel(row.item)"
                      compact
                    />
                    <IconLink
                      v-if="row.item.correlated_with"
                      :size="14"
                      class="icon text-muted ms-1"
                      :title="t('alerts.correlatedIncidentTitle')"
                    />
                  </td>
                  <td
                    class="flex-fill overflow-hidden"
                    role="cell"
                  >
                    <div class="d-flex flex-wrap align-items-start column-gap-2">
                      <div
                        class="fw-semibold text-break me-auto me-md-0"
                        :title="row.item.rule_name"
                      >
                        {{ notificationTitle(row.item) }}
                      </div>
                      <span class="d-md-none flex-shrink-0">
                        <IconLink
                          v-if="row.item.correlated_with"
                          :size="14"
                          class="icon text-muted me-1"
                          :title="t('alerts.correlatedIncidentTitle')"
                        />
                        <BadgePill
                          :tone="notificationStateTone(row.item)"
                          :text="notificationStateLabel(row.item)"
                          compact
                        />
                      </span>
                    </div>
                    <div
                      v-if="row.item.metric"
                      class="text-muted small d-none d-md-block"
                    >
                      {{ metricLabel(row.item.metric) }}
                    </div>
                    <div class="d-md-none small text-secondary">
                      <router-link
                        v-if="notificationRoute(row.item)"
                        :to="notificationRoute(row.item)"
                        class="text-decoration-none"
                      >
                        {{ row.item.host_name || t('alerts.warRoomUnknownSource') }}
                      </router-link>
                      <span v-else>{{ row.item.host_name || t('alerts.warRoomUnknownSource') }}</span>
                      <template v-if="row.item.source_label && row.item.source_label !== row.item.host_name">
                        · {{ row.item.source_label }}
                      </template>
                      · {{ formatDate(row.item.triggered_at) }}
                    </div>
                    <div class="d-md-none d-flex flex-wrap align-items-center column-gap-2 small mt-1">
                      <BadgePill
                        :tone="notificationTypeTone(row.item)"
                        :text="notificationTypeLabel(row.item)"
                        compact
                      />
                      <template v-if="isTrackerType(row.item)">
                        <span>{{ t('alerts.versionPrefixLabel') }} <code>{{ row.item.version || '-' }}</code></span>
                        <span class="text-secondary">{{ trackerStatusLabel(row.item.status) }}</span>
                      </template>
                      <template v-else>
                        <code>{{ formatIncidentValue({ value: row.item.value, metric: row.item.metric, value_label: row.item.value_label }) }}</code>
                        <span
                          v-if="!isCompleted(row.item) && row.item.current_value != null"
                          class="text-secondary"
                        >
                          {{ t('alerts.currentValuePrefixLabel') }}
                          {{ formatIncidentValue({ value: row.item.current_value, metric: row.item.metric, value_label: row.item.value_label }) }}
                          <template v-if="resolveHint(row.item)">
                            · {{ resolveHint(row.item) }}
                          </template>
                        </span>
                      </template>
                    </div>
                    <div
                      v-if="row.item.resolved_at"
                      class="d-md-none small text-secondary"
                    >
                      {{ t('alerts.completedColumn') }} {{ formatDate(row.item.resolved_at) }}
                      <template v-if="!isTrackerType(row.item)">
                        ({{ incidentDuration(row.item) }})
                      </template>
                    </div>
                    <div
                      v-if="!isTrackerType(row.item) && row.item.command_status"
                      class="d-md-none small text-secondary"
                    >
                      {{ t('alerts.remediationPrefixLabel') }}
                      <span :class="getExecutionStateClass(row.item.command_status)">{{ commandStatusLabel(row.item.command_status) }}</span>
                    </div>
                  </td>
                  <td
                    class="d-none d-md-table-cell"
                    role="cell"
                  >
                    <router-link
                      v-if="notificationRoute(row.item)"
                      :to="notificationRoute(row.item)"
                      class="text-decoration-none"
                    >
                      {{ row.item.host_name || t('alerts.warRoomUnknownSource') }}
                    </router-link>
                    <span v-else>{{ row.item.host_name || t('alerts.warRoomUnknownSource') }}</span>
                    <div
                      v-if="row.item.source_label && row.item.source_label !== row.item.host_name"
                      class="text-muted small text-break"
                      :title="row.item.source_label"
                    >
                      {{ row.item.source_label }}
                    </div>
                  </td>
                  <td
                    class="d-none d-md-table-cell"
                    role="cell"
                  >
                    <template v-if="isTrackerType(row.item)">
                      <div>
                        {{ t('alerts.versionPrefixLabel') }} <code>{{ row.item.version || '-' }}</code>
                      </div>
                      <div class="text-muted small">
                        {{ trackerStatusLabel(row.item.status) }}
                      </div>
                    </template>
                    <template v-else>
                      <code>{{ formatIncidentValue({ value: row.item.value, metric: row.item.metric, value_label: row.item.value_label }) }}</code>
                      <div
                        v-if="!isCompleted(row.item) && row.item.current_value != null"
                        class="text-muted small mt-1"
                      >
                        {{ t('alerts.currentValuePrefixLabel') }}
                        <span class="fw-medium">{{ formatIncidentValue({ value: row.item.current_value, metric: row.item.metric, value_label: row.item.value_label }) }}</span>
                        <span
                          v-if="resolveHint(row.item)"
                          class="ms-1"
                        >· {{ resolveHint(row.item) }}</span>
                      </div>
                      <div
                        v-if="row.item.command_status"
                        class="text-muted small mt-1"
                      >
                        {{ t('alerts.remediationPrefixLabel') }}
                        <span :class="getExecutionStateClass(row.item.command_status)">{{ commandStatusLabel(row.item.command_status) }}</span>
                      </div>
                    </template>
                  </td>
                  <td
                    class="text-muted small d-none d-md-table-cell"
                    role="cell"
                  >
                    {{ formatDate(row.item.triggered_at) }}
                  </td>
                  <td
                    class="text-muted small d-none d-md-table-cell"
                    :data-label="t('alerts.completedColumn')"
                    role="cell"
                  >
                    <template v-if="row.item.resolved_at">
                      {{ formatDate(row.item.resolved_at) }}
                      <span v-if="!isTrackerType(row.item)">({{ incidentDuration(row.item) }})</span>
                    </template>
                    <span
                      v-else
                      class="text-secondary"
                    >-</span>
                  </td>
                  <td
                    class="text-nowrap"
                    :class="{ 'd-none d-md-table-cell': !hasRowActions(row.item) }"
                    role="cell"
                  >
                    <div class="d-flex align-items-center justify-content-end gap-md-2">
                      <!-- A real link from 768 px; on a phone it is an entry of the menu. -->
                      <router-link
                        v-if="incidentLogsRoute(row.item)"
                        :to="incidentLogsRoute(row.item)!"
                        class="btn btn-icon btn-sm btn-ghost-secondary d-none d-md-inline-flex"
                        :title="t('logs.viewLogsAround')"
                        :aria-label="t('logs.viewLogsAround')"
                        data-test="incident-logs-link"
                      >
                        <IconFileText :size="14" />
                      </router-link>
                      <RowActions
                        class="gap-md-2"
                        :actions="incidentActions(row.item)"
                        :name="notificationTitle(row.item)"
                      />
                    </div>
                  </td>
                </tr>
              </template>
            </template>
          </tbody>
        </table>
      </div>
    </template>

    <div
      v-if="!groupByHost && totalPages > 1"
      class="card-footer d-flex align-items-center justify-content-between"
    >
      <p class="m-0 text-muted">
        {{ t('alerts.pageOfLabel', { current: currentPage, total: totalPages }) }}
      </p>
      <PaginationNav
        :current-page="currentPage"
        :total-pages="totalPages"
        @select="currentPage = $event"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconBell, IconCheck, IconFileText, IconChevronDown, IconChevronRight, IconEye, IconLink, IconList, IconSearch, IconStack2, IconX } from '@tabler/icons-vue'
import BadgePill from '../common/BadgePill.vue'
import SortableHeader from '../common/SortableHeader.vue'
import SortSelect from '../../shared/ui/SortSelect.vue'
import PhoneListHeader from '../../shared/ui/PhoneListHeader.vue'
import RowActions, { type RowAction } from '../../shared/ui/RowActions.vue'
import { useMediaQuery } from '../../composables/useMediaQuery'
import { useRouter } from 'vue-router'
import EmptyState from '../EmptyState.vue'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import PaginationNav from '../PaginationNav.vue'
import { getExecutionStateClass } from '../../utils/statusClasses'
import { aroundInstant, logsLink } from '../../utils/logs'
import {
  notificationStateLabel,
  notificationStateTone,
  notificationTypeLabel,
  notificationTypeTone,
} from '../../utils/notificationBadges'
import {
  formatIncidentValue,
  incidentDuration,
  isTrackerType,
  metricLabel,
  notificationAcknowledged as isAcknowledged,
  notificationResolved as isCompleted,
  notificationRoute,
  notificationTitle,
  resolveHint,
  trackerStatusLabel,
} from '../../utils/incidentFormat'
import type { NotificationItem } from '../../types/generated'
import { formatDateTimeSeconds } from '../../utils/formatters'

const uid = useId()

type Incident = NotificationItem

interface AnnotatedIncident extends Incident {
  _isOld: boolean
  _showSeparator: boolean
}

interface GroupHeaderRow {
  kind: 'group-header'
  hostKey: string
  hostName: string
  count: number
  activeCount: number
}
interface ItemRow {
  kind: 'item'
  item: AnnotatedIncident
}
type DisplayRow = GroupHeaderRow | ItemRow

const PAGE_SIZE = 50
const AGE_THRESHOLD_MS = 7 * 24 * 60 * 60 * 1000

const TYPE_FILTERS = [
  { value: 'all', labelKey: 'alerts.typeFilterAll', activeClass: 'btn-primary shadow-sm' },
  { value: 'crit', labelKey: 'alerts.typeFilterCrit', activeClass: 'btn-danger shadow-sm' },
  { value: 'warn', labelKey: 'alerts.typeFilterWarn', activeClass: 'btn-warning shadow-sm' },
  { value: 'tracker', labelKey: 'alerts.typeFilterTracker', activeClass: 'btn-secondary shadow-sm' },
] as const

const STATUS_FILTERS = [
  { value: 'all', labelKey: 'alerts.statusFilterAll', activeClass: 'btn-primary shadow-sm' },
  { value: 'active', labelKey: 'alerts.statusFilterActive', activeClass: 'btn-danger shadow-sm' },
  { value: 'acknowledged', labelKey: 'alerts.statusFilterAcknowledged', activeClass: 'btn-warning shadow-sm' },
  { value: 'resolved', labelKey: 'alerts.statusFilterResolved', activeClass: 'btn-success shadow-sm' },
] as const

const props = withDefaults(defineProps<{
  incidents?: Incident[]
  loading?: boolean
  error?: string
  activeIncidentCount?: number
  isAdmin?: boolean
  initialSearch?: string
  markingRead?: boolean
  resolvingId?: string | number | null
  acknowledgingId?: string | number | null
}>(), {
  incidents: () => [],
  loading: false,
  error: '',
  activeIncidentCount: 0,
  isAdmin: false,
  initialSearch: '',
  markingRead: false,
  resolvingId: null,
  acknowledgingId: null,
})

const emit = defineEmits<{
  (e: 'mark-all-read'): void
  (e: 'resolve', item: Incident): void
  (e: 'acknowledge', item: Incident): void
}>()

const { t } = useI18n()

const filterType = ref('all')
const filterStatus = ref('all')
// Seeded from the caller (e.g. HostDetailView's "?host=" deep link) so
// arriving from a specific host's incidents lands pre-filtered instead of on
// the full undifferentiated list.
const searchQuery = ref(props.initialSearch)
const currentPage = ref(1)
const sortKey = ref<'triggered_at' | 'resolved_at'>('triggered_at')
const sortDir = ref<'asc' | 'desc'>('desc')
const groupByHost = ref(false)
const collapsedHosts = ref(new Set<string>())

const filteredIncidents = computed(() => {
  const search = searchQuery.value.trim().toLowerCase()
  return props.incidents.filter((incident) => {
    if (filterType.value === 'crit') {
      if (isTrackerType(incident)) return false
      if ((incident.severity || '').toLowerCase() !== 'crit') return false
    } else if (filterType.value === 'warn') {
      if (isTrackerType(incident)) return false
      if ((incident.severity || '').toLowerCase() !== 'warn') return false
    } else if (filterType.value === 'tracker') {
      if (!isTrackerType(incident)) return false
    }

    if (filterStatus.value === 'active' && (isCompleted(incident) || isAcknowledged(incident))) return false
    if (filterStatus.value === 'acknowledged' && !isAcknowledged(incident)) return false
    if (filterStatus.value === 'resolved' && !isCompleted(incident)) return false

    if (search) {
      const haystack = [
        incident.rule_name,
        incident.host_name,
        incident.source_label,
        incident.metric,
        incident.type,
        incident.status,
        incident.version,
        incident.value,
      ]
        .filter(Boolean)
        .map((value) => String(value).toLowerCase())
        .join(' ')
      if (!haystack.includes(search)) return false
    }

    return true
  })
})

const hasActiveFilters = computed(() => filterType.value !== 'all' || filterStatus.value !== 'all' || searchQuery.value.trim().length > 0)

const incidentCountLabel = computed(() => {
  const visible = filteredIncidents.value.length
  const total = props.incidents.length
  const count = `${visible}${visible !== total ? `/${total}` : ''}`
  return `${count} ${t('alerts.notificationWord', {}, visible)}`
})

watch([filterType, filterStatus, searchQuery], () => {
  currentPage.value = 1
})

/** Logs of the incident's host ±10 min around when it fired; real hosts only. */
function incidentLogsRoute(incident: { host_id?: string; triggered_at?: string }) {
  if (!incident.host_id || incident.host_id.includes(':') || !incident.triggered_at) return null
  return logsLink({ hostId: incident.host_id, ...aroundInstant(incident.triggered_at) })
}

function toggleSort(key: 'triggered_at' | 'resolved_at'): void {
  if (sortKey.value === key) {
    sortDir.value = sortDir.value === 'asc' ? 'desc' : 'asc'
    return
  }
  sortKey.value = key
  sortDir.value = 'desc'
}

const sortOptions = computed(() => [
  { key: 'triggered_at' as const, label: t('alerts.triggeredColumn') },
  { key: 'resolved_at' as const, label: t('alerts.completedColumn') },
])

const router = useRouter()
const isPhone = useMediaQuery('(max-width: 767.98px)')

function incidentActions(item: Incident): RowAction[] {
  const actions: RowAction[] = []
  const logs = incidentLogsRoute(item)
  if (isPhone.value && logs) {
    actions.push({ key: 'logs', label: t('logs.viewLogsAround'), icon: IconFileText, run: () => { void router.push(logs) } })
  }
  if (!props.isAdmin || isCompleted(item) || !item.id) return actions
  if (!isTrackerType(item) && !isAcknowledged(item)) {
    actions.push({
      key: 'acknowledge',
      label: t('alerts.ackShort'),
      title: t('alerts.warRoomAckTooltip'),
      ariaLabel: t('alerts.warRoomAckAriaLabel'),
      icon: IconEye,
      tone: 'warning',
      primary: true,
      loading: props.acknowledgingId === item.id,
      run: () => emit('acknowledge', item),
    })
  }
  actions.push({
    key: 'resolve',
    label: t('alerts.warRoomCloseTooltip'),
    icon: IconCheck,
    tone: 'success',
    loading: props.resolvingId === item.id,
    run: () => emit('resolve', item),
  })
  return actions
}

function hasRowActions(item: Incident): boolean {
  return !!incidentLogsRoute(item) || (props.isAdmin && !isCompleted(item) && !!item.id)
}

const sortedIncidents = computed(() => {
  const dir = sortDir.value === 'asc' ? 1 : -1
  return [...filteredIncidents.value].sort((a, b) => {
    const av = a[sortKey.value] ? new Date(a[sortKey.value] as string).getTime() : 0
    const bv = b[sortKey.value] ? new Date(b[sortKey.value] as string).getTime() : 0
    return (av - bv) * dir
  })
})

const annotatedIncidents = computed<AnnotatedIncident[]>(() => {
  const now = Date.now()
  let separatorShown = false
  return sortedIncidents.value.map((incident) => {
    const isOld = incident.triggered_at
      ? now - new Date(incident.triggered_at).getTime() > AGE_THRESHOLD_MS
      : false
    const showSeparator = isOld && !separatorShown
    if (isOld) separatorShown = true
    return { ...incident, _isOld: isOld, _showSeparator: showSeparator }
  })
})

const totalPages = computed(() => Math.max(1, Math.ceil(annotatedIncidents.value.length / PAGE_SIZE)))

const paginatedIncidents = computed(() => {
  if (groupByHost.value) return annotatedIncidents.value
  const start = (currentPage.value - 1) * PAGE_SIZE
  return annotatedIncidents.value.slice(start, start + PAGE_SIZE)
})

function isHostCollapsed(key: string): boolean {
  return collapsedHosts.value.has(key)
}

function toggleHostGroup(key: string): void {
  const next = new Set(collapsedHosts.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  collapsedHosts.value = next
}

const displayRows = computed<DisplayRow[]>(() => {
  if (!groupByHost.value) {
    return paginatedIncidents.value.map((item): ItemRow => ({ kind: 'item', item }))
  }

  const order: string[] = []
  const map = new Map<string, AnnotatedIncident[]>()
  for (const item of annotatedIncidents.value) {
    const key = item.host_name || '__sans_hote__'
    if (!map.has(key)) {
      map.set(key, [])
      order.push(key)
    }
    map.get(key)!.push(item)
  }

  const rows: DisplayRow[] = []
  for (const key of order) {
    const list = map.get(key)!
    rows.push({
      kind: 'group-header',
      hostKey: key,
      hostName: key === '__sans_hote__' ? t('alerts.noHostGroupLabel') : key,
      count: list.length,
      activeCount: list.filter((item) => !isCompleted(item)).length,
    })
    if (!isHostCollapsed(key)) {
      for (const item of list) rows.push({ kind: 'item', item })
    }
  }
  return rows
})

function setTypeFilter(value: string): void {
  filterType.value = value
  currentPage.value = 1
}

function setStatusFilter(value: string): void {
  filterStatus.value = value
  currentPage.value = 1
}

function clearSearch() {
  searchQuery.value = ''
}

function resetFilters() {
  filterType.value = 'all'
  filterStatus.value = 'all'
  searchQuery.value = ''
  currentPage.value = 1
}

// Describes the remote_commands row a rule's command_trigger dispatched when
// this incident fired (item.command_status, joined server-side from
// remote_commands.status) — adjectival wording (agrees grammatically with
// the "Remediation:" prefix above it), not the standalone noun forms
// commandStatusLabel in utils/commandStatus.ts uses elsewhere.
function commandStatusLabel(status: string | undefined): string {
  if (status === 'pending') return t('alerts.commandStatusPending')
  if (status === 'running') return t('alerts.commandStatusRunning')
  if (status === 'completed') return t('alerts.commandStatusCompleted')
  if (status === 'failed') return t('alerts.commandStatusFailed')
  return status || t('alerts.commandStatusUnknown')
}

function formatDate(dateStr: string | undefined | null): string {
  return formatDateTimeSeconds(dateStr, '')
}
</script>
