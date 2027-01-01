<template>
  <PageLayout
    :title="t('topology.title')"
    :subtitle="t('topology.subtitle')"
  >
    <WsStatusBar
      :status="feed.wsStatus.value"
      :error="feed.wsError.value"
      :retry-count="feed.retryCount.value"
      :data-stale-alert="feed.dataStaleAlert.value"
      @reconnect="feed.reconnect()"
    />
    <div
      v-if="error"
      class="alert alert-danger d-flex flex-wrap align-items-center gap-2"
      role="alert"
    >
      <span class="flex-fill">{{ error }}</span>
      <button
        type="button"
        class="btn btn-sm"
        @click="reload()"
      >
        {{ t('common.retry') }}
      </button>
    </div>
    <LoadingSkeleton
      v-if="loading"
      variant="list"
    />
    <template v-else-if="!error || topology.machines.length">
      <div
        v-if="missing"
        class="alert alert-warning d-flex flex-wrap align-items-center gap-2"
        role="alert"
      >
        <span class="flex-fill">{{ missing }}</span>
        <button
          type="button"
          class="btn btn-sm"
          @click="reload()"
        >
          {{ t('common.retry') }}
        </button>
      </div>

      <dl
        class="card row g-0 flex-row mb-3 p-2"
        data-test="stats"
      >
        <div
          v-for="stat in stats"
          :key="stat.label"
          class="col-4 col-sm p-2"
        >
          <dt class="fw-normal text-secondary small">
            {{ stat.label }}
          </dt>
          <dd
            class="mb-0"
            :class="[figureClass, stat.color]"
          >
            {{ stat.value }}
          </dd>
        </div>
        <div class="col-4 col-sm p-2">
          <dt class="fw-normal text-secondary small">
            {{ t('topology.traffic') }}
          </dt>
          <dd
            class="mb-0"
            :class="figureClass"
          >
            <TrafficRate :rate="totalRate" />
          </dd>
        </div>
      </dl>

      <EntityTabShell
        v-model="tab"
        :tabs="tabs"
      >
        <template #graph>
          <TopologyToolbar
            v-model:search="search"
            v-model:filter="filter"
          >
            {{ shownCount }}
          </TopologyToolbar>
          <p
            v-if="counts.unresolved"
            class="text-secondary small"
          >
            {{ t('topology.unresolvedNote', { count: counts.unresolved }, counts.unresolved) }}
            <button
              type="button"
              class="btn btn-link btn-sm p-0 text-decoration-none align-baseline"
              @click="tab = 'domains'"
            >
              {{ t('topology.seeDomains') }}
            </button>
          </p>
          <p
            v-if="inventoryLoading"
            class="text-secondary small d-flex align-items-center gap-2"
            role="status"
          >
            <span
              class="spinner-border spinner-border-sm"
              aria-hidden="true"
            />{{ t('topology.inventoryLoading') }}
          </p>
          <TopologyGraph
            :incomplete="inventoryLoading || inventoryFailed || configFailed"
            :machines="visibleMachines"
            :entries="topology.entries"
            :selected-id="node"
            @select="select"
          />
        </template>
        <template #cards>
          <TopologyToolbar
            v-model:search="search"
            v-model:filter="filter"
          >
            {{ shownCount }}
          </TopologyToolbar>
          <MachineCards
            :machines="visibleMachines"
            :traffic="traffic"
            :selected-id="node"
            @select="select"
          />
        </template>
        <template #domains>
          <TopologyToolbar
            v-model:search="search"
            search-only
          />
          <LoadingSkeleton
            v-if="inventoryLoading"
            variant="list"
          />
          <DomainList
            v-else
            :incomplete="inventoryFailed || configFailed"
            :domains="visibleDomains"
            :reset-key="search"
            :machines="topology.machines"
            @select="select"
          />
        </template>
        <template #config>
          <MapConfigPanel
            :editor="editor"
            :machines="topology.machines"
            :failed="configFailed"
            :detected="topology.detectedProxy"
            :incomplete="inventoryLoading || inventoryFailed"
            @retry="reloadConfig()"
          />
        </template>
      </EntityTabShell>
    </template>

    <MachineDrawer
      v-if="selected && tab !== 'config'"
      :key="selected.id"
      :machine="selected"
      :editor="editor"
      :traffic="traffic[selected.refId]"
      @close="node = ''"
    />
  </PageLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { onBeforeRouteLeave } from 'vue-router'
