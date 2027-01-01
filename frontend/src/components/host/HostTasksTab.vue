<template>
  <div>
    <div class="d-flex justify-content-between align-items-center mb-3">
      <div
        v-if="tasksError"
        class="alert alert-danger mb-0 flex-fill me-3"
      >
        {{ tasksError }}
      </div>
      <div
        v-else
        class="flex-fill"
      />
      <button
        v-if="canRunApt"
        type="button"
        class="btn btn-primary"
        @click="openCreateTask"
      >
        {{ t('host.tasksNewButton') }}
      </button>
    </div>
    <div class="card">
      <div
        v-if="tasksLoading && !tasks.length"
        class="card-body"
      >
        <LoadingSkeleton variant="table" />
      </div>
      <div
        v-else-if="!tasks.length"
        class="card-body"
      >
        <EmptyState
          :icon="IconClock"
          :title="t('host.tasksEmptyTitle')"
          :subtitle="t('host.tasksEmptySubtitle')"
          :cta-label="canRunApt ? t('host.tasksNewButton') : ''"
          @cta="openCreateTask"
        />
      </div>
      <template v-else>
        <PhoneListHeader :label="t('host.tasksCount', { count: tasks.length }, tasks.length)">
          <SortSelect
            v-model:sort-key="sortKey"
            v-model:direction="sortDir"
            class="btn-sm"
            :options="sortOptions"
          />
        </PhoneListHeader>
        <div class="table-responsive">
          <table
            class="table table-vcenter card-table table-mobile-md"
            role="table"
          >
            <thead>
              <tr>
                <th>
                  <SortableHeader
                    :label="t('host.nameColumn')"
                    :active="sortKey === 'name'"
                    :direction="sortDir"
                    @toggle="toggleSort('name')"
                  />
                </th>
                <th>{{ t('host.tasksModuleActionColumn') }}</th>
                <th>{{ t('host.tasksScheduleColumn') }}</th>
                <th>
                  <SortableHeader
                    :label="t('host.tasksNextRunColumn')"
                    :active="sortKey === 'next_run_at'"
                    :direction="sortDir"
                    @toggle="toggleSort('next_run_at')"
                  />
                </th>
                <th>{{ t('host.tasksLastResultColumn') }}</th>
                <th>{{ t('host.tasksEnabledColumn') }}</th>
                <th />
              </tr>
            </thead>
            <tbody role="rowgroup">
              <tr
                v-for="task in pagedTasks"
                :key="task.id"
                class="flex-row"
                :class="{ 'opacity-60': !task.enabled && !isManualOnly(task) }"
                role="row"
              >
                <td
                  class="flex-fill overflow-hidden"
                  role="cell"
                >
                  <div class="d-flex align-items-center gap-2">
                    <span
                      class="me-auto"
                      :class="{ 'text-break': isPhone }"
                    >{{ task.name }}</span>
                    <span
                      v-if="isManualOnly(task)"
                      class="d-md-none badge bg-secondary-lt text-secondary flex-shrink-0"
                    >{{ t('host.tasksManualBadge') }}</span>
                    <label
                      v-else-if="canRunApt"
                      class="d-md-none form-check form-switch m-0 py-1 flex-shrink-0"
                    >
                      <input
                        type="checkbox"
                        class="form-check-input"
                        :aria-label="t('host.tasksEnabledColumn')"
                        :checked="task.enabled"
                        @change="toggleTask(task)"
                      >
                    </label>
                    <span
                      v-else
                      class="d-md-none badge flex-shrink-0"
                      :class="task.enabled ? 'bg-success-lt text-success' : 'bg-secondary-lt text-secondary'"
                    >{{ task.enabled ? t('host.tasksStateEnabled') : t('host.tasksStateDisabled') }}</span>
                  </div>
                  <div class="d-md-none small text-secondary">
                    <template v-if="!isManualOnly(task)">
                      {{ describeCron(task.cron_expression) || task.cron_expression }} ·
                    </template>
                    {{ t('host.tasksLastRunShort') }} :
                    <template v-if="task.last_run_status">
                      <span :class="getExecutionStateClass(task.last_run_status)">{{ commandStatusLabel(task.last_run_status) }}</span>
                      {{ task.last_run_at ? formatTaskDate(task.last_run_at) : '' }}
                    </template>
                    <template v-else>
                      {{ t('host.tasksNeverLabel') }}
                    </template>
                  </div>
                  <div class="d-md-none small text-secondary text-break mt-1">
                    <span class="badge bg-blue-lt me-1">{{ task.module }}</span>
                    {{ task.action }}{{ task.target ? ` - ${task.target}` : '' }}
                    <template v-if="task.next_run_at && !isManualOnly(task)">
                      · {{ t('host.tasksNextRunShort') }} : {{ formatTaskDate(task.next_run_at) }}
                    </template>
                  </div>
                </td>
                <td
                  class="d-none d-md-table-cell"
                  role="cell"
                >
                  <span class="badge bg-blue-lt me-1">{{ task.module }}</span>
                  <span class="text-secondary small">{{ task.action }}</span>
                  <span
                    v-if="task.target"
                    class="text-muted small ms-1"
                  >- {{ task.target }}</span>
                </td>
                <td
                  class="d-none d-md-table-cell"
                  role="cell"
                >
                  <span
                    v-if="isManualOnly(task)"
                    class="badge bg-secondary-lt text-secondary"
                  >{{ t('host.tasksManualBadge') }}</span>
                  <template v-else>
                    <code class="small">{{ task.cron_expression }}</code>
                    <span
                      v-if="describeCron(task.cron_expression)"
                      class="text-muted small ms-1"
                    >- {{ describeCron(task.cron_expression) }}</span>
                  </template>
                </td>
                <td
                  class="d-none d-md-table-cell"
                  role="cell"
                >
                  <span v-if="task.next_run_at && !isManualOnly(task)">{{ formatTaskDate(task.next_run_at) }}</span>
                  <span
                    v-else
                    class="text-muted"
                  >-</span>
                </td>
                <td
                  class="d-none d-md-table-cell"
                  role="cell"
                >
                  <span
                    v-if="task.last_run_status"
                    :class="getExecutionStateClass(task.last_run_status)"
                  >
                    {{ commandStatusLabel(task.last_run_status) }}
                    <span
                      v-if="task.last_run_at"
                      class="ms-1 text-muted small"
                    >{{ formatTaskDate(task.last_run_at) }}</span>
                  </span>
                  <span
                    v-else
                    class="text-muted"
                  >{{ t('host.tasksNeverLabel') }}</span>
                </td>
                <td
                  class="d-none d-md-table-cell"
                  role="cell"
                >
                  <label
                    v-if="canRunApt && !isManualOnly(task)"
                    class="mb-0"
                  >
                    <input
                      type="checkbox"
                      class="form-check-input"
                      :aria-label="t('host.tasksEnabledColumn')"
                      :checked="task.enabled"
                      @change="toggleTask(task)"
                    >
                  </label>
                  <span
                    v-else-if="isManualOnly(task)"
                    class="text-muted small"
                  >-</span>
                  <span v-else>{{ task.enabled ? t('host.tasksEnabledYes') : t('host.tasksEnabledNo') }}</span>
                </td>
                <td role="cell">
                  <RowActions
                    :actions="taskActions(task)"
                    :name="task.name"
                  />
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <ListFooter
          v-bind="footer"
          @select="setPage"
          @more="nextPage"
        />
      </template>
    </div>
  </div>

  <Teleport to="body">
    <template v-if="showTaskModal">
      <div
        ref="modalRef"
        class="modal modal-blur fade show d-block"
        tabindex="-1"
        role="dialog"
        aria-modal="true"
      >
        <div class="modal-dialog modal-dialog-centered modal-lg modal-dialog-scrollable modal-fullscreen-sm-down">
          <div class="modal-content">
            <div class="modal-header">
              <h5 class="modal-title">
                {{ editingTask ? t('host.tasksEditModalTitle') : t('host.tasksCreateModalTitle') }}
              </h5>
              <button
                type="button"
                :aria-label="t('common.close')"
                class="btn-close"
                @click="closeTaskModal"
              />
            </div>
            <div class="modal-body">
              <div
                v-if="taskModalError"
                class="alert alert-danger"
              >
                {{ taskModalError }}
              </div>
              <div class="mb-3">
                <label
                  :for="`${uid}-1`"
                  class="form-label"
                >{{ t('host.nameColumn') }}</label>
                <input
                  :id="`${uid}-1`"
                  v-model="taskForm.name"
                  type="text"
                  class="form-control"
                  :placeholder="t('host.tasksNamePlaceholder')"
                >
              </div>
              <div class="mb-3">
                <DispatchStepEditor
                  v-model:module="taskForm.module"
                  v-model:action="taskForm.action"
                  v-model:target="taskForm.target"
                  :host-id="String(props.hostId)"
                  :actions-for-module="scheduledTaskActions"
                  :target-config="scheduledTaskTargetConfig"
                  :modules="availableModules"
                  :show-host="false"
                />
              </div>
              <div class="mb-3">
                <label class="form-check form-switch">
                  <input
                    v-model="taskManualOnly"
                    type="checkbox"
                    class="form-check-input"
                  >
                  <span class="form-check-label">{{ t('host.tasksManualOnlyLabel') }}</span>
                </label>
              </div>
              <div
                v-if="!taskManualOnly"
                class="mb-3"
              >
                <CronBuilder v-model="taskForm.cron_expression" />
              </div>
              <div
                v-if="!taskManualOnly"
                class="form-check form-switch mb-1"
              >
                <input
                  id="taskEnabled"
                  v-model="taskForm.enabled"
                  type="checkbox"
                  class="form-check-input"
                >
                <label
                  class="form-check-label"
                  for="taskEnabled"
                >{{ t('host.tasksEnabledCheckboxLabel') }}</label>
              </div>
            </div>
            <div class="modal-footer">
              <button
                type="button"
                class="btn"
                @click="closeTaskModal"
              >
                {{ t('common.cancel') }}
              </button>
              <button
                type="button"
                class="btn btn-primary"
                :disabled="taskSaving"
                @click="saveTask"
              >
                <span
                  v-if="taskSaving"
                  class="spinner-border spinner-border-sm me-1"
                />
                {{ editingTask ? t('host.tasksSaveButton') : t('host.tasksCreateButton') }}
              </button>
            </div>
          </div>
        </div>
      </div>
      <div class="modal-backdrop fade show" />
    </template>
  </Teleport>
