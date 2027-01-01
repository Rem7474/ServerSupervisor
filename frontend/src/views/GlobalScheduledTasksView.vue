<template>
  <div>
    <div class="page-header mb-3">
      <div class="d-flex flex-column flex-lg-row align-items-lg-center justify-content-between gap-2">
        <div>
          <div class="page-pretitle">
            <router-link
              to="/"
              class="text-decoration-none"
            >
              {{ t('scheduledTasks.dashboardBreadcrumb') }}
            </router-link>
            <span class="text-muted mx-1">/</span>
            <span>{{ t('scheduledTasks.pageTitle') }}</span>
          </div>
          <h1 class="page-title">
            {{ t('scheduledTasks.pageTitle') }}
          </h1>
        </div>
        <div class="d-flex flex-wrap align-items-center gap-3">
          <PageRefreshBar
            v-model="autoRefresh"
            :interval-sec="TASKS_REFRESH_SEC"
            :last-updated-at="lastUpdatedAt"
            class="mb-0"
          />
          <button
            v-if="canManage"
            type="button"
            class="btn btn-primary btn-sm"
            @click="openCreate"
          >
            {{ t('scheduledTasks.newTaskButton') }}
          </button>
        </div>
      </div>
    </div>

    <DataToolbar
      searchable
      :search="filterText"
      :search-placeholder="t('scheduledTasks.searchPlaceholder')"
      :active-filters="[filterHost, filterModule, filterStatus].filter(Boolean).length"
      @update:search="filterText = $event"
    >
      <template #phone>
        <SortSelect
          v-model:sort-key="sortKey"
          v-model:direction="sortDir"
          class="d-md-none btn-sm"
          icon-only
          :options="sortOptions"
        />
      </template>
      <template #right>
        <div class="d-flex flex-wrap gap-2 align-items-center">
          <select
            v-model="filterHost"
            class="form-select form-select-sm w-auto flex-fill flex-sm-grow-0"
            data-test="tasks-filter"
          >
            <option value="">
              {{ t('scheduledTasks.allHostsOption') }}
            </option>
            <option
              v-for="host in hostList"
              :key="host"
              :value="host"
            >
              {{ host }}
            </option>
          </select>
          <select
            v-model="filterModule"
            class="form-select form-select-sm w-auto flex-fill flex-sm-grow-0"
            data-test="tasks-filter"
          >
            <option value="">
              {{ t('scheduledTasks.allModulesOption') }}
            </option>
            <option value="apt">
              apt
            </option>
            <option value="docker">
              docker
            </option>
            <option value="systemd">
              systemd
            </option>
            <option value="journal">
              journal
            </option>
            <option value="processes">
              processes
            </option>
            <option value="custom">
              custom
            </option>
            <option value="restic">
              restic
            </option>
          </select>
          <select
            v-model="filterStatus"
            class="form-select form-select-sm w-auto flex-fill flex-sm-grow-0"
            data-test="tasks-filter"
          >
            <option value="">
              {{ t('scheduledTasks.allStatusesOption') }}
            </option>
            <option value="enabled">
              {{ t('scheduledTasks.enabledStatusOption') }}
            </option>
            <option value="disabled">
              {{ t('scheduledTasks.disabledStatusOption') }}
            </option>
            <option value="manual">
              {{ t('scheduledTasks.manualStatusOption') }}
            </option>
            <option value="failed">
              {{ t('scheduledTasks.failedStatusOption') }}
            </option>
          </select>
          <span class="d-none d-md-inline text-muted small text-nowrap">
            {{ t('scheduledTasks.taskCountLabel', { filtered: filteredTasks.length, total: tasks.length }, tasks.length) }}
          </span>
        </div>
      </template>
    </DataToolbar>

    <div
      v-if="error"
      class="alert alert-danger"
    >
      {{ error }}
    </div>

    <div class="card">
      <div
        v-if="loading && !tasks.length"
        class="card-body"
      >
        <LoadingSkeleton variant="table" />
      </div>
      <div
        v-else-if="!filteredTasks.length"
        class="card-body"
      >
        <EmptyState
          :icon="IconClock"
          :title="t('scheduledTasks.noTaskFoundTitle')"
          :subtitle="tasks.length ? t('scheduledTasks.adjustFiltersHint') : canManage ? t('scheduledTasks.clickNewTaskHint') : t('scheduledTasks.noTaskConfiguredHint')"
        />
      </div>
      <template v-else>
        <PhoneListHeader
          v-model:selecting="selecting"
          :label="t('scheduledTasks.taskCountLabel', { filtered: filteredTasks.length, total: tasks.length }, tasks.length)"
          :selectable="canManage"
          :all-selected="allVisibleSelected"
          @toggle-all="toggleSelectAll"
          @clear="clearSelection"
        />
        <div
          class="table-responsive scroll-table"
        >
          <table
            class="table table-vcenter table-hover card-table table-mobile-md"
            role="table"
          >
            <thead class="sticky-md-top">
              <tr>
                <th
                  v-if="canManage"
                  class="w-1"
                  data-test="tasks-select-col"
                >
                  <label class="form-check mb-0">
                    <input
                      class="form-check-input"
                      type="checkbox"
                      :checked="allVisibleSelected"
                      :aria-label="t('scheduledTasks.selectAllVisibleAriaLabel')"
                      @change="toggleSelectAll(($event.target as HTMLInputElement).checked)"
                    >
                  </label>
                </th>
                <th>
                  <SortableHeader
                    :label="t('scheduledTasks.hostColumn')"
                    :active="sortKey === 'host_name'"
                    :direction="sortDir"
                    @toggle="toggleSort('host_name')"
                  />
                </th>
                <th>
                  <SortableHeader
                    :label="t('scheduledTasks.nameColumn')"
                    :active="sortKey === 'name'"
                    :direction="sortDir"
                    @toggle="toggleSort('name')"
                  />
                </th>
                <th class="d-none d-md-table-cell">
                  {{ t('scheduledTasks.moduleActionColumn') }}
                </th>
                <th class="d-none d-md-table-cell">
                  <SortableHeader
                    :label="t('common.dispatchSchedulingLabel')"
                    :active="sortKey === 'next_run_at'"
                    :direction="sortDir"
                    @toggle="toggleSort('next_run_at')"
                  />
                </th>
                <th class="d-none d-md-table-cell">
                  <SortableHeader
                    :label="t('scheduledTasks.lastResultColumn')"
                    :active="sortKey === 'last_run_at'"
                    :direction="sortDir"
                    @toggle="toggleSort('last_run_at')"
                  />
                </th>
                <th>{{ t('scheduledTasks.enabledColumn') }}</th>
                <th />
              </tr>
            </thead>
            <tbody role="rowgroup">
              <tr
                v-for="task in filteredTasks"
                :key="task.id"
                class="flex-row"
                role="row"
                :class="{ 'table-active': selectedIds.has(task.id), 'opacity-60': !task.enabled }"
              >
                <td
                  v-if="canManage"
                  :class="{ 'd-none d-md-table-cell': !selecting }"
                  role="cell"
                >
                  <label class="form-check mb-0">
                    <input
                      class="form-check-input"
                      type="checkbox"
                      :checked="selectedIds.has(task.id)"
                      :aria-label="t('scheduledTasks.selectTaskAriaLabel', { name: task.name })"
                      @change="toggleSelected(task.id, ($event.target as HTMLInputElement).checked)"
                    >
                  </label>
                </td>
                <td
                  class="d-none d-md-table-cell"
                  role="cell"
                >
                  <router-link
                    :to="`/hosts/${task.host_id}`"
                    class="text-decoration-none fw-medium"
                  >
                    {{ task.host_name }}
                  </router-link>
                </td>
                <td
                  class="flex-fill overflow-hidden"
                  role="cell"
                >
                  <div class="d-flex align-items-start gap-2">
                    <span
                      class="me-auto"
                      :class="{ 'fw-semibold text-break': isPhone }"
                    >{{ task.name }}</span>
                    <template v-if="isPhone && !isManualOnly(task)">
                      <label
                        v-if="canManage"
                        class="form-check form-switch flex-shrink-0 m-0"
                      >
                        <input
                          type="checkbox"
                          class="form-check-input"
                          :checked="task.enabled"
                          :aria-label="task.name"
                          @click.prevent="toggleTask(task)"
                        >
                      </label>
                      <span
                        v-else
                        class="badge flex-shrink-0"
                        :class="task.enabled ? 'bg-success-lt' : 'bg-secondary-lt'"
                      >{{ task.enabled ? t('scheduledTasks.enabledStatusOption') : t('scheduledTasks.disabledStatusOption') }}</span>
                    </template>
                  </div>
                  <template v-if="isPhone">
                    <div class="small text-secondary text-truncate">
                      <router-link
                        :to="`/hosts/${task.host_id}`"
                        class="text-reset"
                      >
                        {{ task.host_name }}
                      </router-link>
                      · {{ isManualOnly(task) ? t('scheduledTasks.manualBadge') : describeCron(task.cron_expression) || task.cron_expression }}
                    </div>
                    <div class="small text-secondary text-truncate">
                      <span class="badge bg-blue-lt me-1">{{ task.module }}</span>
                      {{ task.action }}<template v-if="task.target">
                        — {{ task.target }}
                      </template>
                    </div>
                    <div class="d-flex flex-wrap align-items-center gap-2 small mt-1">
                      <span
                        v-if="task.last_run_status"
                        :class="statusBadge(task.last_run_status)"
                      >{{ commandStatusLabel(task.last_run_status) }}</span>
                      <span
                        v-else
                        class="text-secondary"
                      >{{ t('scheduledTasks.lastResultColumn') }} : {{ t('scheduledTasks.neverRunLabel') }}</span>
                      <span
                        v-if="!isManualOnly(task) && task.next_run_at"
                        class="text-primary"
                      >{{ t('scheduledTasks.nextRunArrowLabel', { date: formatDate(task.next_run_at) }) }}</span>
                    </div>
                  </template>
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
                  >— {{ task.target }}</span>
                </td>
                <td
                  class="d-none d-md-table-cell"
                  role="cell"
                >
                  <span
                    v-if="isManualOnly(task)"
                    class="badge bg-secondary-lt text-secondary"
                  >{{ t('scheduledTasks.manualBadge') }}</span>
                  <template v-else>
                    <code
                      class="small"
                    >{{ task.cron_expression }}</code>
                    <div
                      v-if="describeCron(task.cron_expression)"
                      class="text-muted small"
                    >
                      {{ describeCron(task.cron_expression) }}
                    </div>
                    <div
                      v-if="task.next_run_at"
                      class="text-primary small"
                    >
                      {{ t('scheduledTasks.nextRunArrowLabel', { date: formatDate(task.next_run_at) }) }}
                    </div>
                  </template>
                </td>
                <td
                  class="d-none d-md-table-cell"
                  role="cell"
                >
                  <span
                    v-if="task.last_run_status"
                    :class="statusBadge(task.last_run_status)"
                  >
                    {{ commandStatusLabel(task.last_run_status) }}
                    <span
                      v-if="task.last_run_at"
                      class="ms-1 text-muted small"
                    >{{ formatDate(task.last_run_at) }}</span>
                  </span>
                  <span
                    v-else
                    class="text-muted"
                  >{{ t('scheduledTasks.neverRunLabel') }}</span>
                </td>
                <td
                  class="d-none d-md-table-cell"
                  data-test="task-enabled"
                  role="cell"
                >
                  <span
                    v-if="isManualOnly(task)"
                    class="text-muted small"
                  >—</span>
                  <span
                    v-else-if="!canManage"
                    class="badge"
                    :class="task.enabled ? 'bg-success-lt' : 'bg-secondary-lt'"
                  >
                    {{ task.enabled ? t('scheduledTasks.yesWord') : t('scheduledTasks.noWord') }}
                  </span>
                  <label
                    v-else
                    class="d-inline-flex m-0"
                  >
                    <!-- The box follows the server's answer, not the tap. -->
                    <input
                      type="checkbox"
                      class="form-check-input m-0"
                      :checked="task.enabled"
                      :aria-label="task.name"
                      @click.prevent="toggleTask(task)"
                    >
                  </label>
                </td>
                <td
                  class="text-md-end"
                  role="cell"
                >
                  <RowActions
                    :actions="rowActions(task)"
                    :name="task.name"
                  />
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
    </div>

    <BulkActionBar
      :count="selectedIds.size"
      :label="t('common.bulkSelectedTasks', { count: selectedIds.size }, selectedIds.size)"
      @clear="clearSelection"
    >
      <button
        type="button"
        class="btn btn-sm btn-success"
        :disabled="bulkLoading"
        @click="handleBulkEnable(selectedTasks)"
      >
        {{ t('scheduledTasks.enableButton') }}
      </button>
      <button
        type="button"
        class="btn btn-sm"
        :disabled="bulkLoading"
        @click="handleBulkDisable(selectedTasks)"
      >
        {{ t('scheduledTasks.disableButton') }}
      </button>
      <button
        type="button"
        class="btn btn-sm btn-outline-primary"
        :disabled="bulkLoading"
        @click="handleBulkRun(selectedTasks)"
      >
        {{ t('scheduledTasks.runNowButton') }}
      </button>
      <button
        type="button"
        class="btn btn-sm btn-outline-danger"
        :disabled="bulkLoading"
        @click="handleBulkDelete(selectedTasks)"
      >
        {{ t('scheduledTasks.deleteButton') }}
      </button>
    </BulkActionBar>

    <!-- Create task modal -->
    <template v-if="createModalOpen">
      <div
        ref="createModalRef"
        class="modal modal-blur fade show d-block"
        tabindex="-1"
        role="dialog"
        aria-modal="true"
        @click.self="requestCloseCreate"
      >
        <div class="modal-dialog modal-lg modal-dialog-centered modal-dialog-scrollable modal-fullscreen-sm-down">
          <div class="modal-content">
            <div class="modal-header">
              <h5 class="modal-title">
                {{ t('scheduledTasks.newScheduledTaskTitle') }}
              </h5>
              <button
                type="button"
                :aria-label="t('common.close')"
                class="btn-close"
                @click="requestCloseCreate"
              />
            </div>
            <form
              class="d-flex flex-column overflow-hidden"
              @submit.prevent="saveCreate"
            >
              <div class="modal-body">
                <div
                  v-if="createError"
                  class="alert alert-danger py-2 mb-3"
                >
                  {{ createError }}
                </div>
                <div class="row g-3">
                  <div class="col-md-6">
                    <label
                      :for="`${uid}-1`"
                      class="form-label required"
                    >{{ t('scheduledTasks.nameColumn') }}</label>
                    <input
                      :id="`${uid}-1`"
                      v-model="createForm.name"
                      type="text"
                      class="form-control"
                      :placeholder="t('scheduledTasks.namePlaceholder')"
                      required
                    >
                  </div>
                  <div class="col-12">
                    <DispatchStepEditor
                      v-model:host-id="createForm.host_id"
                      v-model:module="createForm.module"
                      v-model:action="createForm.action"
                      v-model:target="createForm.target"
                      v-model:cron-expression="createForm.cron_expression"
                      :actions-for-module="scheduledTaskActionsForModule"
                      :target-config="scheduledTaskTargetConfig"
                      :modules="scheduledTaskModules"
                      :show-cron="!createManualOnly"
                    />
                  </div>
                  <div class="col-12">
                    <label class="form-check form-switch">
                      <input
                        v-model="createManualOnly"
                        type="checkbox"
                        class="form-check-input"
                      >
                      <span class="form-check-label">{{ t('scheduledTasks.manualOnlyLabel') }}</span>
                    </label>
                  </div>
                  <div
                    v-if="!createManualOnly && createNextRun"
                    class="col-12"
                  >
                    <div class="form-hint text-primary">
                      {{ t('scheduledTasks.nextRunLabel', { date: formatDate(createNextRun?.toISOString()) }) }}
                    </div>
                  </div>
                  <div
                    v-if="!createManualOnly"
                    class="col-12"
                  >
                    <label class="form-check">
                      <input
                        v-model="createForm.enabled"
                        type="checkbox"
                        class="form-check-input"
                      >
                      <span class="form-check-label">{{ t('scheduledTasks.enabledAutoScheduledLabel') }}</span>
                    </label>
                  </div>
                </div>
              </div>
              <div class="modal-footer">
                <button
                  type="button"
                  class="btn link-secondary"
                  :disabled="createSaving"
                  @click="requestCloseCreate"
                >
                  {{ t('common.cancel') }}
                </button>
                <button
                  type="submit"
                  class="btn btn-primary"
                  :disabled="createSaving || !createForm.host_id"
                >
                  <span
                    v-if="createSaving"
                    class="spinner-border spinner-border-sm me-1"
                  />
                  {{ t('scheduledTasks.createTaskButton') }}
                </button>
              </div>
            </form>
          </div>
        </div>
      </div>
      <div class="modal-backdrop fade show" />
    </template>

    <!-- Edit task modal -->
    <template v-if="editTask">
      <div
        ref="editModalRef"
        class="modal modal-blur fade show d-block"
        tabindex="-1"
        role="dialog"
        aria-modal="true"
        @click.self="requestCloseEdit"
      >
        <div class="modal-dialog modal-dialog-centered modal-dialog-scrollable modal-fullscreen-sm-down">
          <div class="modal-content">
            <div class="modal-header">
              <h5 class="modal-title">
                {{ t('scheduledTasks.editTaskTitle') }}
              </h5>
              <button
                type="button"
                :aria-label="t('common.close')"
                class="btn-close"
                @click="requestCloseEdit"
              />
            </div>
            <div class="modal-body">
              <div class="mb-3">
                <label
                  :for="`${uid}-2`"
                  class="form-label"
                >{{ t('scheduledTasks.nameColumn') }}</label>
                <input
                  :id="`${uid}-2`"
                  v-model="editForm.name"
                  type="text"
                  class="form-control"
                >
              </div>
              <div class="mb-3 form-check form-switch">
                <input
                  id="editManualOnly"
                  v-model="editManualOnly"
                  type="checkbox"
                  class="form-check-input"
                >
                <label
                  class="form-check-label"
                  for="editManualOnly"
                >{{ t('scheduledTasks.manualOnlyLabel') }}</label>
              </div>
              <div
                v-if="!editManualOnly"
                class="mb-3"
              >
                <div class="form-label">
                  {{ t('common.dispatchSchedulingLabel') }}
                </div>
                <CronBuilder v-model="editForm.cron_expression" />
                <div
                  v-if="editNextRun"
                  class="form-hint text-primary"
                >
                  {{ t('scheduledTasks.nextRunLabel', { date: formatDate(editNextRun?.toISOString()) }) }}
                </div>
              </div>
              <div
                v-if="!editManualOnly"
                class="mb-3 form-check"
              >
                <input
                  id="editEnabled"
                  v-model="editForm.enabled"
                  type="checkbox"
                  class="form-check-input"
                >
                <label
                  class="form-check-label"
                  for="editEnabled"
                >{{ t('scheduledTasks.enabledColumn') }}</label>
              </div>
              <div
                v-if="editError"
                class="alert alert-danger py-2"
              >
                {{ editError }}
              </div>
            </div>
            <div class="modal-footer">
              <button
                type="button"
                class="btn btn-secondary"
                @click="requestCloseEdit"
              >
                {{ t('common.cancel') }}
              </button>
              <button
                type="button"
                class="btn btn-primary"
                :disabled="editSaving"
                @click="saveEdit"
              >
                <span
                  v-if="editSaving"
                  class="spinner-border spinner-border-sm me-1"
                />
                {{ t('common.save') }}
              </button>
            </div>
          </div>
        </div>
      </div>
      <div class="modal-backdrop fade show" />
    </template>

    <!-- Execution history modal -->
    <template v-if="historyTask">
      <div
        ref="historyModalRef"
        class="modal modal-blur fade show d-block"
        tabindex="-1"
        role="dialog"
        aria-modal="true"
        @click.self="historyTask = null"
      >
        <div class="modal-dialog modal-xl modal-dialog-centered modal-dialog-scrollable modal-fullscreen-sm-down">
          <div class="modal-content">
            <div class="modal-header">
              <div>
                <h5 class="modal-title mb-0">
                  {{ t('scheduledTasks.executionHistoryTooltip') }}
                </h5>
                <div class="text-muted small mt-1">
                  <span class="badge bg-blue-lt me-1">{{ historyTask.module }}</span>
                  {{ historyTask.name }}
                  <span class="text-muted ms-1">— {{ historyTask.host_name }}</span>
                </div>
              </div>
              <button
                type="button"
                :aria-label="t('common.close')"
                class="btn-close"
                @click="historyTask = null"
              />
            </div>
            <div class="modal-body p-0">
              <div v-if="historyLoading">
                <LoadingSkeleton variant="table" />
              </div>
              <div
                v-else-if="historyError"
                class="alert alert-danger m-3"
              >
                {{ historyError }}
              </div>
              <EmptyState
                v-else-if="!executions.length"
                :title="t('scheduledTasks.noExecutionForTaskTitle')"
              />
              <div v-else>
                <div class="table-responsive">
                  <table
                    class="table table-vcenter table-hover mb-0 table-mobile-md"
                    role="table"
                  >
                    <thead>
                      <tr>
                        <th>Date</th>
                        <th>{{ t('common.status') }}</th>
                        <th>{{ t('scheduledTasks.durationColumn') }}</th>
                        <th>{{ t('scheduledTasks.triggeredByColumn') }}</th>
                        <th class="text-end" />
                      </tr>
                    </thead>
                    <tbody role="rowgroup">
                      <tr
                        v-for="ex in executions"
                        :key="ex.id"
                        class="flex-row flex-wrap"
                        role="row"
                      >
                        <td
                          class="text-nowrap col-8 col-md-auto order-first"
                          role="cell"
                        >
                          {{ formatDate(ex.created_at) }}
                        </td>
                        <td
                          class="col-4 col-md-auto order-first text-end text-md-start"
                          role="cell"
                        >
                          <span :class="statusBadge(ex.status)">{{ commandStatusLabel(ex.status) }}</span>
                        </td>
                        <td
                          class="text-nowrap flex-fill"
                          role="cell"
                          :data-label="t('scheduledTasks.durationColumn')"
                        >
                          <span v-if="ex.ended_at && ex.started_at">{{ durationSec(ex.started_at, ex.ended_at) }}s</span>
                          <span
                            v-else
                            class="text-muted"
                          >—</span>
                        </td>
                        <td
                          class="flex-fill"
                          role="cell"
                          :data-label="t('scheduledTasks.triggeredByColumn')"
                        >
                          {{ ex.triggered_by || '—' }}
                        </td>
                        <td
                          class="text-md-end flex-fill"
                          role="cell"
                        >
                          <div class="btn-list justify-content-md-end flex-wrap flex-md-nowrap">
                            <button
                              type="button"
                              class="btn btn-icon btn-sm btn-ghost-secondary"
                              :title="t('scheduledTasks.viewLogsTooltip')"
                              :aria-label="t('scheduledTasks.viewLogsTooltip')"
                              @click="watchExecution(historyTask, ex)"
                            >
                              <IconList
                                :size="16"
                                class="icon icon-sm"
                              />
                            </button>
                          </div>
                        </td>
                      </tr>
                    </tbody>
                  </table>
                </div>
              </div>
            </div>
            <div class="modal-footer">
              <span class="text-muted small me-auto">{{ t('scheduledTasks.executionCountLabel', { count: executions.length }, executions.length) }}</span>
              <button
                type="button"
                class="btn btn-secondary"
                @click="historyTask = null"
              >
                {{ t('common.close') }}
              </button>
            </div>
          </div>
        </div>
      </div>
      <div class="modal-backdrop fade show" />
    </template>

    <CommandLogPanel
      :command="(liveCommand as any)"
      :show="showConsole"
      :title="t('scheduledTasks.executionLogsTitle')"
      :empty-text="t('scheduledTasks.noActiveConsoleTitle')"
      wrapper-class="mt-3 vh-100"
      @open="showConsole = true"
      @close="closeExecutionConsole"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconClock, IconList, IconPencil, IconPlayerPlay, IconTrash } from '@tabler/icons-vue'
