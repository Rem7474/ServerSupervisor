<template>
  <div>
    <div class="page-header d-flex flex-column flex-md-row align-items-md-center justify-content-between gap-3 mb-4">
      <div>
        <div class="page-pretitle">
          <router-link
            to="/"
            class="text-decoration-none"
          >
            {{ t('account.dashboardBreadcrumb') }}
          </router-link>
          <span class="text-muted mx-1">/</span>
          <span>{{ t('account.auditPageTitle') }}</span>
        </div>
        <h1 class="page-title">
          {{ t('account.auditPageTitle') }}
        </h1>
        <div class="text-secondary">
          {{ t('account.auditPageSubtitle') }}
        </div>
      </div>
    </div>

    <!-- Tab navigation -->
    <EntityTabShell
      :model-value="activeTab"
      :tabs="auditTabs"
      nav-margin-class="mb-4"
      @update:model-value="onAuditTabChange"
    >
      <!-- ── Commandes tab ────────────────────────────────────────────────────── -->
      <template #commands>
        <div class="d-flex flex-column flex-lg-row align-items-lg-start gap-3">
          <div class="flex-lg-fill min-w-0">
            <DataToolbar
              searchable
              :search="cmdSearch"
              :search-placeholder="t('account.cmdSearchPlaceholder')"
              :active-filters="[cmdStatusFilter, cmdModuleFilter].filter(Boolean).length"
              @update:search="onSearchUpdate"
            >
              <template #phone>
                <SortSelect
                  v-model:sort-key="cmdSortBy"
                  class="d-md-none btn-sm"
                  icon-only
                  :direction="cmdDirection"
                  :options="sortOptions"
                  @update:direction="cmdSortDir = $event"
                />
              </template>
              <template #right>
                <div class="d-flex flex-wrap gap-2 align-items-center">
                  <select
                    v-model="cmdStatusFilter"
                    class="form-select form-select-sm w-auto"
                    @change="onFilterChange"
                  >
                    <option value="">
                      {{ t('account.allStatesOption') }}
                    </option>
                    <option value="pending">
                      {{ t('common.statePending') }}
                    </option>
                    <option value="running">
                      {{ t('common.stateRunning') }}
                    </option>
                    <option value="completed">
                      {{ t('common.stateCompleted') }}
                    </option>
                    <option value="failed">
                      {{ t('common.stateFailed') }}
                    </option>
                  </select>
                  <select
                    v-model="cmdModuleFilter"
                    class="form-select form-select-sm w-auto"
                    @change="onFilterChange"
                  >
                    <option value="">
                      {{ t('account.allModulesOption') }}
                    </option>
                    <option
                      v-for="opt in moduleFilterOptions"
                      :key="opt.value"
                      :value="opt.value"
                    >
                      {{ opt.label }}
                    </option>
                  </select>
                </div>
              </template>
            </DataToolbar>

            <div class="card">
              <div class="table-responsive scroll-table">
                <table
                  class="table table-vcenter card-table table-mobile-md"
                  role="table"
                >
                  <thead class="sticky-md-top">
                    <tr>
                      <th>
                        <SortableHeader
                          :label="t('account.dateColumn')"
                          :active="cmdSortBy === 'created_at'"
                          :direction="cmdSortDir"
                          @toggle="toggleCmdSort('created_at')"
                        />
                      </th>
                      <th>
                        <SortableHeader
                          :label="t('account.hostColumnLabel')"
                          :active="cmdSortBy === 'host_name'"
                          :direction="cmdSortDir"
                          @toggle="toggleCmdSort('host_name')"
                        />
                      </th>
                      <th>
                        <SortableHeader
                          :label="t('account.typeColumn')"
                          :active="cmdSortBy === 'module'"
                          :direction="cmdSortDir"
                          @toggle="toggleCmdSort('module')"
                        />
                      </th>
                      <th>
                        <SortableHeader
                          :label="t('account.commandColumn')"
                          :active="cmdSortBy === 'command'"
                          :direction="cmdSortDir"
                          @toggle="toggleCmdSort('command')"
                        />
                      </th>
                      <th>
                        <SortableHeader
                          :label="t('common.user')"
                          :active="cmdSortBy === 'triggered_by'"
                          :direction="cmdSortDir"
                          @toggle="toggleCmdSort('triggered_by')"
                        />
                      </th>
                      <th>
                        <SortableHeader
                          :label="t('common.status')"
                          :active="cmdSortBy === 'status'"
                          :direction="cmdSortDir"
                          @toggle="toggleCmdSort('status')"
                        />
                      </th>
                      <th>{{ t('account.durationColumn') }}</th>
                      <th />
                    </tr>
                  </thead>
                  <tbody role="rowgroup">
                    <tr v-if="cmdsLoading && !sortedCmds.length">
                      <td
                        colspan="8"
                        class="py-2"
                      >
                        <LoadingSkeleton
                          variant="table"
                          :lines="5"
                        />
                      </td>
                    </tr>
                    <tr v-else-if="!sortedCmds.length">
                      <td colspan="8">
                        <EmptyState :title="t('account.noCommandsRecordedTitle')" />
                      </td>
                    </tr>
                    <tr
                      v-for="cmd in sortedCmds"
                      :key="cmd.id"
                      class="flex-row"
                      :class="{ 'table-active': selectedCmd?.id === cmd.id }"
                      role="row"
                    >
                      <td
                        class="text-secondary small text-nowrap d-none d-md-table-cell"
                        role="cell"
                      >
                        {{ formatDate(cmd.created_at) }}
                      </td>
                      <td
                        class="flex-fill overflow-hidden"
                        role="cell"
                      >
                        <div class="d-flex align-items-start gap-2">
                          <router-link
                            :to="`/hosts/${cmd.host_id}`"
                            class="text-decoration-none fw-semibold me-auto"
                            :class="{ 'text-break': isPhone }"
                          >
                            {{ cmd.host_name || cmd.host_id }}
                          </router-link>
                          <span
                            v-if="isPhone"
                            class="flex-shrink-0"
                            :class="statusClass(cmd.status)"
                          >{{ statusLabel(cmd.status) }}</span>
                        </div>
                        <template v-if="isPhone">
                          <div class="small text-secondary text-truncate">
                            {{ formatDate(cmd.created_at) }} · {{ cmd.triggered_by || '—' }}
                          </div>
                          <div class="text-break mt-1">
                            <span
                              class="me-1"
                              :class="moduleClass(cmd.module)"
                            >{{ moduleLabel(cmd.module) }}</span>
                            <code class="small">{{ cmdLabel(cmd) }}</code>
                          </div>
                        </template>
                      </td>
                      <td
                        class="d-none d-md-table-cell"
                        role="cell"
                      >
                        <span :class="moduleClass(cmd.module)">{{ moduleLabel(cmd.module) }}</span>
                      </td>
                      <td
                        class="d-none d-md-table-cell"
                        data-test="command-label"
                        role="cell"
                      >
                        <code class="small">{{ cmdLabel(cmd) }}</code>
                      </td>
                      <td
                        class="text-secondary small d-none d-md-table-cell"
                        role="cell"
                      >
                        {{ cmd.triggered_by || '—' }}
                      </td>
                      <td
                        class="d-none d-md-table-cell"
                        role="cell"
                      >
                        <span :class="statusClass(cmd.status)">{{ statusLabel(cmd.status) }}</span>
                      </td>
                      <td
                        class="text-secondary small d-none d-md-table-cell"
                        role="cell"
                      >
                        {{ formatDuration(cmd.started_at, cmd.ended_at) }}
                      </td>
                      <td
                        class="text-md-end"
                        role="cell"
                      >
                        <RowActions
                          :actions="cmdActions(cmd)"
                          :name="cmd.host_name || cmd.host_id"
                        />
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
              <div class="card-footer d-flex align-items-center justify-content-between">
                <div class="text-secondary small">
                  {{ t('account.cmdsCountLabel', { count: cmdsTotal, page: cmdsPage, total: totalCmdsPages }, cmdsTotal) }}
                </div>
                <PaginationNav
                  :current-page="cmdsPage"
                  :total-pages="totalCmdsPages"
                  @select="selectCmdsPage"
                />
              </div>
            </div>
          </div>

          <CommandLogPanel
            :command="selectedCmd"
            :show="showLogViewer"
            wrapper-class="col-12 col-lg-6 col-xl-5 sticky-lg-top vh-100"
            :title="t('common.commandLogTitle')"
            :empty-text="t('common.commandLogEmptyText')"
            @close="closeLogViewer"
            @open="showLogViewer = true"
          />
        </div>
      </template>

      <!-- ── Connexions tab (admin only) ────────────────────────────────────── -->
      <template #logins>
        <AuditSecurityPanel
          :security="security"
          :period="securityPeriod"
          :period-label="securityPeriodLabel"
          :period-options="secPeriodOptions"
          :unblocking-ip="unblockingIP"
          @set-period="setSecurityPeriod"
          @unblock="unblockIP"
        />

        <!-- All login events -->
        <div class="card">
          <div class="card-header">
            <h3 class="card-title">
              {{ t('account.allConnectionsTitle') }}
            </h3>
          </div>
          <ConnectionsTable
            :events="connexions"
            :loading="connexionsLoading"
            show-username
          />
          <div class="card-footer d-flex align-items-center justify-content-between">
            <div class="text-secondary small">
              {{ t('account.pageOfTotalLabel', { page: connexionsPage, total: totalConnexionsPages }) }}
            </div>
            <PaginationNav
              :current-page="connexionsPage"
              :total-pages="totalConnexionsPages"
              @select="selectConnexionsPage"
            />
          </div>
        </div>
      </template>

      <!-- ── Journal tab (raw audit_logs, admin only) ───────────────────────── -->
      <template #audit-log>
        <div class="card">
          <div class="card-header d-flex flex-wrap align-items-center justify-content-between gap-2">
            <h3 class="card-title mb-0">
              {{ t('account.auditJournalTitle') }}
            </h3>
            <button
              type="button"
              class="btn btn-sm"
              :disabled="journalExporting"
              @click="exportJournal"
            >
              <span
                v-if="journalExporting"
                class="spinner-border spinner-border-sm me-1"
              />
              <IconDownload
                v-else
                :size="14"
                class="icon me-1"
              />
              {{ t('account.exportCsvButton') }}
            </button>
          </div>
          <div class="card-body border-bottom py-2">
            <div class="d-flex flex-wrap gap-2 align-items-center">
              <select
                v-model="journalCategoryFilter"
                class="form-select form-select-sm w-auto"
              >
                <option
                  v-for="opt in journalCategoryFilterOptions"
                  :key="opt.value"
                  :value="opt.value"
                >
                  {{ opt.label }}
                </option>
              </select>
              <label class="d-flex align-items-center gap-1 mb-0">
                <span class="small text-secondary">{{ t('account.sinceFilterLabel') }}</span>
                <input
                  v-model="journalFrom"
                  type="date"
                  class="form-control form-control-sm w-auto"
                >
              </label>
              <label class="d-flex align-items-center gap-1 mb-0">
                <span class="small text-secondary">{{ t('account.untilFilterLabel') }}</span>
                <input
                  v-model="journalTo"
                  type="date"
                  class="form-control form-control-sm w-auto"
                >
              </label>
            </div>
          </div>
          <div class="table-responsive scroll-table">
            <table
              class="table table-hover table-vcenter card-table table-mobile-md"
              role="table"
            >
              <thead class="sticky-md-top">
                <tr>
                  <th>{{ t('account.dateColumn') }}</th>
                  <th>{{ t('account.categoryColumn') }}</th>
                  <th>{{ t('account.actionColumn') }}</th>
                  <th>{{ t('common.user') }}</th>
                  <th>{{ t('account.hostColumnLabel') }}</th>
                  <th>{{ t('common.status') }}</th>
                </tr>
              </thead>
              <tbody role="rowgroup">
                <tr v-if="journalLoading && !journalLogs.length">
                  <td
                    colspan="6"
                    class="py-2"
                  >
                    <LoadingSkeleton
                      variant="table"
                      :lines="5"
                    />
                  </td>
                </tr>
                <tr v-else-if="!journalLogs.length">
                  <td colspan="6">
                    <EmptyState :title="t('account.noJournalEntriesTitle')" />
                  </td>
                </tr>
                <tr
                  v-for="log in journalLogs"
                  :key="log.id"
                  class="cursor-pointer flex-row"
                  role="button"
                  tabindex="0"
                  @click="detailLog = log"
                  @keydown.enter.self="detailLog = log"
                  @keydown.space.self.prevent="detailLog = log"
                >
                  <td
                    class="text-secondary small text-nowrap d-none d-md-table-cell"
                    role="cell"
                  >
                    {{ formatDate(log.created_at) }}
                  </td>
                  <td
                    class="d-none d-md-table-cell"
                    role="cell"
                  >
                    <span class="badge bg-secondary-lt text-secondary">{{ categoryLabel(log.category) }}</span>
                  </td>
                  <td
                    class="flex-fill overflow-hidden"
                    data-test="log-action"
                    role="cell"
                  >
                    <div class="d-flex align-items-start gap-2">
                      <span
                        class="me-auto"
                        :class="{ 'text-break': isPhone }"
                      >{{ auditActionLabel(log.action) }}</span>
                      <span
                        v-if="isPhone"
                        class="flex-shrink-0"
                        :class="statusClass(log.status)"
                      >{{ statusLabel(log.status) }}</span>
                    </div>
                    <template v-if="isPhone">
                      <div class="small text-secondary text-truncate">
                        {{ formatDate(log.created_at) }} · {{ log.username || '—' }}<template v-if="log.host_id">
                          ·
                          <router-link
                            :to="`/hosts/${log.host_id}`"
                            class="text-reset"
                            @click.stop
                          >
                            {{ log.host_name || log.host_id }}
                          </router-link>
                        </template>
                      </div>
                      <div class="mt-1">
                        <span class="badge bg-secondary-lt text-secondary">{{ categoryLabel(log.category) }}</span>
                      </div>
                    </template>
                  </td>
                  <td
                    class="text-secondary small d-none d-md-table-cell"
                    role="cell"
                  >
                    {{ log.username || '—' }}
                  </td>
                  <td
                    class="d-none d-md-table-cell"
                    role="cell"
                  >
                    <router-link
                      v-if="log.host_id"
                      :to="`/hosts/${log.host_id}`"
                      class="text-decoration-none"
                      @click.stop
                    >
                      {{ log.host_name || log.host_id }}
                    </router-link>
                    <span v-else>—</span>
                  </td>
                  <td
                    class="d-none d-md-table-cell"
                    role="cell"
                  >
                    <span :class="statusClass(log.status)">{{ statusLabel(log.status) }}</span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <div class="card-footer d-flex align-items-center justify-content-between">
            <div class="text-secondary small">
              {{ t('account.journalPageLabel', { page: journalPage }) }}
            </div>
            <div class="d-flex gap-2">
              <button
                type="button"
                class="btn btn-sm"
                :disabled="journalPage <= 1"
                @click="selectJournalPage(journalPage - 1)"
              >
                {{ t('account.previousButton') }}
              </button>
              <button
                type="button"
                class="btn btn-sm"
                :disabled="!journalHasMore"
                @click="selectJournalPage(journalPage + 1)"
              >
                {{ t('account.nextButton') }}
              </button>
            </div>
          </div>
        </div>
      </template>
    </EntityTabShell>

    <AuditLogDetailModal
      :log="detailLog"
      :category-label="detailLog ? categoryLabel(detailLog.category) : ''"
      :status-class="statusClass(detailLog?.status)"
      :status-label="detailLog ? statusLabel(detailLog.status) : ''"
      @close="detailLog = null"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconDownload, IconList, IconX } from '@tabler/icons-vue'
