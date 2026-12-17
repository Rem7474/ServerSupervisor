<template>
  <div class="host-detail-page">
    <HostDetailHeader
      :host="host"
      :is-admin="auth.isAdmin"
      :can-update-agent="canUpdateAgent"
      :agent-update-loading="agentUpdateLoading"
      :is-agent-up-to-date="isAgentUpToDate"
      :has-guest-console="hasGuestConsole"
      :has-vnc-console="hasVncConsole"
      :console-active="hasVncConsole ? showVncConsole : showLxcConsole"
      @edit="isEditing = true"
      @update-agent="sendAgentUpdate"
      @delete="deleteHost"
      @open-console="handleOpenConsole"
    />

    <WsStatusBar
      :status="wsStatus"
      :error="wsError"
      :retry-count="retryCount"
      @reconnect="reconnect"
    />

    <HostDiagnosticsBanner
      :diagnostics="hostDiagnostics"
      :last-seen="host?.last_seen"
      :host-status="host?.status"
    />

    <LoadingSkeleton
      v-if="!host"
      :lines="6"
      variant="card"
      class="mb-3"
    />

    <HostProxmoxLinkPanel
      v-model:show-link-form="showLinkForm"
      v-model:selected-candidate="selectedCandidate"
      :proxmox-link="proxmoxLink"
      :link-saving="linkSaving"
      :show-link-button="showLinkButton"
      :link-candidates="linkCandidates"
      :link-candidates-loading="linkCandidatesLoading"
      :format-bytes-link="formatBytesLink"
      @confirm="confirmLink"
      @ignore="ignoreLink"
      @change-metrics-source="changeMetricsSource"
      @delete="deleteLink"
      @open-form="openLinkForm"
      @create-link="createManualLink"
    />

    <div class="side-layout">
      <div class="side-main">
        <HostEditForm
          v-if="isEditing"
          :host-id="hostId"
          :host="host"
          @close="isEditing = false"
          @updated="host = ($event as any)"
        />

        <EntityTabShell
          :model-value="topTab"
          :tabs="hostTabs"
          nav-class="host-detail-tabs"
          @update:model-value="selectTopTab"
        >
          <template #overview>
            <HostOverviewTab
              :apt-status="aptStatus"
              :docker-running-count="dockerRunningCount"
              :containers-count="containers.length"
              :tasks-count="tasksCount"
              :commands-count="cmdHistory.length"
              :incidents="hostActiveIncidents"
              :incidents-loading="incidentsLoading"
              :alerts-link="hostAlertsLink"
              :effective-metrics="effectiveMetrics"
              :disk-metrics="(diskMetrics as DiskMetric[] | null)"
              @go-tab="navigateToTab"
              @go-commands="goToTimelineCommands"
            />
          </template>

          <template #metrics>
            <HostMetricsTab
              :host-id="hostId"
              :host="host"
              :effective-metrics="effectiveMetrics"
              :effective-metrics-source="effectiveMetricsSource"
              :proxmox-link="proxmoxLink"
              :metrics-updated-at="metricsUpdatedAt"
              :disk-metrics="(diskMetrics as DiskMetric[] | null)"
              :disk-health="(diskHealth as DiskHealth[] | null)"
              :has-local-smart="hasLocalSmart"
              :is-proxmox-linked="isProxmoxLinked"
            />
          </template>

          <template #services>
            <ul
              class="nav nav-pills mb-3"
              role="tablist"
              :aria-label="t('host.servicesTabLabel')"
            >
              <li
                class="nav-item"
                role="presentation"
              >
                <button
                  type="button"
                  role="tab"
                  class="nav-link"
                  :class="{ active: servicesSubTab === 'docker' }"
                  :aria-selected="servicesSubTab === 'docker'"
                  @click="selectSubTab('services', 'docker')"
                >
                  Docker
                  <span
                    v-if="containers.length"
                    class="badge bg-secondary-lt text-secondary ms-1"
                  >{{ containers.length }}</span>
                </button>
              </li>
              <li
                v-if="canRunApt"
                class="nav-item"
                role="presentation"
              >
                <button
                  type="button"
                  role="tab"
                  class="nav-link"
                  :class="{ active: servicesSubTab === 'systeme' }"
                  :aria-selected="servicesSubTab === 'systeme'"
                  @click="selectSubTab('services', 'systeme')"
                >
                  {{ t('host.systemTabLabel') }}
                </button>
              </li>
              <li
                v-if="canRunApt"
                class="nav-item"
                role="presentation"
              >
                <button
                  type="button"
                  role="tab"
                  class="nav-link"
                  :class="{ active: servicesSubTab === 'processus' }"
                  :aria-selected="servicesSubTab === 'processus'"
                  @click="selectSubTab('services', 'processus')"
                >
                  {{ t('host.processesTabLabel') }}
                </button>
              </li>
            </ul>

            <div v-show="servicesSubTab === 'docker'">
              <HostDockerTab
                :host-id="hostId"
                :containers="(containers as any)"
                :version-comparisons="(versionComparisons as any)"
                :can-run="canRunApt"
                @open-command="openCommand"
                @history-changed="loadCmdHistoryRefresh"
              />
            </div>
            <div
              v-if="canRunApt && visitedSubTabs.has('systeme')"
              v-show="servicesSubTab === 'systeme'"
            >
              <HostSystemTab
                :host-id="hostId"
                :can-run-apt="canRunApt"
                @open-command="openCommand"
                @history-changed="loadCmdHistoryRefresh"
              />
            </div>
            <div
              v-if="canRunApt && visitedSubTabs.has('processus')"
              v-show="servicesSubTab === 'processus'"
            >
              <HostProcessesPanel
                :host-id="hostId"
                :can-run="canRunApt"
                @history-changed="loadCmdHistoryRefresh"
              />
            </div>
          </template>

          <template #maintenance>
            <ul
              class="nav nav-pills mb-3"
              role="tablist"
              :aria-label="t('host.maintenanceTabLabel')"
            >
              <li
                class="nav-item"
                role="presentation"
              >
                <button
                  type="button"
                  role="tab"
                  class="nav-link"
                  :class="{ active: maintenanceSubTab === 'apt' }"
                  :aria-selected="maintenanceSubTab === 'apt'"
                  @click="selectSubTab('maintenance', 'apt')"
                >
                  APT
                  <span
                    v-if="aptSecurityUpdates > 0"
                    class="badge bg-danger-lt text-danger ms-1"
                  >{{ aptSecurityUpdates }}</span>
                  <span
                    v-else-if="aptPendingPackages > 0"
                    class="badge bg-warning-lt text-warning ms-1"
                  >{{ aptPendingPackages }}</span>
                </button>
              </li>
              <li
                class="nav-item"
                role="presentation"
              >
                <button
                  type="button"
                  role="tab"
                  class="nav-link"
                  :class="{ active: maintenanceSubTab === 'backup' }"
                  :aria-selected="maintenanceSubTab === 'backup'"
                  @click="selectSubTab('maintenance', 'backup')"
                >
                  {{ t('host.backupTabLabel') }}
                </button>
              </li>
            </ul>

            <div v-show="maintenanceSubTab === 'apt'">
              <HostAptTab
                :apt-status="aptStatus"
                :can-run-apt="canRunApt"
                :apt-cmd-loading="aptCmdLoading"
                :uu-status="uuStatus"
                :uu-runs="(uuRuns as any)"
                :uu-form="(uuForm as any)"
                :uu-loading="uuLoading"
                @run-apt-command="sendAptCmd"
                @uu-install="handleUUInstall"
                @uu-configure="handleUUConfigure"
                @uu-run-now="handleUURunNow"
                @uu-log="(openUULog as any)"
              />
            </div>
            <div
              v-if="visitedSubTabs.has('backup')"
              v-show="maintenanceSubTab === 'backup'"
            >
              <HostBackupTab
                :host-id="hostId"
                :can-run="canRunApt"
                @watch-run="watchBackupRun"
              />
            </div>
          </template>

          <template #network>
            <ul
              class="nav nav-pills mb-3"
              role="tablist"
              :aria-label="t('host.networkExposureTabLabel')"
            >
              <li
                class="nav-item"
                role="presentation"
              >
                <button
                  type="button"
                  role="tab"
                  class="nav-link"
                  :class="{ active: networkSubTab === 'reseau-flux' }"
                  :aria-selected="networkSubTab === 'reseau-flux'"
                  @click="selectSubTab('network', 'reseau-flux')"
                >
                  {{ t('host.networkFlowsPillLabel') }}
                </button>
              </li>
              <li
                class="nav-item"
                role="presentation"
              >
                <button
                  type="button"
                  role="tab"
                  class="nav-link"
                  :class="{ active: networkSubTab === 'exposition' }"
                  :aria-selected="networkSubTab === 'exposition'"
                  @click="selectSubTab('network', 'exposition')"
                >
                  {{ t('host.exposureLabel') }}
                  <span
                    v-if="exposureDomainCount > 0"
                    class="badge bg-secondary-lt text-secondary ms-1"
                  >{{ exposureDomainCount }}</span>
                </button>
              </li>
            </ul>

            <div
              v-if="visitedSubTabs.has('reseau-flux')"
              v-show="networkSubTab === 'reseau-flux'"
            >
              <NetworkFlowsTable
                :host-id="hostId"
                :initial-data="(networkFlows as any)"
                :collector-available="host?.collectors?.network_flows !== false"
                :active="topTab === 'network' && networkSubTab === 'reseau-flux'"
                :refresh-tick="metricsUpdatedAt"
              />
            </div>
            <div v-show="networkSubTab === 'exposition'">
              <HostExposureTab
                :host-id="hostId"
                @loaded="exposureDomainCount = $event"
              />
            </div>
          </template>

          <template #logs>
            <LogViewer :host-id="hostId" />
          </template>

          <template #automation>
            <ul
              class="nav nav-pills mb-3"
              role="tablist"
              :aria-label="t('host.automationTabLabel')"
            >
              <li
                class="nav-item"
                role="presentation"
              >
                <button
                  type="button"
                  role="tab"
                  class="nav-link"
                  :class="{ active: automationSubTab === 'planifiees' }"
                  :aria-selected="automationSubTab === 'planifiees'"
                  @click="selectSubTab('automation', 'planifiees')"
                >
                  {{ t('host.scheduledTasksTabLabel') }}
                  <span
                    v-if="tasksCount"
                    class="badge bg-secondary-lt text-secondary ms-1"
                  >{{ tasksCount }}</span>
                </button>
              </li>
              <li
                class="nav-item"
                role="presentation"
              >
                <button
                  type="button"
                  role="tab"
                  class="nav-link"
                  :class="{ active: automationSubTab === 'taches-personnalisees' }"
                  :aria-selected="automationSubTab === 'taches-personnalisees'"
                  @click="selectSubTab('automation', 'taches-personnalisees')"
                >
                  {{ t('host.customTasksPillLabel') }}
                  <span
                    v-if="customTasksCount"
                    class="badge bg-secondary-lt text-secondary ms-1"
                  >{{ customTasksCount }}</span>
                </button>
              </li>
              <li
                class="nav-item"
                role="presentation"
              >
                <button
                  type="button"
                  role="tab"
                  class="nav-link"
                  :class="{ active: automationSubTab === 'timeline' }"
                  :aria-selected="automationSubTab === 'timeline'"
                  @click="selectSubTab('automation', 'timeline')"
                >
                  Timeline
                </button>
              </li>
              <li
                v-if="auth.isAdmin"
                class="nav-item"
                role="presentation"
              >
                <button
                  type="button"
                  role="tab"
                  class="nav-link"
                  :class="{ active: automationSubTab === 'securite' }"
                  :aria-selected="automationSubTab === 'securite'"
                  @click="selectSubTab('automation', 'securite')"
                >
                  {{ t('host.permissionsTabLabel') }}
                </button>
              </li>
            </ul>

            <div v-show="automationSubTab === 'planifiees'">
              <HostTasksTab
                :host-id="hostId"
                :can-run-apt="canRunApt"
                :active="topTab === 'automation' && automationSubTab === 'planifiees'"
                :collectors="hostCollectors"
                @open-command="openCommand"
                @tasks-count="tasksCount = $event"
                @history-changed="loadCmdHistoryRefresh"
              />
            </div>
            <div v-show="automationSubTab === 'taches-personnalisees'">
              <HostCustomTasksTab
                :host-id="hostId"
                :can-run-apt="canRunApt"
                :active="topTab === 'automation' && automationSubTab === 'taches-personnalisees'"
                @open-command="openCommand"
                @tasks-count="customTasksCount = $event"
                @history-changed="loadCmdHistoryRefresh"
              />
            </div>
            <div
              v-if="visitedSubTabs.has('timeline')"
              v-show="automationSubTab === 'timeline'"
            >
              <HostTimelineTab
                ref="timelineRef"
                :host-id="hostId"
                @watch-command="(openCommand as any)"
              />
            </div>
            <div
              v-if="auth.isAdmin"
              v-show="automationSubTab === 'securite'"
            >
              <HostSecurityTab
                :host-perms="hostPerms"
                :perm-loading="permLoading"
                @revoke="revokePermission"
                @add="openAddPermission"
              />
            </div>
          </template>
        </EntityTabShell>
      </div>

      <!-- One side panel for both consoles: once the host has an LXC console the
           panel is the ProxmoxConsole wrapper, which shows either the terminal
           or the live command log, so there is a single panel and reopen button. -->
      <ProxmoxVncConsoleLazy
        v-if="hasVncConsole && hasOpenedVncConsole"
        :guest-id="proxmoxLink?.guest_id"
        :guest-name="proxmoxLink?.guest_name || ''"
        :show="showVncConsole"
        @close="showVncConsole = false"
      />
      <ProxmoxConsoleLazy
        v-if="hasLxcConsole && hasOpenedLxcConsole"
        :guest-id="proxmoxLink?.guest_id"
        :guest-name="proxmoxLink?.guest_name || ''"
        :show="showLxcConsole || showConsole"
        :terminal="consoleKind === 'lxc'"
        :command="(liveCommand as any)"
        :log-title="t('host.consoleLive')"
        :empty-text="t('host.noActiveConsole')"
        :clearable="true"
        @open="reopenConsole"
        @close="closeActiveConsole"
        @clear="clearConsoleOutput"
      />
      <CommandLogPanel
        v-else
        :command="(liveCommand as any)"
        :show="showConsole"
        :title="t('host.consoleLive')"
        :empty-text="t('host.noActiveConsole')"
        wrapper-class="side-panel"
        :clearable="true"
        @open="showConsole = true"
        @close="closeConsoleAndStream"
        @clear="clearConsoleOutput"
      />
    </div>

    <!-- Add permission modal -->
    <HostPermissionModal
      v-model:open="addPermModal"
      v-model:username="newPermUsername"
      v-model:level="newPermLevel"
      :available-users="availableUsers"
      :perm-saving="permSaving"
      :perm-error="permError"
      @save="savePermission"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useHostDetail } from '../composables/useHostDetail'