import DataToolbar from '../components/common/DataToolbar.vue'
import SortableHeader from '../components/common/SortableHeader.vue'
import SortSelect from '../shared/ui/SortSelect.vue'
import PhoneListHeader from '../shared/ui/PhoneListHeader.vue'
import RowActions, { type RowAction } from '../shared/ui/RowActions.vue'
import { useMediaQuery } from '../composables/useMediaQuery'
import type { ScheduledTaskWithHost } from '../types/task'
import BulkActionBar from '../components/BulkActionBar.vue'
import EmptyState from '../components/EmptyState.vue'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import CronBuilder from '../components/CronBuilder.vue'
import DispatchStepEditor from '../components/DispatchStepEditor.vue'
import PageRefreshBar from '../components/PageRefreshBar.vue'
import CommandLogPanel from '../components/host/CommandLogPanel.vue'
import { availableScheduledTaskModules, scheduledTaskActions, scheduledTaskTargetConfig } from '../utils/scheduledTaskDispatch'
import { useGlobalScheduledTasks } from '../composables/useGlobalScheduledTasks'
import { useModalChrome } from '../composables/useModalChrome'
import { useUnsavedGuard } from '../composables/useUnsavedGuard'

const uid = useId()

const { t } = useI18n()

const {
  hostsStore,
  tasks,
  loading,
  error,
  autoRefresh,
  lastUpdatedAt,
  TASKS_REFRESH_SEC,
  runningId,
  filterText,
  filterHost,
  filterModule,
  filterStatus,
  sortKey,
  sortDir,
  selectedIds,
  bulkLoading,
  editTask,
  editForm,
  editManualOnly,
  editSaving,
  editError,
  historyTask,
  executions,
  historyLoading,
  historyError,
  liveCommand,
  showConsole,
  watchExecution,
  closeExecutionConsole,
  createModalOpen,
  createForm,
  createManualOnly,
  createSaving,
  createError,
  canManage,
  createNextRun,
  editNextRun,
  hostList,
  filteredTasks,
  allVisibleSelected,
  selectedTasks,
  toggleSelected,
  toggleSelectAll,
  clearSelection,
  toggleSort,
  openCreate,
  saveCreate,
  formatDate,
  statusBadge,
  commandStatusLabel,
  durationSec,
  isManualOnly,
  describeCron,
  openEdit,
  saveEdit,
  confirmDelete,
  openHistory,
  toggleTask,
  runNow,
  handleBulkEnable,
  handleBulkDisable,
  handleBulkDelete,
  handleBulkRun,
} = useGlobalScheduledTasks()

