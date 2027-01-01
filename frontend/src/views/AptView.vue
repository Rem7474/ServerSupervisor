<template>
  <div>
    <PageHeader
      class="mb-3"
      :title="t('apt.pageTitle')"
      :crumbs="[{ label: t('nav.sections.control.items.dashboard'), to: '/' }, { label: 'APT' }]"
      :subtitle="t('apt.pageDescription')"
    >
      <template #actions>
        <router-link
          v-if="can('commands.read')"
          to="/audit?module=apt"
          class="btn btn-sm flex-shrink-0"
          :aria-label="t('apt.commandHistory')"
        >
          <IconList
            :size="16"
            class="icon icon-sm me-0 me-md-1"
          />
          <span class="d-none d-md-inline">{{ t('apt.commandHistory') }}</span>
        </router-link>
      </template>
    </PageHeader>

    <WsStatusBar
      :status="wsStatus"
      :error="wsError"
      :retry-count="retryCount"
      :data-stale-alert="dataStaleAlert"
      @reconnect="reconnect"
      @dismiss-stale-alert="dataStaleAlert = false"
    />

    <div class="row row-cards mb-3">
      <div class="col-6 col-lg-3">
        <div class="card card-sm h-100">
          <div class="card-body px-2 px-sm-3 d-flex d-lg-block align-items-center justify-content-between gap-2">
            <div class="subheader">
              {{ t('apt.kpiPendingPackages') }}
            </div>
            <div
              class="h1 mt-lg-2 mb-0"
              :class="fleetSummary.pendingPackages > 0 ? 'text-primary' : ''"
            >
              {{ fleetSummary.pendingPackages }}
            </div>
          </div>
        </div>
      </div>
      <div class="col-6 col-lg-3">
        <div class="card card-sm h-100">
          <div class="card-body px-2 px-sm-3 d-flex d-lg-block align-items-center justify-content-between gap-2">
            <div class="subheader">
              {{ t('apt.kpiSecurityUpdates') }}
            </div>
            <div
              class="h1 mt-lg-2 mb-0"
              :class="fleetSummary.securityUpdates > 0 ? 'text-warning' : ''"
            >
              {{ fleetSummary.securityUpdates }}
            </div>
          </div>
        </div>
      </div>
      <div class="col-6 col-lg-3">
        <div class="card card-sm h-100">
          <div class="card-body px-2 px-sm-3 d-flex d-lg-block align-items-center justify-content-between gap-2">
            <div class="subheader">
              {{ t('apt.kpiCriticalCves') }}
            </div>
            <div
              class="h1 mt-lg-2 mb-0"
              :class="fleetSummary.criticalCves > 0 ? 'text-danger' : ''"
            >
              {{ fleetSummary.criticalCves }}
            </div>
          </div>
        </div>
      </div>
      <div class="col-6 col-lg-3">
        <div class="card card-sm h-100">
          <div class="card-body px-2 px-sm-3 d-flex d-lg-block align-items-center justify-content-between gap-2">
            <div class="subheader">
              {{ t('apt.kpiRebootRequired') }}
            </div>
            <div
              class="h1 mt-lg-2 mb-0"
              :class="fleetSummary.rebootRequired > 0 ? 'text-warning' : ''"
            >
              {{ fleetSummary.rebootRequired }}
            </div>
          </div>
        </div>
      </div>
    </div>

    <AptToolbar
      v-model:search="hostSearch"
      v-model:quick-filter="hostQuickFilter"
      v-model:sort-key="hostSortKey"
      v-model:sort-dir="hostSortDir"
      v-model:all-selected="selectAll"
      :filter-options="hostFilterOptions"
      :can-run-apt="canRunApt"
      :selected-count="selectedHosts.length"
      :bulk-loading="aptBulkLoading"
      :filtered-count="filteredHosts.length"
      :outdated-count="outdatedSelectedHosts.length"
      :agent-update-loading="bulkAgentUpdateLoading"
      @bulk-cmd="bulkAptCmd"
      @agent-update-cmd="bulkAgentUpdate"
      @clear-selection="selectedHosts = []"
    />

    <div
      v-if="filteredHosts.length"
      class="d-md-none"
    >
      <PhoneListHeader
        v-model:selecting="selecting"
        class="border-bottom-0"
        :label="t('apt.hostCount', { count: filteredHosts.length }, filteredHosts.length)"
        :selectable="canRunApt"
        :all-selected="selectAll"
        @toggle-all="(checked) => { selectAll = checked }"
        @clear="selectedHosts = []"
      />
    </div>

    <div
      v-if="bulkRun"
      ref="bulkRunCard"
      class="card mb-3 d-lg-none bulk-run"
      data-test="bulk-run"
    >
      <div class="card-header d-flex align-items-center justify-content-between">
        <h3 class="card-title">
          {{ t('apt.bulkRunTitle', { command: bulkRun.command }) }}
        </h3>
        <button
          type="button"
          class="btn-close"
          :aria-label="t('common.close')"
          @click="bulkRun = null"
        />
      </div>
      <div class="list-group list-group-flush">
        <button
          v-for="run in bulkRun.launched"
          :key="run.commandId"
          type="button"
          class="list-group-item list-group-item-action d-flex align-items-center justify-content-between gap-2"
          @click="watchBulkRun(run.hostId, run.commandId)"
        >
          <span class="text-truncate">{{ run.hostName }}</span>
          <span class="text-primary small flex-shrink-0">{{ t('apt.bulkRunOutput') }}</span>
        </button>
      </div>
    </div>

    <div class="d-flex flex-column flex-lg-row align-items-lg-start gap-3">
      <div class="flex-lg-fill min-w-0">
        <div class="row row-cards">
          <template v-if="wsStatus === 'connecting' && hosts.length === 0">
            <div
              v-for="n in 3"
              :key="`sk-${n}`"
              class="col-12"
            >
              <LoadingSkeleton
                variant="card"
                :lines="4"
              />
            </div>
          </template>
          <div
            v-else-if="filteredHosts.length === 0"
            class="col-12"
          >
            <div class="card">
              <div class="card-body">
                <EmptyState :title="t('apt.noHostsMatchFilters')" />
              </div>
            </div>
          </div>

          <div
            v-for="host in pagedHosts"
            :key="host.id"
            class="col-12"
          >
            <AptHostCard
              :host="host"
              :apt-status="aptStatuses[host.id]"
              :history="aptHistories[host.id]"
              :expanded="!!hostExpanded[host.id]"
              :selected="selectedHosts.includes(host.id)"
              :selecting="selecting"
              :can-run-apt="canRunApt"
              :cmd-loading="hostCmdLoading[host.id]"
              :enriching="!!enrichingHosts[host.id]"
              :uu-status="uuStatuses[host.id]"
              :agent-outdated="isAgentOutdated(host)"
              :latest-agent-version="latestAgentVersion"
              @update:selected="val => toggleSelected(host.id, val)"
              @update:expanded="val => hostExpanded[host.id] = val"
              @run-cmd="cmd => runAptCmdForHost(host, cmd)"
              @schedule="openScheduleModal(host)"
              @watch-command="cmd => watchCommand(cmd, host)"
            />
          </div>
        </div>
        <ListFooter
          v-bind="hostsFooter"
          class="border-0 bg-transparent px-0"
          @select="setHostsPage"
          @more="moreHosts"
        />
      </div>

      <CommandLogPanel
        :command="liveCommand"
        :show="showConsole"
        :title="t('apt.consoleLive')"
        :empty-text="t('apt.noActiveConsole')"
        wrapper-class="col-12 col-lg-6 col-xl-5 sticky-lg-top vh-100"
        @open="showConsole = true"
        @close="closeLiveConsole"
      />
    </div>

    <AptScheduleModal
      :host="scheduleHost"
      @close="scheduleHost = null"
      @created="onScheduleCreated"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref, unref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconList } from '@tabler/icons-vue'
