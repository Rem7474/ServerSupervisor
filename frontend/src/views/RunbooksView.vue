<template>
  <div>
    <div class="page-header d-print-none mb-4">
      <div class="row g-2 align-items-center">
        <div class="col">
          <div class="page-pretitle">
            <router-link
              to="/"
              class="text-decoration-none"
            >
              {{ t('runbooks.dashboardBreadcrumb') }}
            </router-link>
            <span class="text-muted mx-1">/</span>
            <span>Runbooks</span>
          </div>
          <h1 class="page-title">
            Runbooks
          </h1>
          <div class="text-muted small mt-1">
            {{ t('runbooks.pageSubtitle') }}
          </div>
        </div>
        <div class="col-auto ms-auto">
          <button
            type="button"
            class="btn btn-primary btn-sm"
            @click="startAdd"
          >
            <IconPlus
              :size="14"
              class="icon me-1"
            />
            {{ t('runbooks.newRunbookButton') }}
          </button>
        </div>
      </div>
    </div>

    <div
      v-if="error"
      class="alert alert-danger mb-3"
    >
      {{ error }}
    </div>

    <SortSelect
      v-if="runbooks.length"
      v-model:sort-key="sortKey"
      v-model:direction="sortDir"
      class="d-md-none mb-2"
      :options="sortOptions"
    />
    <div class="card">
      <div
        v-if="loading && !fetched"
        class="card-body text-center py-5"
      >
        <LoadingSkeleton
          variant="table"
          :lines="4"
        />
      </div>
      <div
        v-else-if="runbooks.length === 0"
        class="card-body"
      >
        <EmptyState
          :title="t('runbooks.noRunbookConfiguredTitle')"
          :subtitle="t('runbooks.createSequenceHint')"
          :cta-label="t('runbooks.createFirstRunbookButton')"
          @cta="startAdd"
        />
      </div>
      <div
        v-else
        class="table-responsive scroll-table"
      >
        <table
          class="table table-vcenter table-striped card-table table-mobile-md"
          role="table"
        >
          <thead class="sticky-md-top">
            <tr>
              <th>
                <SortableHeader
                  :label="t('runbooks.nameColumn')"
                  :active="sortKey === 'name'"
                  :direction="sortDir"
                  @toggle="toggleSort('name')"
                />
              </th>
              <th>
                <SortableHeader
                  :label="t('runbooks.stepsColumn')"
                  :active="sortKey === 'steps'"
                  :direction="sortDir"
                  @toggle="toggleSort('steps')"
                />
              </th>
              <th class="w-1">
                {{ t('runbooks.actionsColumn') }}
              </th>
            </tr>
          </thead>
          <tbody role="rowgroup">
            <tr
              v-for="rb in sortedRunbooks"
              :key="rb.id"
              class="flex-row flex-wrap"
              role="row"
            >
              <td
                class="col-12 col-md-auto"
                role="cell"
              >
                <div class="fw-bold">
                  {{ rb.name }}
                </div>
                <div
                  v-if="rb.description"
                  class="text-muted small"
                >
                  {{ rb.description }}
                </div>
              </td>
              <td
                class="flex-fill"
                role="cell"
              >
                <span class="badge bg-azure-lt text-azure">{{ t('runbooks.stepsCountBadge', { count: rb.steps.length }, rb.steps.length) }}</span>
                <div class="text-muted small mt-md-1">
                  {{ hostNamesSummary(rb) }}
                </div>
              </td>
              <td
                class="flex-fill"
                role="cell"
              >
                <div class="btn-group">
                  <button
                    type="button"
                    class="btn btn-icon btn-sm btn-ghost-success"
                    :title="t('runbooks.runButton')"
                    :aria-label="t('runbooks.runButton')"
                    :disabled="runningIds.has(rb.id)"
                    @click="handleRun(rb)"
                  >
                    <span
                      v-if="runningIds.has(rb.id)"
                      class="spinner-border spinner-border-sm"
                    />
                    <IconPlayerPlay
                      v-else
                      :size="14"
                      class="icon"
                    />
                  </button>
                  <button
                    type="button"
                    class="btn btn-icon btn-sm btn-ghost-secondary"
                    :title="t('runbooks.historyButton')"
                    :aria-label="t('runbooks.historyButton')"
                    @click="openHistory(rb)"
                  >
                    <IconHistory
                      :size="14"
                      class="icon"
                    />
                  </button>
                  <button
                    type="button"
                    class="btn btn-icon btn-sm btn-ghost-secondary"
                    :title="t('runbooks.editButton')"
                    :aria-label="t('runbooks.editButton')"
                    @click="startEdit(rb)"
                  >
                    <IconPencil
                      :size="14"
                      class="icon"
                    />
                  </button>
                  <button
                    type="button"
                    class="btn btn-icon btn-sm btn-ghost-danger"
                    :title="t('runbooks.deleteButton')"
                    :aria-label="t('runbooks.deleteButton')"
                    @click="handleDelete(rb)"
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
    </div>

    <!-- Create/edit modal -->
    <div
      v-if="showModal"
      ref="editModalRef"
      class="modal modal-blur fade show d-block"
      tabindex="-1"
      role="dialog"
      aria-modal="true"
    >
      <div class="modal-dialog modal-lg modal-dialog-centered modal-dialog-scrollable modal-fullscreen-sm-down">
        <div class="modal-content">
          <div class="modal-header">
            <h5 class="modal-title">
              {{ editingRunbook ? t('runbooks.editRunbookTitle') : t('runbooks.newRunbookTitle') }}
            </h5>
            <button
              type="button"
              :aria-label="t('common.close')"
              class="btn-close"
              @click="requestCloseModal"
            />
          </div>
          <div class="modal-body">
            <div
              v-if="saveError"
              class="alert alert-danger py-2"
            >
              {{ saveError }}
            </div>
            <div class="mb-3">
              <label
                :for="`${uid}-1`"
                class="form-label"
              >{{ t('runbooks.nameColumn') }}</label>
              <input
                :id="`${uid}-1`"
                v-model="form.name"
                type="text"
                class="form-control"
                :placeholder="t('runbooks.namePlaceholder')"
              >
            </div>
            <div class="mb-3">
              <label
                :for="`${uid}-2`"
                class="form-label"
              >Description</label>
              <textarea
                :id="`${uid}-2`"
                v-model="form.description"
                class="form-control"
                rows="2"
                :placeholder="t('runbooks.optionalPlaceholder')"
              />
            </div>

            <label
              :for="`${uid}-3`"
              class="form-label"
            >{{ t('runbooks.stepsOrderedLabel') }}</label>
            <div
              v-for="(step, index) in form.steps"
              :key="stepKey(step)"
              class="border rounded p-2 mb-2"
            >
              <div class="row g-2 align-items-end">
                <div class="col-auto pt-2 fw-bold text-muted">
                  {{ index + 1 }}
                </div>
                <div class="col">
                  <DispatchStepEditor
                    v-model:host-id="step.host_id"
                    v-model:module="step.module"
                    v-model:action="step.action"
                    v-model:target="step.target"
                    :actions-for-module="actionsForModule"
                    :target-config="runbookTargetConfig"
                  />
                </div>
                <div class="col-auto">
                  <button
                    type="button"
                    class="btn btn-icon btn-sm btn-ghost-danger"
                    :title="t('runbooks.removeStepTooltip')"
                    :aria-label="t('runbooks.removeStepTooltip')"
                    @click="form.steps.splice(index, 1)"
                  >
                    <IconTrash
                      :size="16"
                      class="icon"
                    />
                  </button>
                </div>
              </div>
              <label class="form-check mt-2 mb-0">
                <input
                  :id="`${uid}-3`"
                  v-model="step.continue_on_failure"
                  class="form-check-input"
                  type="checkbox"
                >
                <span class="form-check-label small">{{ t('runbooks.continueOnFailureLabel') }}</span>
              </label>
            </div>
            <button
              type="button"
              class="btn btn-sm"
              @click="form.steps.push(emptyStep())"
            >
              <IconPlus
                :size="16"
                class="icon me-1"
              />
              {{ t('runbooks.addStepButton') }}
            </button>
          </div>
          <div class="modal-footer">
            <button
              type="button"
              class="btn"
              :disabled="saving"
              @click="requestCloseModal"
            >
              {{ t('common.cancel') }}
            </button>
            <button
              type="button"
              class="btn btn-primary"
              :disabled="saving || !canSave"
              @click="handleSave"
            >
              {{ saving ? t('common.saving') : t('common.save') }}
            </button>
          </div>
        </div>
      </div>
    </div>
    <div
      v-if="showModal"
      class="modal-backdrop fade show"
    />

    <!-- History modal -->
    <div
      v-if="historyRunbook"
      ref="historyModalRef"
      class="modal modal-blur fade show d-block"
      tabindex="-1"
      role="dialog"
      aria-modal="true"
    >
      <div class="modal-dialog modal-lg modal-dialog-centered modal-dialog-scrollable modal-fullscreen-sm-down">
        <div class="modal-content">
          <div class="modal-header">
            <h5 class="modal-title">
              {{ t('runbooks.historyTitle', { name: historyRunbook.name }) }}
            </h5>
            <button
              type="button"
              :aria-label="t('common.close')"
              class="btn-close"
              @click="closeHistory"
            />
          </div>
          <div class="modal-body">
            <div v-if="executionsLoading">
              <LoadingSkeleton variant="table" />
            </div>
            <EmptyState
              v-else-if="executions.length === 0"
              :title="t('runbooks.noExecutionForRunbookTitle')"
            />
            <div
              v-else
              class="table-responsive scroll-table"
            >
              <table
                class="table table-hover table-sm table-vcenter table-mobile-md"
                role="table"
              >
                <thead class="sticky-md-top">
                  <tr>
                    <th>{{ t('runbooks.stateColumn') }}</th>
                    <th>{{ t('runbooks.triggeredByColumn') }}</th>
                    <th>{{ t('runbooks.startedColumn') }}</th>
                    <th>{{ t('runbooks.completedColumn') }}</th>
                  </tr>
                </thead>
                <tbody role="rowgroup">
                  <template
                    v-for="exec in executions"
                    :key="exec.id"
                  >
                    <tr
                      class="cursor-pointer flex-row flex-wrap"
                      role="button"
                      tabindex="0"
                      @click="selectExecution(exec)"
                      @keydown.enter="selectExecution(exec)"
                      @keydown.space.prevent="selectExecution(exec)"
                    >
                      <td
                        class="flex-fill"
                        role="cell"
                      >
                        <span
                          class="badge"
                          :class="execBadgeColor(exec.status)"
                        >{{ executionStatusLabel(exec.status) }}</span>
                      </td>
                      <td
                        class="flex-fill"
                        role="cell"
                      >
                        {{ exec.triggered_by }}
                      </td>
                      <td
                        class="text-muted small flex-fill"
                        role="cell"
                      >
                        {{ formatDate(exec.started_at) }}
                      </td>
                      <td
                        class="text-muted small flex-fill"
                        :class="{ 'd-none d-md-table-cell': !exec.completed_at }"
                        role="cell"
                        :data-label="t('runbooks.endedLabel')"
                      >
                        {{ exec.completed_at ? formatDate(exec.completed_at) : '-' }}
                      </td>
                    </tr>
                    <tr v-if="selectedExecution?.id === exec.id">
                      <td
                        colspan="4"
                        class="bg-dark-subtle"
                      >
                        <table
                          class="table table-vcenter table-sm mb-0 table-mobile-md"
                          role="table"
                        >
                          <thead>
                            <tr>
                              <th>#</th>
                              <th>{{ t('runbooks.hostColumn') }}</th>
                              <th>Action</th>
                              <th>{{ t('runbooks.stateColumn') }}</th>
                              <th />
                            </tr>
                          </thead>
                          <tbody role="rowgroup">
                            <tr
                              v-for="s in selectedExecution.steps"
                              :key="s.position"
                              class="flex-row flex-wrap"
                              role="row"
                            >
                              <td
                                class="col-2 col-md-auto order-first"
                                role="cell"
                              >
                                {{ s.position + 1 }}
                              </td>
                              <td
                                class="flex-fill order-first"
                                role="cell"
                              >
                                {{ hostName(s.host_id) }}
                              </td>
                              <td
                                class="col-12 col-md-auto"
                                role="cell"
                              >
                                <code>{{ s.module }}/{{ s.action }}{{ s.target ? ' → ' + s.target : '' }}</code>
                              </td>
                              <td
                                class="flex-fill text-end text-md-start order-first"
                                role="cell"
                              >
                                <span
                                  v-if="s.status"
                                  class="badge"
                                  :class="execBadgeColor(s.status)"
                                >{{ executionStatusLabel(s.status) }}
                                  <span
                                    v-if="s.status === 'running' || s.status === 'pending'"
                                    class="spinner-border spinner-border-sm ms-1"
                                  /></span>
                                <span
                                  v-else
                                  class="text-muted small"
                                >{{ t('runbooks.pendingLowerLabel') }}</span>
                              </td>
                              <td
                                class="flex-fill"
                                :class="s.command_id ? '' : 'd-none d-md-table-cell'"
                                role="cell"
                              >
                                <div class="btn-list justify-content-md-end flex-wrap flex-md-nowrap">
                                  <button
                                    v-if="s.command_id"
                                    type="button"
                                    class="btn btn-sm btn-ghost-secondary"
                                    :title="t('runbooks.viewStepLogsTooltip')"
                                    @click="openStepLogs(s)"
                                  >
                                    <IconFileText :size="16" />
                                  </button>
                                </div>
                              </td>
                            </tr>
                          </tbody>
                        </table>
                      </td>
                    </tr>
                  </template>
                </tbody>
              </table>
            </div>

            <div
              v-if="showStepLogPanel"
              class="mt-3 step-log-box"
            >
              <CommandLogPanel
                :command="selectedStepCommand"
                :show="showStepLogPanel"
                inline
                :title="t('runbooks.stepLogsTitle')"
                :empty-text="t('runbooks.noStepSelectedTitle')"
                @close="closeStepLogs"
                @open="showStepLogPanel = true"
              />
            </div>
          </div>
          <div class="modal-footer">
            <button
              type="button"
              class="btn"
              @click="closeHistory"
            >
              {{ t('common.close') }}
            </button>
          </div>
        </div>
      </div>
    </div>
    <div
      v-if="historyRunbook"
      class="modal-backdrop fade show"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconFileText, IconHistory, IconPencil, IconPlayerPlay, IconPlus, IconTrash } from '@tabler/icons-vue'