</template>

<script setup lang="ts">
import { useMediaQuery } from '../../composables/useMediaQuery'
import { computed, ref, watch, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconClock, IconList, IconPencil, IconPlayerPlay, IconTrash } from '@tabler/icons-vue'
import CronBuilder from '../CronBuilder.vue'
import DispatchStepEditor from '../DispatchStepEditor.vue'
import SortableHeader from '../common/SortableHeader.vue'
import SortSelect from '../../shared/ui/SortSelect.vue'
import PhoneListHeader from '../../shared/ui/PhoneListHeader.vue'
import RowActions, { type RowAction } from '../../shared/ui/RowActions.vue'
import EmptyState from '../EmptyState.vue'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import apiClient from '../../api'
import { useConfirmDialog } from '../../composables/useConfirmDialog'
import { useDateFormatter } from '../../composables/useDateFormatter'
import { addToast } from '../../composables/useGlobalToast'
import { useModalChrome } from '../../composables/useModalChrome'
import ListFooter from '../../shared/ui/ListFooter.vue'
import { usePagination } from '../../composables/usePagination'
import { usePendingCommand } from '../../composables/usePendingCommand'
import { MANUAL_SENTINEL, isManualOnly, describeCron } from '../../utils/cron'
import { getApiErrorMessage } from '../../api/client'
import { getExecutionStateClass } from '../../utils/statusClasses'
import { commandStatusLabel } from '../../utils/commandStatus'
import { scheduledTaskModules, availableScheduledTaskModules, scheduledTaskActions, scheduledTaskTargetConfig } from '../../utils/scheduledTaskDispatch'