import { useHostLxcConsole } from '../composables/useHostLxcConsole'
import { useHostTabs } from '../composables/useHostTabs'
import NetworkFlowsTable from '../components/network-flows/NetworkFlowsTable.vue'
import HostProcessesPanel from '../components/host/HostProcessesPanel.vue'
import WsStatusBar from '../components/WsStatusBar.vue'
import HostAptTab from '../components/host/HostAptTab.vue'
import HostBackupTab from '../components/host/HostBackupTab.vue'
import HostDiagnosticsBanner from '../components/host/HostDiagnosticsBanner.vue'
import EntityTabShell from '../components/EntityTabShell.vue'
import type { DiagnosticIssue } from '../types/host'
import HostDockerTab from '../components/host/HostDockerTab.vue'
import type { DiskMetric } from '../composables/useDiskMetrics'
import type { DiskHealth } from '../composables/useDiskHealth'
import HostDetailHeader from '../components/host/HostDetailHeader.vue'
import HostProxmoxLinkPanel from '../components/host/HostProxmoxLinkPanel.vue'
import HostOverviewTab from '../components/host/HostOverviewTab.vue'
import HostMetricsTab from '../components/host/HostMetricsTab.vue'
import HostSecurityTab from '../components/host/HostSecurityTab.vue'
import HostPermissionModal from '../components/host/HostPermissionModal.vue'
import HostEditForm from '../components/host/HostEditForm.vue'
import HostExposureTab from '../components/host/HostExposureTab.vue'
import LogViewer from '../components/logs/LogViewer.vue'
import HostSystemTab from '../components/host/HostSystemTab.vue'
import HostTasksTab from '../components/host/HostTasksTab.vue'
import HostCustomTasksTab from '../components/host/HostCustomTasksTab.vue'
import HostTimelineTab from '../components/host/HostTimelineTab.vue'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import CommandLogPanel from '../components/host/CommandLogPanel.vue'

