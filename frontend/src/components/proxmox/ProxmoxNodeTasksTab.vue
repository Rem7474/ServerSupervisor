<template>
  <PhoneListHeader
    v-if="tasks.length"
    :label="t('proxmox.taskCount', { count: tasks.length }, tasks.length)"
  >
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
          <th>
            <SortableHeader
              :label="t('proxmox.typeColumn')"
              :active="sortKey === 'task_type'"
              :direction="sortDir"
              @toggle="toggleSort('task_type')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('proxmox.objectColumn')"
              :active="sortKey === 'object_id'"
              :direction="sortDir"
              @toggle="toggleSort('object_id')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('proxmox.userColumn')"
              :active="sortKey === 'user_name'"
              :direction="sortDir"
              @toggle="toggleSort('user_name')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('proxmox.startColumn')"
              :active="sortKey === 'start_time'"
              :direction="sortDir"
              @toggle="toggleSort('start_time')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('proxmox.durationColumn')"
              :active="sortKey === 'duration'"
              :direction="sortDir"
              @toggle="toggleSort('duration')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('proxmox.statusColumn')"
              :active="sortKey === 'status'"
              :direction="sortDir"
              @toggle="toggleSort('status')"
            />
          </th>
          <th />
        </tr>
      </thead>
      <tbody role="rowgroup">
        <template v-if="!tasks.length">
          <tr>
            <td colspan="7">
              <EmptyState :title="t('proxmox.noTasksTitle')" />
            </td>
          </tr>
        </template>
        <tr
          v-for="task in pagedTasks"
          v-else
          :key="task.id"
          class="flex-row"
          :class="activeUpid === task.upid ? 'table-active' : ''"
          role="row"
        >
          <td
            class="flex-fill overflow-hidden"
            role="cell"
          >
            <div class="d-flex align-items-center gap-2">
              <span
                class="badge bg-azure-lt text-azure font-monospace me-auto"
                :class="{ 'text-truncate': isPhone }"
              >{{ task.task_type }}</span>
              <span
                class="d-md-none flex-shrink-0 badge"
                :class="taskStatusBadgeClass(task)"
              >{{ taskStatusLabel(task) }}</span>
            </div>
            <div class="d-md-none small text-secondary text-break">
              {{ [task.object_id, task.user_name].filter(Boolean).join(' · ') }}
            </div>
            <div class="d-md-none small text-secondary">
              {{ formatDate(task.start_time) }} · {{ t('proxmox.durationColumn') }} {{ taskDuration(task) }}
            </div>
            <div
              v-if="taskStatusDetail(task)"
              class="d-md-none small text-secondary text-break"
            >
              {{ taskStatusDetail(task) }}
            </div>
          </td>
          <td
            class="text-muted d-none d-md-table-cell"
            role="cell"
          >
            {{ task.object_id || '—' }}
          </td>
          <td
            class="text-muted small d-none d-md-table-cell"
            role="cell"
          >
            {{ task.user_name }}
          </td>
          <td
            class="text-muted small d-none d-md-table-cell"
            role="cell"
          >
            {{ formatDate(task.start_time) }}
          </td>
          <td
            class="text-muted small d-none d-md-table-cell"
            role="cell"
          >
            {{ taskDuration(task) }}
          </td>
          <td
            class="d-none d-md-table-cell"
            role="cell"
          >
            <span
              class="badge task-status-badge"
              :class="taskStatusBadgeClass(task)"
              :title="taskStatusDetail(task) || taskStatusLabel(task)"
            >{{ taskStatusLabel(task) }}</span>
            <div
              v-if="taskStatusDetail(task)"
              class="text-secondary small text-break"
              data-test="task-status-detail"
              :title="taskStatusDetail(task)"
            >
              {{ taskStatusDetail(task) }}
            </div>
          </td>
          <td role="cell">
            <RowActions
              :actions="[{
                key: 'logs',
                label: t('proxmox.viewLogsTooltip'),
                icon: IconList,
                run: () => emit('view-logs', { upid: task.upid, action: task.task_type, label: task.object_id }),
              }]"
              :name="task.task_type"
            />
          </td>
        </tr>
      </tbody>
    </table>
  </div>
  <ListFooter
    v-bind="footer"
    manual
    :note="tasks.length >= TASKS_LIMIT ? t('proxmox.tasksLimitNote', { count: TASKS_LIMIT }) : undefined"
    @select="setPage"
    @more="nextPage"
  />
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconList } from '@tabler/icons-vue'
import SortableHeader from '../common/SortableHeader.vue'
import EmptyState from '../EmptyState.vue'
import PhoneListHeader from '../../shared/ui/PhoneListHeader.vue'
import SortSelect from '../../shared/ui/SortSelect.vue'
import RowActions from '../../shared/ui/RowActions.vue'
import { useMediaQuery } from '../../composables/useMediaQuery'
import ListFooter from '../../shared/ui/ListFooter.vue'
import { usePagination } from '../../composables/usePagination'
import type { ProxmoxTask } from '../../types/proxmox'
import { compareValues } from '../../utils/sort'
import { formatDateTime } from '../../utils/formatters'