import EmptyState from '../components/EmptyState.vue'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import SortableHeader from '../components/common/SortableHeader.vue'
import SortSelect from '../shared/ui/SortSelect.vue'
import DispatchStepEditor from '../components/DispatchStepEditor.vue'
import CommandLogPanel from '../components/host/CommandLogPanel.vue'
import { compareValues } from '../utils/sort'
import {
  useRunbooks, actionsForModule, moduleRequiresTarget, emptyStep,
} from '../composables/useRunbooks'
import { useConfirmDialog } from '../composables/useConfirmDialog'
import { useModalChrome } from '../composables/useModalChrome'
import { useUnsavedGuard } from '../composables/useUnsavedGuard'
import type { Runbook, RunbookStepCreate } from '../types/generated'
import { execBadgeColor } from '../utils/statusClasses'
import { formatDateTimeSeconds } from '../utils/formatters'

const uid = useId()

const {
  hostsStore, runbooks, loading, fetched, error,
  showModal, editingRunbook, saving, saveError,
  historyRunbook, executions, executionsLoading, selectedExecution, runningIds,
  loadRunbooks, startAdd, startEdit, closeModal, saveRunbook, deleteRunbook, runRunbook,
  openHistory, closeHistory, selectExecution,
  selectedStepCommand, showStepLogPanel, openStepLogs, closeStepLogs,
} = useRunbooks()

