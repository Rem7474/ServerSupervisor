<template>
  <div class="host-detail-page">
    <HostDetailHeader
      :host="host"
      :can-update-agent="canUpdateAgent"
      :agent-update-loading="agentUpdateLoading"
      :is-agent-up-to-date="isAgentUpToDate"
      :has-guest-console="hasGuestConsole"
      :has-vnc-console="hasVncConsole"
      :console-active="hasVncConsole ? showVncConsole : showLxcConsole"
      :can-link-proxmox="!proxmoxLink && showLinkButton && can('proxmox.links')"
      @link-proxmox="openLinkForm"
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

    <div
      v-if="isOffline && host && !isNeverConnectedHost(host)"
      class="alert alert-warning mb-3"
      data-test="offline-banner"
    >
      {{ t('host.offlineStaleNotice') }} <RelativeTime :date="host.last_seen ?? ''" />.
    </div>

    <HostDiagnosticsBanner
      :diagnostics="hostDiagnostics"
      :last-seen="host?.last_seen"
      :host-status="host?.status"
      :apt-problem-count="tabVisibility.apt ? repositoryProblems(aptStatus).length : 0"
      @open-apt="navigateToTab('apt')"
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
              :offline="isOffline"
              :show-apt="tabVisibility.apt"
              :show-docker="tabVisibility.docker"
              @go-tab="navigateToTab"
              @go-commands="goToTimelineCommands"
            />
          </template>

          <template #metrics>
            <HostMetricsTab
              :host-id="hostId"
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
              v-if="servicesVisibleSubTabCount > 1"
              class="nav nav-pills mb-3"
              role="tablist"
              :aria-label="t('host.servicesTabLabel')"
            >
              <li
                v-if="tabVisibility.docker"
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
                v-if="tabVisibility.systeme"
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
                v-if="tabVisibility.processus"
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

            <div
              v-if="tabVisibility.docker"
              v-show="servicesSubTab === 'docker'"
            >
              <HostDockerTab
                :host-id="hostId"
                :containers="(containers as any)"
                :version-comparisons="(versionComparisons as any)"
                :can-run="canRunApt"
                :offline-host="isOffline ? host?.hostname || host?.name : ''"
                @open-command="openCommand"
                @history-changed="loadCmdHistoryRefresh"
              />
            </div>
            <div
              v-if="tabVisibility.systeme && visitedSubTabs.has('systeme')"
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
              v-if="tabVisibility.processus && visitedSubTabs.has('processus')"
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
              v-if="maintenanceVisibleSubTabCount > 1"
              class="nav nav-pills mb-3"
              role="tablist"
              :aria-label="t('host.maintenanceTabLabel')"
            >
              <li
                v-if="tabVisibility.apt"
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
                v-if="tabVisibility.backup"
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

            <div
              v-if="tabVisibility.apt"
              v-show="maintenanceSubTab === 'apt'"
            >
              <HostAptTab
                :apt-status="aptStatus"
                :can-run-apt="canRunApt"
                :apt-cmd-loading="aptCmdLoading"
                :uu-status="uuStatus"
                :uu-runs="(uuRuns as any)"
                :uu-form="(uuForm as any)"
                :uu-loading="uuLoading"
                @run-apt-command="sendAptCmd"
                @fix-repository="fixAptRepository"
                @uu-install="handleUUInstall"
                @uu-configure="handleUUConfigure"
                @uu-run-now="handleUURunNow"
                @uu-log="(openUULog as any)"
              />
            </div>
            <div
              v-if="tabVisibility.backup && visitedSubTabs.has('backup')"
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
              v-if="networkVisibleSubTabCount > 1"
              class="nav nav-pills mb-3"
              role="tablist"
              :aria-label="t('host.networkExposureTabLabel')"
            >
              <li
                v-if="tabVisibility.networkFlows"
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
                v-if="tabVisibility.exposure"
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
              v-if="tabVisibility.networkFlows && visitedSubTabs.has('reseau-flux')"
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
            <div
              v-if="tabVisibility.exposure"
              v-show="networkSubTab === 'exposition'"
            >
              <HostExposureTab
                :host-id="hostId"
                @loaded="exposureDomainCount = $event"
              />
            </div>
          </template>

          <template
            v-for="tab in moduleHostTabs"
            :key="tab.key"
            #[tab.key]
          >
            <component
              :is="tab.component"
              :host-id="hostId"
            />
          </template>

          <template #logs>
            <LogViewer
              :host-id="hostId"
              @open-timeline="navigateToTab('timeline')"
            />
          </template>

          <template #timeline>
            <HostTimelineTab
              ref="timelineRef"
              :host-id="hostId"
              @watch-command="(openCommand as any)"
            />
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
                v-if="can('hosts.permissions')"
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
              v-if="can('hosts.permissions')"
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

          <template #capabilities>
            <HostCapabilitiesTab
              :host-id="hostId"
              :collectors="hostCollectors"
              :diagnostics="hostDiagnostics"
              :agent-version="hostAgentVersion"
              :latest-agent-version="latestAgentVersion"
              :is-up-to-date="isAgentUpToDate(hostAgentVersion)"
              :can-update-agent="canUpdateAgent"
              :agent-update-loading="agentUpdateLoading"
              :modules="moduleCapabilities"
              @go-tab="navigateToTab"
              @update-agent="sendAgentUpdate"
            />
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
import { repositoryProblems } from '../utils/aptRepositories'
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
import HostCapabilitiesTab from '../components/host/HostCapabilitiesTab.vue'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import CommandLogPanel from '../components/host/CommandLogPanel.vue'
import { resolveHostTabVisibility } from '../utils/hostCapabilities'
import { can } from '../shared/auth'
import RelativeTime from '../components/RelativeTime.vue'
import { isNeverConnectedHost } from '../utils/hosts'
import { moduleHostTabs } from '../app/registry'
import { useModuleCapabilities, useModuleHostTabs } from '../composables/useModuleHostTabs'