import { useDateFormatter } from '../composables/useDateFormatter'
import { useAuditLogs } from '../composables/useAuditLogs'
import { auditActionLabel } from '../utils/auditActions'
import EntityTabShell, { type EntityTab } from '../components/EntityTabShell.vue'
import PaginationNav from '../components/PaginationNav.vue'
import CommandLogPanel from '../components/host/CommandLogPanel.vue'
import EmptyState from '../components/EmptyState.vue'
import DataToolbar from '../components/common/DataToolbar.vue'
import SortableHeader from '../components/common/SortableHeader.vue'
import SortSelect from '../shared/ui/SortSelect.vue'
import RowActions, { type RowAction } from '../shared/ui/RowActions.vue'
import { useMediaQuery } from '../composables/useMediaQuery'
import AuditLogDetailModal from '../components/security/AuditLogDetailModal.vue'
import { AuditCategorySecurity, type AuditLog } from '../types/generated'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import AuditSecurityPanel from '../components/security/AuditSecurityPanel.vue'
import ConnectionsTable from '../components/common/ConnectionsTable.vue'
import { can } from '../shared/auth'

const { t } = useI18n()
const { formatLocaleDateTime: formatDate } = useDateFormatter()

const {
  canViewCommands,
  activeTab,
  switchToCommandes,
  switchToConnexions,
  switchToJournal,
  journalLogs,
  journalPage,
  journalLoading,
  journalExporting,
  journalHasMore,
  journalCategoryFilter,
  journalFrom,
  journalTo,
  selectJournalPage,
  exportJournal,
  cmdsPage,
  cmdsTotal,
  cmdsLoading,
  totalCmdsPages,
  cmdSearch,
  cmdStatusFilter,
  cmdModuleFilter,
  cmdSortBy,
  cmdSortDir,
  sortedCmds,
  toggleCmdSort,
  onSearchUpdate,
  onFilterChange,
  selectedCmd,
  showLogViewer,
  openLogViewer,
  closeLogViewer,
  cancellingId,
  cancelCmd,
  selectCmdsPage,
  connexions,
  connexionsPage,
  connexionsLoading,
  totalConnexionsPages,
  selectConnexionsPage,
  security,
  secPeriodOptions,
  securityPeriod,
  securityPeriodLabel,
  setSecurityPeriod,
  unblockingIP,
  unblockIP,
  moduleLabel,
  moduleClass,
  moduleFilterOptions,
  journalCategoryFilterOptions,
  statusLabel,
  cmdLabel,
  formatDuration,
  statusClass,
} = useAuditLogs()