const { t } = useI18n()

const {
  auth,
  hostId,
  canRunApt,
  activeTab,
  isEditing,
  tasksCount,
  customTasksCount,
  aptCmdLoading,
  host,
  containers,
  metricsUpdatedAt,
  versionComparisons,
  aptStatus,
  cmdHistory,
  diskMetrics,
  diskHealth,
  networkFlows,
  proxmoxLink,
  linkSaving,
  hostActiveIncidents,
  incidentsLoading,
  effectiveMetrics,
  effectiveMetricsSource,
  showLinkForm,
  showLinkButton,
  linkCandidates,
  linkCandidatesLoading,
  selectedCandidate,
  liveCommand,
  showConsole,
  wsStatus,
  wsError,
  retryCount,
  reconnect,
  openCommand,
  sendAptCmd,
  sendAgentUpdate,
  isAgentUpToDate,
  canUpdateAgent,
  agentUpdateLoading,
  deleteHost,
  loadCmdHistoryRefresh,
  confirmLink,
  ignoreLink,
  changeMetricsSource,
  deleteLink,
  openLinkForm,
  createManualLink,
  closeConsoleAndStream,
  clearConsoleOutput,
  formatBytesLink,
  hostPerms,
  permLoading,
  addPermModal,
  newPermUsername,
  newPermLevel,
  permSaving,
  permError,
  availableUsers,
  openAddPermission,
  savePermission,
  revokePermission,
  uuStatus,
  uuRuns,
  uuForm,
  uuLoading,
  handleUUInstall,
  handleUUConfigure,
  handleUURunNow,
  openUULog,
} = useHostDetail()