const { t } = useI18n()
const isPhone = useMediaQuery('(max-width: 767.98px)')
// The node is read with that many tasks at most.
const TASKS_LIMIT = 50

const props = defineProps<{
  tasks: ProxmoxTask[]
  activeUpid?: string | null
}>()

const emit = defineEmits<{
  (e: 'view-logs', payload: { upid: string; action: string; label: string }): void
}>()

const sortKey = ref('start_time')
const sortDir = ref<'asc' | 'desc'>('desc')

function toggleSort(key: string) {
  if (sortKey.value === key) {
    sortDir.value = sortDir.value === 'asc' ? 'desc' : 'asc'
    return
  }
  sortKey.value = key
  sortDir.value = 'asc'
}

const sortOptions = computed(() => [
  { key: 'start_time', label: t('proxmox.startColumn') },
  { key: 'duration', label: t('proxmox.durationColumn') },
  { key: 'task_type', label: t('proxmox.typeColumn') },
  { key: 'status', label: t('proxmox.statusColumn') },
])

function taskDurationSeconds(task: ProxmoxTask): number | null {
  if (!task?.start_time) return null
  const startMs = new Date(task.start_time).getTime()
  if (!Number.isFinite(startMs)) return null
  const endMs = task.end_time
    ? new Date(task.end_time).getTime()
    : (task.status === 'running' ? Date.now() : null)
  if (endMs == null || !Number.isFinite(endMs)) return null
  return Math.max(0, Math.floor((endMs - startMs) / 1000))
}

const sortedTasks = computed(() => {
  const list = [...(props.tasks ?? [])]
  list.sort((a, b) => {
    if (sortKey.value === 'duration') {
      return compareValues(taskDurationSeconds(a), taskDurationSeconds(b), sortDir.value)
    }
    return compareValues(
      (a as unknown as Record<string, unknown>)?.[sortKey.value],
      (b as unknown as Record<string, unknown>)?.[sortKey.value],
      sortDir.value,
    )
  })
  return list
})

const { pagedItems: pagedTasks, footer, setPage, nextPage } = usePagination({
  items: sortedTasks,
  pageSize: 25,
  allFromTablet: true,
  resetOn: [sortKey, sortDir],
})

function formatDate(iso?: string): string {
  return formatDateTime(iso, '—')
}

function taskDuration(task: ProxmoxTask): string {
  if (!task.start_time) return '—'
  const end = task.end_time ? new Date(task.end_time) : (task.status === 'running' ? new Date() : null)
  if (!end) return '—'
  const secs = Math.floor((end.getTime() - new Date(task.start_time).getTime()) / 1000)
  if (secs < 60) return `${secs}s`
  const m = Math.floor(secs / 60)
  const s = secs % 60
  if (m < 60) return `${m}m ${s}s`
  const h = Math.floor(m / 60)
  return `${h}h ${m % 60}m`
}

// PVE reports a task's outcome in `exit_status` on the per-task endpoint and
// in `status` on the list endpoint, which is why both are consulted. A status
// that is merely a lifecycle word is not an outcome — treating it as one would
// report a queued task as failed.
const LIFECYCLE_STATUSES = new Set(['running', 'stopped', 'queued', 'pending'])

function taskOutcome(task: ProxmoxTask): string {
  if (task.exit_status) return String(task.exit_status)
  const status = String(task.status ?? '')
  return LIFECYCLE_STATUSES.has(status.toLowerCase()) ? '' : status
}

// The badge carries the state, in the same vocabulary as the backups table and
// the live task panel; the raw PVE wording goes underneath and in the tooltip
// rather than becoming an untranslated, unbounded badge of its own.
function taskStatusLabel(task: ProxmoxTask): string {
  if (task.status === 'running') return t('proxmox.runningStatusLabel')
  const outcome = taskOutcome(task)
  // No outcome yet: show the lifecycle word PVE gave rather than inventing one.
  if (!outcome) return String(task.status || '—')
  if (outcome === 'OK') return 'OK'
  if (outcome.toUpperCase().startsWith('WARNINGS')) return t('common.stateWarnings')
  return t('common.stateFailed')
}

function taskStatusBadgeClass(task: ProxmoxTask): string {
  if (task.status === 'running') return 'bg-primary-lt text-primary'
  const outcome = taskOutcome(task)
  if (!outcome) return 'bg-secondary-lt text-secondary'
  if (outcome === 'OK') return 'bg-success-lt text-success'
  if (outcome.toUpperCase().startsWith('WARNINGS')) return 'bg-warning-lt text-warning'
  return 'bg-danger-lt text-danger'
}

// Only worth showing when it says more than the badge already does.
function taskStatusDetail(task: ProxmoxTask): string {
  const outcome = taskOutcome(task)
  return outcome === 'OK' ? '' : outcome
}
</script>
