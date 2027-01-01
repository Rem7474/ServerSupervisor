<template>
  <div>
    <PageRefreshBar
      v-model="autoRefresh"
      :label="t('common.timeline')"
      :interval-sec="TIMELINE_REFRESH_SEC"
      :last-updated-at="lastUpdatedAt"
    />
    <div class="d-flex align-items-center gap-2 mb-3">
      <div class="d-flex gap-2 flex-wrap">
        <button
          v-for="f in TYPE_FILTERS"
          :key="f.value"
          type="button"
          class="btn btn-sm"
          :class="typeFilter === f.value ? 'btn-primary' : ''"
          @click="typeFilter = f.value"
        >
          {{ f.label }}
        </button>
      </div>
    </div>

    <div
      v-if="error"
      class="alert alert-danger"
    >
      {{ error }}
    </div>

    <div class="card">
      <div class="table-responsive">
        <table
          class="table table-vcenter card-table table-mobile-md"
          role="table"
        >
          <thead>
            <tr>
              <th>{{ t('host.dateColumn') }}</th>
              <th>{{ t('host.typeColumn') }}</th>
              <th>{{ t('host.eventColumn') }}</th>
              <th>{{ t('host.detailColumn') }}</th>
              <th>{{ t('host.statusColumn') }}</th>
              <th>{{ t('host.userColumn') }}</th>
              <th class="text-end" />
            </tr>
          </thead>
          <tbody role="rowgroup">
            <tr v-if="loading && events.length === 0">
              <td
                colspan="7"
                class="py-2"
              >
                <LoadingSkeleton
                  variant="table"
                  :lines="5"
                />
              </td>
            </tr>
            <tr v-else-if="filteredEvents.length === 0">
              <td colspan="7">
                <EmptyState :title="t('host.noEventsTitle')" />
              </td>
            </tr>
            <tr
              v-for="ev in pagedEvents"
              :key="ev.type + ev.id"
              class="flex-row"
              role="row"
            >
              <td
                class="text-secondary small d-none d-md-table-cell"
                role="cell"
              >
                <RelativeTime :date="ev.timestamp" />
              </td>
              <td
                class="d-none d-md-table-cell"
                role="cell"
              >
                <span
                  class="avatar avatar-xs rounded me-1"
                  :class="iconBg(ev)"
                >
                  <IconClipboard
                    v-if="ev.type === 'audit'"
                    :size="14"
                    class="icon"
                  />
                  <IconTerminal2
                    v-else-if="ev.type === 'command'"
                    :size="14"
                    class="icon"
                  />
                  <IconAlertTriangle
                    v-else
                    :size="14"
                    class="icon"
                  />
                </span>
                <span
                  v-if="ev.type === 'command' && ev.module"
                  :class="moduleClass(ev.module)"
                >{{ moduleLabel(ev.module) }}</span>
                <span
                  v-else
                  class="badge bg-secondary-lt text-secondary"
                >{{ TYPE_LABELS[ev.type] || ev.type }}</span>
              </td>
              <td
                class="fw-medium flex-fill overflow-hidden"
                role="cell"
              >
                <div class="d-flex align-items-start gap-2">
                  <span
                    class="me-auto"
                    :class="{ 'text-break': isPhone }"
                  >{{ ev.action === 'repair_repository' ? aptCommandLabel(ev.action) : ev.title }}</span>
                  <span class="d-md-none flex-shrink-0">
                    <span
                      v-if="ev.severity"
                      class="badge me-1"
                      :class="severityBadge(ev.severity)"
                    >{{ ev.severity }}</span>
                    <span
                      v-if="ev.status"
                      class="badge"
                      :class="statusBadge(ev.status)"
                    >{{ statusLabel(ev.status) }}</span>
                  </span>
                </div>
                <div class="d-md-none d-flex flex-wrap align-items-center column-gap-2 small fw-normal text-secondary">
                  <span
                    v-if="ev.type === 'command' && ev.module"
                    :class="moduleClass(ev.module)"
                  >{{ moduleLabel(ev.module) }}</span>
                  <span
                    v-else
                    class="badge bg-secondary-lt text-secondary"
                  >{{ TYPE_LABELS[ev.type] || ev.type }}</span>
                  <span>
                    <RelativeTime :date="ev.timestamp" />
                    <template v-if="ev.user">
                      · {{ ev.user }}
                    </template>
                  </span>
                </div>
                <div
                  v-if="isReadableDetail(ev.detail)"
                  class="d-md-none small fw-normal text-secondary text-break"
                  data-test="timeline-phone-detail"
                >
                  {{ ev.detail }}
                </div>
              </td>
              <td
                class="text-secondary small d-none d-md-table-cell"
                role="cell"
              >
                <div class="text-break">
                  {{ ev.detail || '—' }}
                </div>
              </td>
              <td
                class="d-none d-md-table-cell"
                role="cell"
              >
                <span
                  v-if="ev.severity"
                  class="badge me-1"
                  :class="severityBadge(ev.severity)"
                >{{ ev.severity }}</span>
                <span
                  v-if="ev.status"
                  class="badge"
                  :class="statusBadge(ev.status)"
                >{{ statusLabel(ev.status) }}</span>
                <span v-if="!ev.severity && !ev.status">—</span>
              </td>
              <td
                class="text-secondary small d-none d-md-table-cell"
                role="cell"
              >
                {{ ev.user || '—' }}
              </td>
              <td role="cell">
                <RowActions
                  :actions="eventActions(ev)"
                  :name="ev.title"
                />
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <ListFooter
        v-bind="footer"
        :note="events.length >= TIMELINE_LIMIT ? t('host.timelineLimitNote', { count: TIMELINE_LIMIT }) : undefined"
        @select="setPage"
        @more="nextPage"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { useMediaQuery } from '../../composables/useMediaQuery'