type TopTab = 'overview' | 'metrics' | 'services' | 'maintenance' | 'network' | 'logs' | 'automation'
type ServicesSubTab = 'docker' | 'systeme' | 'processus'
type MaintenanceSubTab = 'apt' | 'backup'
type NetworkSubTab = 'reseau-flux' | 'exposition'
type AutomationSubTab = 'planifiees' | 'taches-personnalisees' | 'timeline' | 'securite'

const TAB_MAPPING: Record<string, { top: TopTab; sub?: string }> = {
  overview: { top: 'overview' },
  metrics: { top: 'metrics' },
  services: { top: 'services' },
  docker: { top: 'services', sub: 'docker' },
  systeme: { top: 'services', sub: 'systeme' },
  processus: { top: 'services', sub: 'processus' },
  maintenance: { top: 'maintenance' },
  apt: { top: 'maintenance', sub: 'apt' },
  backup: { top: 'maintenance', sub: 'backup' },
  network: { top: 'network' },
  'reseau-flux': { top: 'network', sub: 'reseau-flux' },
  exposition: { top: 'network', sub: 'exposition' },
  logs: { top: 'logs' },
  automation: { top: 'automation' },
  planifiees: { top: 'automation', sub: 'planifiees' },
  'taches-personnalisees': { top: 'automation', sub: 'taches-personnalisees' },
  timeline: { top: 'automation', sub: 'timeline' },
  securite: { top: 'automation', sub: 'securite' },
}