import PageHeader from '../shared/ui/PageHeader.vue'
import CommandLogPanel from '../components/host/CommandLogPanel.vue'
import WsStatusBar from '../components/WsStatusBar.vue'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import EmptyState from '../components/EmptyState.vue'
import AptToolbar from '../components/apt/AptToolbar.vue'
import PhoneListHeader from '../shared/ui/PhoneListHeader.vue'
import ListFooter from '../shared/ui/ListFooter.vue'
import AptHostCard from '../components/apt/AptHostCard.vue'
import AptScheduleModal from '../components/apt/AptScheduleModal.vue'
import { useApt } from '../composables/useApt'
import { addToast } from '../composables/useGlobalToast'
import { can } from '../shared/auth'
import { countCves, normalizeCveSeverity } from '../utils/cveSeverity'

const { t } = useI18n()

const {
  hosts,
  selectedHosts,
  hostExpanded,
  aptStatuses,
  aptHistories,
  uuStatuses,
  latestAgentVersion,
  hostCmdLoading,
  bulkRun,
  watchBulkRun,
  enrichingHosts,
  canRunApt,
  selectAll,
  toggleSelected,
  scheduleHost,
  openScheduleModal,
  showConsole,
  liveCommand,
  aptBulkLoading,
  hostSearch,
  hostQuickFilter,
  hostSortKey,
  hostSortDir,
  hostFilterOptions,
  filteredHosts,
  pagedHosts,
  hostsFooter,
  setHostsPage,
  moreHosts,
  isAgentOutdated,
  outdatedSelectedHosts,
  bulkAgentUpdateLoading,
  watchCommand,
  closeLiveConsole,
  runAptCmdForHost,
  bulkAptCmd,
  bulkAgentUpdate,
  wsStatus,
  wsError,
  retryCount,
  dataStaleAlert,
  reconnect,
} = useApt()

const fleetSummary = computed(() => {
  const statuses = unref(aptStatuses) || {}
  const uu = unref(uuStatuses) || {}
  let pendingPackages = 0
  let securityUpdates = 0
  let criticalCves = 0
  let rebootRequired = 0
  for (const host of hosts.value) {
    const st = statuses[host.id]
    if (st) {
      pendingPackages += st.pending_packages || 0
      securityUpdates += st.security_updates || 0
      criticalCves += countCves(st.cve_list?.filter((cve) => normalizeCveSeverity(cve.severity) === 'CRITICAL'))
    }
    if (uu[host.id]?.reboot_required) {
      rebootRequired += 1
    }
  }
  return { pendingPackages, securityUpdates, criticalCves, rebootRequired }
})

const selecting = ref(false)

// Sent from the bar far down the list: bring the outputs to the reader.
const bulkRunCard = ref<HTMLElement | null>(null)
watch(bulkRun, () => bulkRunCard.value?.scrollIntoView?.({ block: 'nearest' }), { flush: 'post' })

function onScheduleCreated(): void {
  addToast(t('apt.scheduledTaskCreated'), 'success')
}
</script>