const uid = useId()

interface Task {
  id: string | number
  name: string
  module: string
  action: string
  target?: string
  cron_expression: string
  enabled: boolean
  last_command_id?: string | number
  last_run_status?: string | null
  last_run_at?: string | null
  next_run_at?: string | null
}

interface TaskForm {
  name: string
  module: string
  action: string
  target: string
  cron_expression: string
  enabled: boolean
}

const emit = defineEmits<{
  (e: 'open-command', payload: Record<string, unknown>): void
  (e: 'tasks-count', count: number): void
  (e: 'history-changed'): void
}>()

const props = withDefaults(defineProps<{
  hostId: string | number
  canRunApt?: boolean
  active?: boolean
  collectors?: Record<string, boolean>
}>(), {
  canRunApt: false,
  active: false,
  collectors: undefined,
})

const { t } = useI18n()
// Break anywhere on a phone only: on a desktop it would squeeze the column.
const isPhone = useMediaQuery('(max-width: 767.98px)')
const dialog = useConfirmDialog()
const pendingCommand = usePendingCommand()
const { formatExactDate: formatTaskDate } = useDateFormatter()
const tasks = ref<Task[]>([])
type TaskSortKey = 'name' | 'next_run_at'
const sortKey = ref<TaskSortKey>('name')
const sortDir = ref<'asc' | 'desc'>('asc')