const topTab = ref<TopTab>('overview')
const servicesSubTab = ref<ServicesSubTab>('docker')
const maintenanceSubTab = ref<MaintenanceSubTab>('apt')
const networkSubTab = ref<NetworkSubTab>('reseau-flux')
const automationSubTab = ref<AutomationSubTab>('planifiees')
const visitedSubTabs = ref(new Set<string>())

function markSubVisited(sub: string): void {
  if (!visitedSubTabs.value.has(sub)) {
    const next = new Set(visitedSubTabs.value)
    next.add(sub)
    visitedSubTabs.value = next
  }
}

function applyTabSelection(tab: string): void {
  const mapped = TAB_MAPPING[tab]
  if (!mapped) return
  topTab.value = mapped.top
  if (mapped.top === 'services') {
    const sub = (mapped.sub as ServicesSubTab | undefined) ?? servicesSubTab.value
    const allowedSub: ServicesSubTab =
      (sub === 'systeme' || sub === 'processus') && !canRunApt.value ? 'docker' : sub
    servicesSubTab.value = allowedSub
    markSubVisited(allowedSub)
  } else if (mapped.top === 'maintenance') {
    const sub = (mapped.sub as MaintenanceSubTab | undefined) ?? maintenanceSubTab.value
    maintenanceSubTab.value = sub
    markSubVisited(sub)
  } else if (mapped.top === 'network') {
    const sub = (mapped.sub as NetworkSubTab | undefined) ?? networkSubTab.value
    networkSubTab.value = sub
    markSubVisited(sub)
  } else if (mapped.top === 'automation') {
    const sub = (mapped.sub as AutomationSubTab | undefined) ?? automationSubTab.value
    const allowedSub: AutomationSubTab =
      sub === 'securite' && !auth.isAdmin ? 'planifiees' : sub
    automationSubTab.value = allowedSub
    markSubVisited(allowedSub)
  }
}

watch(activeTab, (tab) => {
  applyTabSelection(tab)
}, { immediate: true })