import { useMediaQuery } from '../../../composables/useMediaQuery'
import EntityTabShell, { type EntityTab } from '../../../components/EntityTabShell.vue'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import WsStatusBar from '../../../components/WsStatusBar.vue'
import { useConfirmDialog } from '../../../composables/useConfirmDialog'
import { useQueryParam } from '../../../shared/lib/useQueryParam'
import PageLayout from '../../../shared/ui/PageLayout.vue'
import DomainList from '../components/DomainList.vue'
import MachineCards from '../components/MachineCards.vue'
import MachineDrawer from '../components/MachineDrawer.vue'
import MapConfigPanel from '../components/MapConfigPanel.vue'
import TopologyGraph from '../components/TopologyGraph.vue'
import TopologyToolbar from '../components/TopologyToolbar.vue'
import TrafficRate from '../components/TrafficRate.vue'
import { useMapEditor } from '../lib/useMapEditor'
import { useTopology } from '../lib/useTopology'

const { t } = useI18n()
const {
  topology, traffic, totalRate, counts, visibleMachines, visibleDomains, search, filter, node, selected,
  loading, error, inventoryLoading, inventoryFailed, configLoading, configFailed, storedConfig, reload, reloadConfig, feed,
} = useTopology()
const editor = useMapEditor(storedConfig, reloadConfig)

const phone = useMediaQuery('(max-width: 575.98px)')
const figureClass = computed(() => (phone.value ? 'h4' : 'h3'))
const tab = useQueryParam('tab', 'graph', ['graph', 'cards', 'domains', 'config'] as const)
const tabs = computed<EntityTab[]>(() => [
  { key: 'graph', label: t('topology.tabGraph'), lazy: true },
  { key: 'cards', label: t('topology.tabCards'), lazy: true },
  { key: 'domains', label: t('topology.tabDomains'), lazy: true, badges: counts.value.unresolved ? [{ value: counts.value.unresolved, badgeClass: 'badge bg-warning-lt text-warning ms-1' }] : [] },
  { key: 'config', label: t('topology.tabConfig'), lazy: true },
])

const missing = computed(() => [
  inventoryFailed.value && t('topology.inventoryError'), configFailed.value && t('topology.configUnreadable'),
].filter(Boolean).join(' '))
// What was not read is not zero.
const known = (value: number, loading: boolean, failed: boolean): number | string => (loading ? '…' : failed ? '–' : value)
const stats = computed(() => [
  { label: t('topology.statMachines'), value: `${counts.value.up} / ${counts.value.machines}`, color: undefined },
  { label: t('topology.statDomains'), value: known(counts.value.domains, inventoryLoading.value || configLoading.value, inventoryFailed.value || configFailed.value), color: undefined },
  { label: t('topology.statPorts'), value: counts.value.publishedPorts, color: undefined },
  { label: t('topology.statDirect'), value: known(counts.value.direct, configLoading.value, configFailed.value), color: counts.value.direct ? 'text-orange' : undefined },
])
const shownCount = computed(() => t('topology.shown', { count: visibleMachines.value.length, total: topology.value.machines.length }, visibleMachines.value.length))

function select(id: string): void {
  node.value = node.value === id ? '' : id
}

const dialog = useConfirmDialog()
onBeforeRouteLeave(async () => {
  if (!editor.dirty.value) return true
  return dialog.confirm({ title: t('topology.leaveTitle'), message: t('topology.leaveMessage'), okLabel: t('topology.leave') })
})
// Closing or reloading the tab does not go through the router. Once signed out,
// nothing can be saved any more: no warning then.
function onBeforeUnload(event: BeforeUnloadEvent): void {
  if (editor.dirty.value && editor.editable.value) event.preventDefault()
}
onMounted(() => { window.addEventListener('beforeunload', onBeforeUnload) })
onBeforeUnmount(() => { window.removeEventListener('beforeunload', onBeforeUnload) })
</script>