const { t } = useI18n()

const sortKey = ref<'name' | 'steps'>('name')
const sortDir = ref<'asc' | 'desc'>('asc')

function toggleSort(key: 'name' | 'steps'): void {
  if (sortKey.value === key) {
    sortDir.value = sortDir.value === 'asc' ? 'desc' : 'asc'
  } else {
    sortKey.value = key
    sortDir.value = 'asc'
  }
}

const sortedRunbooks = computed(() => {
  const key = sortKey.value
  const dir = sortDir.value
  return [...runbooks.value].sort((a, b) => {
    if (key === 'steps') {
      return compareValues(a.steps.length, b.steps.length, dir)
    }
    return compareValues(a.name, b.name, dir)
  })
})

const sortOptions = computed(() => [
  { key: 'name' as const, label: t('runbooks.nameColumn') },
  { key: 'steps' as const, label: t('runbooks.stepsColumn') },
])

const editModalRef = ref<HTMLElement | null>(null)
const historyModalRef = ref<HTMLElement | null>(null)
useModalChrome(editModalRef, () => showModal.value, { onClose: requestCloseModal })
useModalChrome(historyModalRef, () => !!historyRunbook.value, { onClose: closeHistory })

const dialog = useConfirmDialog()

const form = reactive<{ name: string; description: string; steps: RunbookStepCreate[] }>({
  name: '', description: '', steps: [emptyStep()],
})