const sortOptions = computed(() => [
  { key: 'host_name' as const, label: t('scheduledTasks.hostColumn') },
  { key: 'name' as const, label: t('scheduledTasks.nameColumn') },
  { key: 'next_run_at' as const, label: t('common.dispatchSchedulingLabel') },
  { key: 'last_run_at' as const, label: t('scheduledTasks.lastResultColumn') },
])

const isPhone = useMediaQuery('(max-width: 767.98px)')
const selecting = ref(false)

function rowActions(task: ScheduledTaskWithHost): RowAction[] {
  const actions: RowAction[] = [
    { key: 'history', label: t('scheduledTasks.executionHistoryTooltip'), icon: IconClock, run: () => { void openHistory(task) } },
  ]
  if (!canManage.value) return actions
  return [
    ...actions,
    {
      key: 'run',
      label: t('scheduledTasks.runNowButton'),
      ariaLabel: t('scheduledTasks.runTaskNowAriaLabel'),
      icon: IconPlayerPlay,
      tone: 'success',
      disabled: runningId.value === task.id,
      loading: runningId.value === task.id,
      run: () => { void runNow(task) },
    },
    { key: 'edit', label: t('scheduledTasks.editButton'), icon: IconPencil, run: () => openEdit(task) },
    { key: 'delete', label: t('scheduledTasks.deleteButton'), icon: IconTrash, tone: 'danger', run: () => { void confirmDelete(task) } },
  ]
}