function toggleSort(key: TaskSortKey): void {
  if (sortKey.value === key) {
    sortDir.value = sortDir.value === 'asc' ? 'desc' : 'asc'
    return
  }
  sortKey.value = key
  sortDir.value = 'asc'
}

const sortOptions = computed(() => [
  { key: 'name' as const, label: t('host.nameColumn') },
  { key: 'next_run_at' as const, label: t('host.tasksNextRunColumn') },
])

const sortedTasks = computed(() => {
  const dir = sortDir.value === 'asc' ? 1 : -1
  return [...tasks.value].sort((a, b) => {
    if (sortKey.value === 'next_run_at') {
      const av = a.next_run_at ? new Date(a.next_run_at).getTime() : 0
      const bv = b.next_run_at ? new Date(b.next_run_at).getTime() : 0
      return (av - bv) * dir
    }
    return (a.name || '').toLowerCase().localeCompare((b.name || '').toLowerCase()) * dir
  })
})

const { pagedItems: pagedTasks, footer, setPage, nextPage } = usePagination({
  items: sortedTasks,
  pageSize: 25,
  allFromTablet: true,
  resetOn: [sortKey, sortDir],
})

const tasksLoading = ref(false)
const tasksError = ref('')
const taskRunningId = ref<string | number | null>(null)
const showTaskModal = ref(false)
const modalRef = ref<HTMLElement | null>(null)
useModalChrome(modalRef, () => showTaskModal.value, { onClose: closeTaskModal })
const editingTask = ref<Task | null>(null)
const taskSaving = ref(false)
const taskModalError = ref('')
const taskManualOnly = ref(false)
const taskForm = ref<TaskForm>({ name: '', module: 'apt', action: 'update', target: '', cron_expression: '0 3 * * 0', enabled: true })

// Narrowed to what this host's agent actually reports as active (collectors)
// — a host with e.g. collect_docker off shouldn't offer that module. Always
// keeps the currently selected module visible too, so editing an existing
// task whose collector was disabled afterwards doesn't silently blank it.
const availableModules = computed(() => {
  const filtered = availableScheduledTaskModules(props.collectors)
  if (filtered.some((m) => m.value === taskForm.value.module)) return filtered
  const current = scheduledTaskModules().find((m) => m.value === taskForm.value.module)
  return current ? [...filtered, current] : filtered
})

watch(
  tasks,
  (value) => {
    emit('tasks-count', value.length)
  },
  { deep: true }
)

watch(
  () => props.active,
  (active) => {
    if (active && !tasks.value.length && !tasksLoading.value) {
      void loadTasks()
    }
  },
  { immediate: true }
)

watch(taskManualOnly, (val) => {
  if (val) {
    taskForm.value.enabled = false
    taskForm.value.cron_expression = MANUAL_SENTINEL
  } else {
    taskForm.value.enabled = true
    if (taskForm.value.cron_expression === MANUAL_SENTINEL) {
      taskForm.value.cron_expression = '0 3 * * 0'
    }
  }
})

async function loadTasks(): Promise<void> {
  tasksLoading.value = true
  tasksError.value = ''
  try {
    const { data } = await apiClient.getScheduledTasks(String(props.hostId))
    tasks.value = data
  } catch (e: unknown) {
    tasksError.value = getApiErrorMessage(e, t('host.loadError'))
  } finally {
    tasksLoading.value = false
  }
}

function openCreateTask(): void {
  editingTask.value = null
  taskManualOnly.value = false
  const defaultModule = availableScheduledTaskModules(props.collectors)[0]?.value || 'apt'
  taskForm.value = {
    name: '', module: defaultModule, action: scheduledTaskActions(defaultModule)[0]?.value || '',
    target: '', cron_expression: '0 3 * * 0', enabled: true,
  }
  taskModalError.value = ''
  showTaskModal.value = true
}