const { guardedClose } = useUnsavedGuard(editModalRef, () => form)

function requestCloseModal(): void {
  void guardedClose(closeModal)
}

watch(showModal, (open) => {
  if (!open) return
  if (editingRunbook.value) {
    form.name = editingRunbook.value.name
    form.description = editingRunbook.value.description
    form.steps = editingRunbook.value.steps.map((s) => ({
      host_id: s.host_id, module: s.module, action: s.action, target: s.target,
      payload: s.payload, continue_on_failure: s.continue_on_failure,
    }))
  } else {
    form.name = ''
    form.description = ''
    form.steps = [emptyStep()]
  }
})

const canSave = computed(() =>
  form.name.trim().length > 0 &&
  form.steps.length > 0 &&
  form.steps.every((s) => s.host_id && s.module && s.action)
)

function runbookTargetConfig(module: string): { label: string; placeholder?: string } | null {
  if (!moduleRequiresTarget(module)) return null
  return { label: t('runbooks.targetLabel'), placeholder: module === 'custom' ? t('runbooks.taskIdPlaceholder') : t('runbooks.serviceNamePlaceholder') }
}

async function handleSave(): Promise<void> {
  await saveRunbook(form.name.trim(), form.description.trim(), form.steps)
}

async function handleDelete(rb: Runbook): Promise<void> {
  const confirmed = await dialog.confirm({
    title: t('runbooks.deleteRunbookConfirmTitle'),
    message: t('runbooks.deleteRunbookConfirmMessage', { name: rb.name }),
    variant: 'danger',
  })
  if (!confirmed) return
  await deleteRunbook(rb)
}