function selectTopTab(tab: string): void {
  activeTab.value = tab
  applyTabSelection(tab)
}

function selectSubTab(group: TopTab, sub: string): void {
  topTab.value = group
  activeTab.value = sub
  applyTabSelection(sub)
}

function navigateToTab(tab: string): void {
  activeTab.value = tab
  applyTabSelection(tab)
}

// "Recent commands" KPI card jumps to the Timeline sub-view pre-filtered to
// command-type events — the Timeline tab absorbed the standalone Commands
// tab (same underlying remote_commands data, Timeline already merged it in
// as one of its type filters plus richer context).
const timelineRef = ref<{ filterCommands: () => void } | null>(null)
function goToTimelineCommands(): void {
  activeTab.value = 'timeline'
  applyTabSelection('timeline')
  nextTick(() => timelineRef.value?.filterCommands())
}

// Sauvegardes tab's run-history table had no way to see a run's detailed
// output, unlike every other module (apt/docker/systemd/runbooks/trackers/
// webhooks) that already reuses this same console for its own "Logs" action.
function watchBackupRun(run: { command_id?: string; profile?: string; status?: string }): void {
  if (!run.command_id) return
  openCommand({
    id: run.command_id,
    module: 'restic',
    action: 'run_backup',
    target: run.profile || '',
    status: 'completed',
    output: '',
  })
}

const aptSecurityUpdates = computed(() => aptStatus.value?.security_updates || 0)
const aptPendingPackages = computed(() => aptStatus.value?.pending_packages || 0)

// Local SMART is unreadable inside an LXC/VM. When the host has no local disk
// health but is linked to Proxmox, we surface the hosting node's disk health
// instead of an empty SMART card.
const dockerRunningCount = computed(() =>
  containers.value.filter((c) => c.state === 'running').length
)

const hasLocalSmart = computed(() => ((diskHealth.value as unknown[] | null)?.length ?? 0) > 0)
const isProxmoxLinked = computed(() => !!proxmoxLink.value && proxmoxLink.value.status !== 'ignored')

// Fed by HostExposureTab's @loaded emit. The tab is one of the few that stay
// eager precisely because of this: the count is its own tab's badge, and a
// lazy tab would leave the badge empty until the user clicked it — which is
// the one thing the badge exists to save them from.
const exposureDomainCount = ref(0)

// Incidents' `host_name` is `hosts.name` (see db_notifications.go), so this
// pre-fills AlertIncidentList's search box to this host instead of landing on
// the undifferentiated full incidents list.
// Narrows the "Scheduled tasks" tab's module picker to what this host's
// agent actually reports collecting (see HostTasksTab's `collectors` prop).
const hostCollectors = computed(() => host.value?.collectors as Record<string, boolean> | undefined)

// The agent's own last self-check of its config against reality (e.g.
// collect_restic: true but resticconf missing) — see HostDiagnosticsBanner.
const hostDiagnostics = computed(() => host.value?.diagnostics as DiagnosticIssue[] | undefined)

const hostAlertsLink = computed(() => ({
  path: '/alerts',
  query: { tab: 'incidents', host: host.value?.name || host.value?.hostname || '' },
}))

const {
  hasLxcConsole, hasVncConsole, hasGuestConsole, ProxmoxConsoleLazy, ProxmoxVncConsoleLazy, showLxcConsole, hasOpenedLxcConsole,
  showVncConsole, hasOpenedVncConsole, consoleKind, openLxcConsole, openVncConsole, reopenConsole, closeActiveConsole,
} = useHostLxcConsole({
  isAdmin: () => !!auth.isAdmin, proxmoxLink, activeTab, showConsole, closeConsoleAndStream,
})

function handleOpenConsole(): void {
  if (hasVncConsole.value) openVncConsole()
  else if (hasLxcConsole.value) openLxcConsole()
}

const hostTabs = useHostTabs({
  aptStatus,
  containers,
  hostActiveIncidents,
  exposureDomainCount,
  customTasksCount,
  tasksCount,
})
</script>

<style scoped>
:deep(.host-detail-tabs) {
  flex-wrap: nowrap;
  overflow-x: auto;
  overflow-y: hidden;
  -webkit-overflow-scrolling: touch;
}

:deep(.host-detail-tabs .nav-item) {
  flex: 0 0 auto;
}

:deep(.side-panel) {
  transition: width 0.3s ease-in-out;
  overflow: hidden;
}

@media (max-width: 991px) {
  :deep(.side-panel) {
    width: 100%;
  }
}
</style>