import { aptCommandLabel } from '../../utils/aptRepositories'
import { ref, computed, onMounted } from 'vue'
import { useAutoRefresh } from '../../composables/useAutoRefresh'
import ListFooter from '../../shared/ui/ListFooter.vue'
import { usePagination } from '../../composables/usePagination'
import { useI18n } from 'vue-i18n'
import { IconClipboard, IconTerminal2, IconAlertTriangle, IconList } from '@tabler/icons-vue'
import api from '../../api'
import type { HostTimelineEvent } from '../../types/audit'
import RelativeTime from '../RelativeTime.vue'
import PageRefreshBar from '../PageRefreshBar.vue'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import EmptyState from '../EmptyState.vue'
import RowActions, { type RowAction } from '../../shared/ui/RowActions.vue'
import { getApiErrorMessage } from '../../api/client'
import { moduleClass, moduleLabel } from '../../utils/moduleMeta'
import { getExecutionStateClass, getExecutionStateLabel } from '../../utils/statusClasses'

const props = defineProps<{ hostId: string }>()

const emit = defineEmits<{
  (e: 'watch-command', ev: HostTimelineEvent): void
}>()

const { t } = useI18n()
// Break anywhere on a phone only: on a desktop it would squeeze the column.
const isPhone = useMediaQuery('(max-width: 767.98px)')

const TYPE_FILTERS = computed(() => [
  { value: '', label: t('host.timelineFilterAll') },
  { value: 'audit', label: t('host.timelineFilterAudit') },
  { value: 'command', label: t('host.timelineFilterCommands') },
  { value: 'incident', label: t('host.timelineFilterIncidents') },
])

const TYPE_LABELS = computed<Record<string, string>>(() => ({
  audit: t('host.timelineTypeAudit'),
  command: t('host.timelineTypeCommand'),
  incident: t('host.timelineTypeIncident'),
}))

const TIMELINE_REFRESH_SEC = 60
const TIMELINE_LIMIT = 100

const events = ref<HostTimelineEvent[]>([])
const loading = ref(false)
const error = ref('')
const typeFilter = ref('')
const autoRefresh = ref(true)
const lastUpdatedAt = ref<Date | null>(null)

const filteredEvents = computed(() =>
  typeFilter.value ? events.value.filter((e) => e.type === typeFilter.value) : events.value
)

const { pagedItems: pagedEvents, footer, setPage, nextPage } = usePagination({
  items: filteredEvents,
  pageSize: 25,
  allFromTablet: true,
  resetOn: [typeFilter],
})

async function load(): Promise<void> {
  loading.value = true
  error.value = ''
  try {
    const res = await api.getHostTimeline(props.hostId, TIMELINE_LIMIT)
    events.value = res.data.events || []
    lastUpdatedAt.value = new Date()
  } catch (err: unknown) {
    error.value = getApiErrorMessage(err, t('host.loadError'))
  } finally {
    loading.value = false
  }
}

function iconBg(ev: HostTimelineEvent): string {
  if (ev.type === 'incident') {
    return ev.severity === 'crit' ? 'bg-danger text-white' : 'bg-warning text-white'
  }
  if (ev.type === 'command') return 'bg-primary text-white'
  return 'bg-secondary text-white'
}

function eventActions(ev: HostTimelineEvent): RowAction[] {
  if (ev.type !== 'command') return []
  return [{ key: 'logs', label: t('host.viewLogsTooltip'), icon: IconList, run: () => emit('watch-command', ev) }]
}

// Raw payloads (JSON) are not worth a line on a phone.
function isReadableDetail(detail: string | undefined): boolean {
  return !!detail && !/^\s*[{[]/.test(detail)
}

function severityBadge(severity: string): string {
  return severity === 'crit' ? 'bg-danger-lt text-danger' : 'bg-warning-lt text-warning'
}

// Incident status ("active"/"resolved") is a lifecycle concept distinct from
// the execution-state vocabulary getExecutionStateClass/Label cover (see
// utils/statusClasses.ts's own audit-vs-execution split) — audit/command
// events (pending/running/completed/failed/cancelled) delegate to it, the two
// incident-only values stay local, reusing AlertIncidentList's own wording
// (alerts.notificationStateActive/Resolved) rather than a third copy of it.
function statusBadge(status: string): string {
  if (status === 'active') return 'bg-danger-lt text-danger'
  if (status === 'resolved') return 'bg-success-lt text-success'
  return getExecutionStateClass(status)
}

function statusLabel(status: string): string {
  if (status === 'active') return t('alerts.notificationStateActive')
  if (status === 'resolved') return t('alerts.notificationStateResolved')
  return getExecutionStateLabel(status)
}

useAutoRefresh(load, { intervalSec: TIMELINE_REFRESH_SEC, enabled: autoRefresh })

onMounted(() => {
  void load()
})

// Lets a caller (the recent-commands KPI card, since this tab absorbed
// the standalone commands tab) jump straight to the command-type filter.
function filterCommands(): void {
  typeFilter.value = 'command'
}

defineExpose({ filterCommands })
</script>