async function handleRun(rb: Runbook): Promise<void> {
  const confirmed = await dialog.confirm({
    title: t('runbooks.runRunbookConfirmTitle'),
    message: t('runbooks.runRunbookConfirmMessage', { name: rb.name, count: rb.steps.length }, rb.steps.length),
    variant: 'warning',
  })
  if (!confirmed) return
  await runRunbook(rb)
}

function hostName(hostId: string): string {
  const host = hostsStore.hosts.find((h) => h.id === hostId)
  return host?.name || host?.hostname || hostId
}

function hostNamesSummary(rb: Runbook): string {
  const names = Array.from(new Set(rb.steps.map((s) => hostName(s.host_id))))
  return names.join(', ')
}

function executionStatusLabel(status: string): string {
  if (status === 'running') return t('common.stateRunning')
  if (status === 'completed') return t('common.stateCompleted')
  if (status === 'failed') return t('common.stateFailed')
  if (status === 'pending') return t('common.statePending')
  return status || t('common.statusUnknown')
}


function formatDate(dateStr: string | undefined | null): string {
  return formatDateTimeSeconds(dateStr, '')
}

onMounted(async () => {
  await Promise.all([loadRunbooks(), hostsStore.fetchHosts()])
})

// Stable per-step key, so removing a step doesn't hand the next step's row
// (and its DispatchStepEditor state) to a different step. Kept outside the
// step objects so the saved payload is unchanged.
const stepKeys = new WeakMap<object, number>()
let nextStepKey = 0
function stepKey(step: object): number {
  let key = stepKeys.get(step)
  if (key === undefined) {
    key = ++nextStepKey
    stepKeys.set(step, key)
  }
  return key
}
</script>

<style scoped>
/* The inline log console fills its parent, which needs a fixed height; Tabler has none this tall. */
.step-log-box {
  height: 20rem;
}
</style>