const { t } = useI18n()

const {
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
  fixAptRepository,
  sendAgentUpdate,
  latestAgentVersion,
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

type TopTab = 'overview' | 'metrics' | 'services' | 'maintenance' | 'network' | 'logs' | 'timeline' | 'automation' | 'capabilities'
type ServicesSubTab = 'docker' | 'systeme' | 'processus'
type MaintenanceSubTab = 'apt' | 'backup'
type NetworkSubTab = 'reseau-flux' | 'exposition'
type AutomationSubTab = 'planifiees' | 'taches-personnalisees' | 'securite'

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
  timeline: { top: 'timeline' },
  securite: { top: 'automation', sub: 'securite' },
  capabilities: { top: 'capabilities' },
}

const moduleTabs = useModuleHostTabs(hostId)

const aptSecurityUpdates = computed(() => aptStatus.value?.security_updates || 0)
const aptPendingPackages = computed(() => aptStatus.value?.pending_packages || 0)
const isOffline = computed(() => host.value?.status === 'offline')
const exposureDomainCount = ref(0)
const hostCollectors = computed(() => host.value?.collectors as Record<string, boolean> | undefined)
const hostDiagnostics = computed(() => host.value?.diagnostics as DiagnosticIssue[] | undefined)
const hostAgentVersion = computed(() => String(host.value?.agent_version || ''))

const tabVisibility = computed(() =>
  resolveHostTabVisibility({
    collectors: hostCollectors.value,
    canRunApt: canRunApt.value,
    containersCount: containers.value.length,
    aptPendingPackages: aptPendingPackages.value,
    exposureDomainCount: exposureDomainCount.value,
  }),
)

const servicesVisibleSubTabCount = computed(
  () => Number(tabVisibility.value.docker) + Number(tabVisibility.value.systeme) + Number(tabVisibility.value.processus),
)
const maintenanceVisibleSubTabCount = computed(
  () => Number(tabVisibility.value.apt) + Number(tabVisibility.value.backup),
)
const networkVisibleSubTabCount = computed(
  () => Number(tabVisibility.value.networkFlows) + Number(tabVisibility.value.exposure),
)

const capabilitiesAlertCount = computed(() => {
  const diagCount = hostDiagnostics.value?.filter((d) => d.severity !== 'info').length ?? 0
  const updatePending = hostAgentVersion.value && latestAgentVersion?.value && !isAgentUpToDate(hostAgentVersion.value) ? 1 : 0
  return diagCount + updatePending
})

const topTab = ref<string>('overview')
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

function firstVisibleServicesSubTab(): ServicesSubTab {
  if (tabVisibility.value.docker) return 'docker'
  if (tabVisibility.value.systeme) return 'systeme'
  return 'processus'
}

function firstVisibleMaintenanceSubTab(): MaintenanceSubTab {
  return tabVisibility.value.apt ? 'apt' : 'backup'
}

function firstVisibleNetworkSubTab(): NetworkSubTab {
  return tabVisibility.value.networkFlows ? 'reseau-flux' : 'exposition'
}