const cmdDirection = computed(() => (cmdSortDir.value === 'asc' ? 'asc' : 'desc'))

const sortOptions = computed(() => [
  { key: 'created_at', label: t('account.dateColumn') },
  { key: 'host_name', label: t('account.hostColumnLabel') },
  { key: 'module', label: t('account.typeColumn') },
  { key: 'command', label: t('account.commandColumn') },
  { key: 'triggered_by', label: t('common.user') },
  { key: 'status', label: t('common.status') },
])

const detailLog = ref<AuditLog | null>(null)
const isPhone = useMediaQuery('(max-width: 767.98px)')

function cmdActions(cmd: (typeof sortedCmds.value)[number]): RowAction[] {
  const actions: RowAction[] = [{
    key: 'logs',
    label: t('account.viewLogsTooltip'),
    icon: IconList,
    disabled: !cmd.output && cmd.status === 'pending',
    run: () => openLogViewer(cmd),
  }]
  if ((cmd.status === 'pending' || cmd.status === 'running') && can('commands.cancel', { hostId: cmd.host_id })) {
    actions.push({
      key: 'cancel',
      label: t('common.cancel'),
      ariaLabel: t('account.cancelCommandAriaLabel'),
      icon: IconX,
      tone: 'danger',
      disabled: cancellingId.value === cmd.id,
      loading: cancellingId.value === cmd.id,
      run: () => { void cancelCmd(cmd) },
    })
  }
  return actions
}

function categoryLabel(category: string): string {
  if (category === AuditCategorySecurity) return t('account.securityCategory')
  return journalCategoryFilterOptions.value.find((o) => o.value === category)?.label ?? category
}

const auditTabs = computed<EntityTab[]>(() => {
  const tabs: EntityTab[] = []
  if (canViewCommands.value) {
    tabs.push({ key: 'commands', label: t('account.commandsTab') })
  }
  if (can('audit.read')) {
    tabs.push(
      { key: 'logins', label: t('account.connectionsTab') },
      { key: 'audit-log', label: t('account.journalTab') },
    )
  }
  return tabs
})

function onAuditTabChange(key: string): void {
  if (key === 'commands') void switchToCommandes()
  else if (key === 'logins') void switchToConnexions()
  else if (key === 'audit-log') void switchToJournal()
}
</script>
