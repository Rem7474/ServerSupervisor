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
        <div class="side-layout">
          <div class="side-main">
            <DataToolbar
              searchable
              :search="cmdSearch"
              :search-placeholder="t('account.cmdSearchPlaceholder')"
              @update:search="onSearchUpdate"
            >
              <template #right>
                <div class="d-flex flex-wrap gap-2 align-items-center">
                  <select
                    v-model="cmdStatusFilter"
                    class="form-select form-select-sm audit-filter-select"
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
                    class="form-select form-select-sm audit-filter-select"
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
                <table class="table table-vcenter card-table">
                  <thead>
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
                  <tbody>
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
                      :class="{ 'table-active': selectedCmd?.id === cmd.id }"
                    >
                      <td class="text-secondary small text-nowrap">
                        {{ formatDate(cmd.created_at) }}
                      </td>
                      <td>
                        <router-link
                          :to="`/hosts/${cmd.host_id}`"
                          class="text-decoration-none fw-semibold"
                        >
                          {{ cmd.host_name || cmd.host_id }}
                        </router-link>
                      </td>
                      <td>
                        <span :class="moduleClass(cmd.module)">{{ moduleLabel(cmd.module) }}</span>
                      </td>
                      <td>
                        <code class="small">{{ cmdLabel(cmd) }}</code>
                      </td>
                      <td class="text-secondary small">
                        {{ cmd.triggered_by || '—' }}
                      </td>
                      <td>
                        <span :class="statusClass(cmd.status)">{{ statusLabel(cmd.status) }}</span>
                      </td>
                      <td class="text-secondary small">
                        {{ formatDuration(cmd.started_at, cmd.ended_at) }}
                      </td>
                      <td class="text-end">
                        <button
                          type="button"
                          class="btn btn-icon btn-sm btn-ghost-secondary"
                          :disabled="!cmd.output && cmd.status === 'pending'"
                          :title="t('account.viewLogsTooltip')"
                          :aria-label="t('account.viewLogsTooltip')"
                          @click="openLogViewer(cmd)"
                        >
                          <IconList
                            :size="16"
                            class="icon icon-sm"
                          />
                        </button>
                        <button
                          v-if="(cmd.status === 'pending' || cmd.status === 'running') && can('commands.cancel', { hostId: cmd.host_id })"
                          type="button"
                          class="btn btn-icon btn-sm btn-ghost-danger cancel-cmd-btn ms-1"
                          :disabled="cancellingId === cmd.id"
                          :title="t('common.cancel')"
                          :aria-label="t('account.cancelCommandAriaLabel')"
                          @click="cancelCmd(cmd)"
                        >
                          <span
                            v-if="cancellingId === cmd.id"
                            class="spinner-border spinner-border-sm"
                          />
                          <IconX
                            v-else
                            :size="16"
                            class="icon icon-sm"
                          />
                        </button>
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
            wrapper-class="side-panel"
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
                class="form-select form-select-sm audit-filter-select"
              >
                <option
                  v-for="opt in journalCategoryFilterOptions"
                  :key="opt.value"
                  :value="opt.value"
                >
                  {{ opt.label }}
                </option>
              </select>
              <input
                v-model="journalFrom"
                type="date"
                class="form-control form-control-sm audit-filter-date"
                :aria-label="t('account.sinceFilterAriaLabel')"
              >
              <input
                v-model="journalTo"
                type="date"
                class="form-control form-control-sm audit-filter-date"
                :aria-label="t('account.untilFilterAriaLabel')"
              >
            </div>
          </div>
          <div class="table-responsive scroll-table">
            <table class="table table-vcenter card-table">
              <thead>
                <tr>
                  <th>{{ t('account.dateColumn') }}</th>
                  <th>{{ t('account.categoryColumn') }}</th>
                  <th>{{ t('account.actionColumn') }}</th>
                  <th>{{ t('common.user') }}</th>
                  <th>{{ t('account.hostColumnLabel') }}</th>
                  <th>{{ t('common.status') }}</th>
                </tr>
              </thead>
              <tbody>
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
                >
                  <td class="text-secondary small text-nowrap">
                    {{ formatDate(log.created_at) }}
                  </td>
                  <td>
                    <span class="badge bg-secondary-lt text-secondary">{{ log.category }}</span>
                  </td>
                  <td>
                    <code class="small">{{ log.action }}</code>
                  </td>
                  <td class="text-secondary small">
                    {{ log.username || '—' }}
                  </td>
                  <td>
                    <router-link
                      v-if="log.host_id"
                      :to="`/hosts/${log.host_id}`"
                      class="text-decoration-none"
                    >
                      {{ log.host_name || log.host_id }}
                    </router-link>
                    <span v-else>—</span>
                  </td>
                  <td>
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
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconDownload, IconList, IconX } from '@tabler/icons-vue'
import { useDateFormatter } from '../composables/useDateFormatter'
import { useAuditLogs } from '../composables/useAuditLogs'
import EntityTabShell, { type EntityTab } from '../components/EntityTabShell.vue'
import PaginationNav from '../components/PaginationNav.vue'
import CommandLogPanel from '../components/host/CommandLogPanel.vue'
import EmptyState from '../components/EmptyState.vue'
import DataToolbar from '../components/common/DataToolbar.vue'
import SortableHeader from '../components/common/SortableHeader.vue'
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

<style scoped>
/* Cancelling sits under the log button once the cell wraps: keep them apart. */
@media (max-width: 991.98px) {
  .cancel-cmd-btn {
    margin-top: 0.75rem;
  }
}
.audit-filter-select,
.audit-filter-date {
  width: auto;
  min-width: 150px;
}
</style>