function openEditTask(task: Task): void {
  editingTask.value = task
  taskManualOnly.value = isManualOnly(task)
  taskForm.value = { name: task.name, module: task.module, action: task.action, target: task.target || '', cron_expression: task.cron_expression, enabled: task.enabled }
  taskModalError.value = ''
  showTaskModal.value = true
}

function closeTaskModal(): void {
  showTaskModal.value = false
}

async function saveTask(): Promise<void> {
  if (!taskForm.value.name || (!taskForm.value.action && taskForm.value.module !== 'custom')) {
    taskModalError.value = t('host.tasksNameActionRequired')
    return
  }
  if (!taskManualOnly.value && !taskForm.value.cron_expression) {
    taskModalError.value = t('host.tasksCronRequired')
    return
  }
  taskSaving.value = true
  taskModalError.value = ''
  try {
    if (editingTask.value) {
      await apiClient.updateScheduledTask(String(editingTask.value.id), taskForm.value)
    } else {
      await apiClient.createScheduledTask(String(props.hostId), taskForm.value)
    }
    closeTaskModal()
    await loadTasks()
  } catch (e: unknown) {
    const data = (e as { response?: { data?: { error?: string; warning?: string } } }).response?.data
    taskModalError.value = data?.error || data?.warning || t('host.tasksSaveError')
  } finally {
    taskSaving.value = false
  }
}

async function toggleTask(task: Task): Promise<void> {
  try {
    await apiClient.updateScheduledTask(String(task.id), { ...task, enabled: !task.enabled })
    await loadTasks()
  } catch (e: unknown) {
    tasksError.value = getApiErrorMessage(e, t('common.error'))
  }
}

async function runTaskNow(task: Task): Promise<void> {
  taskRunningId.value = task.id
  try {
    const { data } = await apiClient.runScheduledTask(String(task.id))
    addToast(t('scheduledTasks.taskTriggeredToast', { name: task.name }), 'success')
    emit('open-command', {
      id: data.command_id,
      module: task.module,
      action: task.action,
      target: task.target,
      status: 'pending',
      output: '',
    })
    emit('history-changed')
    await loadTasks()
    await pendingCommand.track(data.command_id)
    await loadTasks()
  } catch (e: unknown) {
    tasksError.value = getApiErrorMessage(e, t('common.error'))
  } finally {
    taskRunningId.value = null
  }
}

function openTaskLogs(task: Task): void {
  if (!task.last_command_id) return
  emit('open-command', {
    id: task.last_command_id,
    module: task.module,
    action: task.action,
    target: task.target,
    status: task.last_run_status || 'completed',
    output: '',
  })
}

function taskActions(task: Task): RowAction[] {
  const list: (RowAction | false | undefined | '' | 0)[] = [
    task.last_command_id
      && { key: 'logs', label: t('host.viewLogsTooltip'), icon: IconList, run: () => openTaskLogs(task) },
    props.canRunApt && {
      key: 'run',
      label: t('host.executeTooltip'),
      ariaLabel: t('host.executeTaskAriaLabel'),
      icon: IconPlayerPlay,
      tone: 'success',
      disabled: taskRunningId.value === task.id,
      loading: taskRunningId.value === task.id,
      run: () => { void runTaskNow(task) },
    },
    props.canRunApt
      && { key: 'edit', label: t('host.tasksEditTooltip'), ariaLabel: t('host.tasksEditAriaLabel'), icon: IconPencil, run: () => openEditTask(task) },
    props.canRunApt
      && { key: 'delete', label: t('host.tasksDeleteTooltip'), ariaLabel: t('host.tasksDeleteAriaLabel'), icon: IconTrash, tone: 'danger', run: () => { void confirmDeleteTask(task) } },
  ]
  return list.filter((action): action is RowAction => Boolean(action))
}

async function confirmDeleteTask(task: Task): Promise<void> {
  const confirmed = await dialog.confirm({
    title: t('host.tasksDeleteConfirmTitle'),
    message: t('host.tasksDeleteConfirmMessage', { name: task.name }),
    variant: 'danger',
  })
  if (!confirmed) return
  try {
    await apiClient.deleteScheduledTask(String(task.id))
    await loadTasks()
  } catch (e: unknown) {
    tasksError.value = getApiErrorMessage(e, t('host.tasksDeleteError'))
  }
}
</script>