function applyTabSelection(tab: string): void {
  const moduleTab = moduleTabs.find((x) => x.key === tab)
  if (moduleTab) {
    topTab.value = moduleTab.allowed.value ? tab : 'overview'
    return
  }
  const mapped = TAB_MAPPING[tab]
  if (!mapped) return
  const vis = tabVisibility.value
  if (
    (mapped.top === 'services' && !vis.services) ||
    (mapped.top === 'maintenance' && !vis.maintenance) ||
    (mapped.top === 'network' && !vis.network) ||
    (mapped.top === 'logs' && !vis.logs)
  ) {
    topTab.value = 'overview'
    return
  }
  topTab.value = mapped.top
  if (mapped.top === 'services') {
    const sub = (mapped.sub as ServicesSubTab | undefined) ?? servicesSubTab.value
    const isSubAllowed =
      (sub === 'docker' && vis.docker) ||
      (sub === 'systeme' && vis.systeme) ||
      (sub === 'processus' && vis.processus)
    const allowedSub: ServicesSubTab = isSubAllowed ? sub : firstVisibleServicesSubTab()
    servicesSubTab.value = allowedSub
    markSubVisited(allowedSub)
  } else if (mapped.top === 'maintenance') {
    const sub = (mapped.sub as MaintenanceSubTab | undefined) ?? maintenanceSubTab.value
    const isSubAllowed = (sub === 'apt' && vis.apt) || (sub === 'backup' && vis.backup)
    const allowedSub: MaintenanceSubTab = isSubAllowed ? sub : firstVisibleMaintenanceSubTab()
    maintenanceSubTab.value = allowedSub
    markSubVisited(allowedSub)
  } else if (mapped.top === 'network') {
    const sub = (mapped.sub as NetworkSubTab | undefined) ?? networkSubTab.value
    const isSubAllowed = (sub === 'reseau-flux' && vis.networkFlows) || (sub === 'exposition' && vis.exposure)
    const allowedSub: NetworkSubTab = isSubAllowed ? sub : firstVisibleNetworkSubTab()
    networkSubTab.value = allowedSub
    markSubVisited(allowedSub)
  } else if (mapped.top === 'automation') {
    const sub = (mapped.sub as AutomationSubTab | undefined) ?? automationSubTab.value
    const allowedSub: AutomationSubTab =
      sub === 'securite' && !can('hosts.permissions') ? 'planifiees' : sub
    automationSubTab.value = allowedSub
    markSubVisited(allowedSub)
  }
}

watch(activeTab, (tab) => {
  applyTabSelection(tab)
}, { immediate: true })

// Re-validate the active tab/sub-tab whenever agent collectors arrive or change
// so the user never lands on a hidden tab or sub-tab.
watch(tabVisibility, () => {
  applyTabSelection(activeTab.value)
})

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

// The "Recent commands" KPI card opens the timeline filtered to commands.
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

// Local SMART is unreadable inside an LXC/VM. When the host has no local disk
// health but is linked to Proxmox, we surface the hosting node's disk health
// instead of an empty SMART card.
const dockerRunningCount = computed(() =>
  containers.value.filter((c) => c.state === 'running').length
)

const hasLocalSmart = computed(() => ((diskHealth.value as unknown[] | null)?.length ?? 0) > 0)
const isProxmoxLinked = computed(() => !!proxmoxLink.value && proxmoxLink.value.status !== 'ignored')

const hostAlertsLink = computed(() => ({
  path: '/alerts',
  query: { tab: 'incidents', host: host.value?.name || host.value?.hostname || '' },
}))

const {
  hasLxcConsole, hasVncConsole, hasGuestConsole, ProxmoxConsoleLazy, ProxmoxVncConsoleLazy, showLxcConsole, hasOpenedLxcConsole,
  showVncConsole, hasOpenedVncConsole, consoleKind, openLxcConsole, openVncConsole, reopenConsole, closeActiveConsole,
} = useHostLxcConsole({
  isAdmin: () => can('proxmox.guests'), proxmoxLink, activeTab, showConsole, closeConsoleAndStream,
})

function handleOpenConsole(): void {
  if (hasVncConsole.value) openVncConsole()
  else if (hasLxcConsole.value) openLxcConsole()
}

const moduleCapabilities = useModuleCapabilities(moduleTabs)

const hostTabs = useHostTabs({
  moduleTabs,
  openTab: topTab,
  aptStatus,
  containers,
  hostActiveIncidents,
  exposureDomainCount,
  customTasksCount,
  tasksCount,
  visibility: tabVisibility,
  capabilitiesAlertCount,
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

/* With a mouse, a tab beyond the edge goes unnoticed: a second row shows them
   all. !important because the shell sets the opposite with utility classes. */
@media (min-width: 992px) {
  :deep(.host-detail-tabs) {
    flex-wrap: wrap !important;
    overflow-x: visible !important;
  }

  :deep(.host-detail-tabs .nav-link) {
    padding-left: 0.5rem;
    padding-right: 0.5rem;
  }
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