const createModalRef = ref<HTMLElement | null>(null)
const editModalRef = ref<HTMLElement | null>(null)
const historyModalRef = ref<HTMLElement | null>(null)
const createGuard = useUnsavedGuard(createModalRef, () => [createForm.value, createManualOnly.value])
const editGuard = useUnsavedGuard(editModalRef, () => [editForm.value, editManualOnly.value])

function requestCloseCreate(): void {
  void createGuard.guardedClose(() => { createModalOpen.value = false })
}

function requestCloseEdit(): void {
  void editGuard.guardedClose(() => { editTask.value = null })
}

useModalChrome(createModalRef, () => createModalOpen.value, { onClose: requestCloseCreate })
useModalChrome(editModalRef, () => !!editTask.value, { onClose: requestCloseEdit })
useModalChrome(historyModalRef, () => !!historyTask.value, { onClose: () => { historyTask.value = null } })

// The scheduled-task-specific module list/actions/target config live in
// utils/scheduledTaskDispatch.ts, shared with HostTasksTab.vue's per-host
// editor so both stay in sync (see that file's doc comment for why restic
// is scoped here rather than to the shared dispatchModules()). Narrowed to
// whichever modules the selected host's agent actually reports as active
// (collectors) — a host with e.g. collect_docker off shouldn't offer it.
const scheduledTaskModules = computed(() => {
  const host = hostsStore.hosts.find((h) => h.id === createForm.value.host_id)
  return availableScheduledTaskModules(host?.collectors)
})
const scheduledTaskActionsForModule = scheduledTaskActions

// Reset module/action back to something valid for the newly selected host
// when the current pick falls outside its available modules.
watch(() => createForm.value.host_id, () => {
  if (scheduledTaskModules.value.some((m) => m.value === createForm.value.module)) return
  const fallback = scheduledTaskModules.value[0]?.value || 'apt'
  createForm.value.module = fallback
  createForm.value.action = scheduledTaskActionsForModule(fallback)[0]?.value || ''
  createForm.value.target = ''
})
</script>
