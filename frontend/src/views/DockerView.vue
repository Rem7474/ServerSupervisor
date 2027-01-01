<template>
  <div>
    <div class="page-header mb-4">
      <div class="page-pretitle">
        <router-link
          to="/"
          class="text-decoration-none"
        >
          {{ t('nav.sections.control.items.dashboard') }}
        </router-link>
        <span class="text-muted mx-1">/</span>
        <span>Docker</span>
      </div>
      <h1 class="page-title">
        Docker
      </h1>
      <div class="text-secondary">
        {{ t('docker.pageSubtitle') }}
      </div>
    </div>

    <WsStatusBar
      :status="wsStatus"
      :error="wsError"
      :retry-count="retryCount"
      :data-stale-alert="dataStaleAlert"
      @reconnect="reconnect"
      @dismiss-stale-alert="dataStaleAlert = false"
    />

    <div class="d-flex flex-column flex-lg-row align-items-lg-start gap-3">
      <div class="flex-lg-fill min-w-0">
        <EntityTabShell
          v-model="activeTab"
          :tabs="dockerTabs"
          nav-margin-class="mb-4"
        >
          <template #containers>
            <DockerContainersTab
              :containers="containers"
              :version-comparisons="versionComparisons"
              :can-run-docker="canRunDocker"
              :action-loading="dockerActionLoading"
              :bulk-action-loading="bulkActionLoading"
              @container-action="handleContainerAction"
              @bulk-container-action="handleBulkContainerAction"
            />
          </template>
          <template #compose>
            <ComposeProjectsTab
              :compose-projects="composeProjects"
              :containers="containers"
              :version-comparisons="versionComparisons"
              :can-run-docker="canRunDocker"
              :action-loading="composeActionLoading"
              @compose-action="handleComposeAction"
            />
          </template>
        </EntityTabShell>
      </div>

      <CommandLogPanel
        :command="dockerLiveCmd"
        :show="showDockerConsole"
        :title="t('docker.liveConsoleTitle')"
        :empty-text="t('docker.liveConsoleEmptyText')"
        wrapper-class="col-12 col-lg-6 col-xl-5 sticky-lg-top vh-100"
        @open="showDockerConsole = true"
        @close="closeDockerConsole"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useLocalStorage } from '../composables/useLocalStorage'
import WsStatusBar from '../components/WsStatusBar.vue'
import EntityTabShell, { type EntityTab } from '../components/EntityTabShell.vue'
import DockerContainersTab from '../components/docker/DockerContainersTab.vue'
import ComposeProjectsTab from '../components/docker/ComposeProjectsTab.vue'
import CommandLogPanel from '../components/host/CommandLogPanel.vue'
import { useDocker } from '../composables/useDocker'

const { t } = useI18n()

const activeTab = useLocalStorage('dockerActiveTab', 'containers')

const {
  containers,
  composeProjects,
  versionComparisons,
  canRunDocker,
  runningCount,
  dockerActionLoading,
  composeActionLoading,
  bulkActionLoading,
  showDockerConsole,
  dockerLiveCmd,
  handleContainerAction,
  handleBulkContainerAction,
  handleComposeAction,
  closeDockerConsole,
  wsStatus,
  wsError,
  retryCount,
  dataStaleAlert,
  reconnect,
} = useDocker()

const dockerTabs = computed<EntityTab[]>(() => [
  {
    key: 'containers',
    label: t('docker.containersTab'),
    badges: [
      { value: containers.value.length, badgeClass: 'badge bg-azure-lt text-azure ms-1' },
      ...(runningCount.value > 0
        ? [{ value: t('docker.runningCountBadge', { count: runningCount.value }, runningCount.value), badgeClass: 'badge bg-success-lt text-success ms-1' }]
        : []),
    ],
  },
  {
    key: 'compose',
    label: t('docker.composeProjectsTab'),
    badges: [
      { value: composeProjects.value.length, badgeClass: 'badge bg-azure-lt text-azure ms-1' },
    ],
  },
])
</script>
