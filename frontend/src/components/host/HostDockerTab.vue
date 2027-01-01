<template>
  <div class="card mb-4">
    <div class="card-header">
      <h3 class="card-title">
        {{ t('host.dockerContainersTitle') }} <span v-if="containers.length">({{ containers.length }})</span>
      </h3>
    </div>
    <div
      v-if="containers.length"
      class="d-md-none d-flex flex-wrap align-items-center justify-content-between gap-2 p-3 border-bottom"
    >
      <SortSelect
        v-model:sort-key="sortKey"
        v-model:direction="sortDir"
        :options="sortOptions"
      />
    </div>
    <div class="table-responsive scroll-table">
      <table
        class="table table-vcenter table-striped card-table table-mobile-md"
        role="table"
      >
        <thead class="sticky-md-top">
          <tr>
            <th>
              <SortableHeader
                :label="t('host.nameColumn')"
                :active="sortKey === 'name'"
                :direction="sortDir"
                @toggle="toggleSort('name')"
              />
            </th>
            <th>{{ t('host.dockerComposeColumn') }}</th>
            <th>
              <SortableHeader
                :label="t('host.dockerImageColumn')"
                :active="sortKey === 'image'"
                :direction="sortDir"
                @toggle="toggleSort('image')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('host.dockerTagColumn')"
                :active="sortKey === 'image_tag'"
                :direction="sortDir"
                @toggle="toggleSort('image_tag')"
              />
            </th>
            <th>{{ t('host.dockerRunningVersionColumn') }}</th>
            <th>
              <SortableHeader
                :label="t('host.dockerStateColumn')"
                :active="sortKey === 'state'"
                :direction="sortDir"
                @toggle="toggleSort('state')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('host.dockerRawStatusColumn')"
                :active="sortKey === 'status'"
                :direction="sortDir"
                @toggle="toggleSort('status')"
              />
            </th>
            <th>{{ t('host.dockerInternalPortColumn') }}</th>
            <th>{{ t('host.dockerExposedPortColumn') }}</th>
            <th v-if="canRun" />
          </tr>
        </thead>
        <tbody role="rowgroup">
          <tr
            v-for="c in sortedContainers"
            :key="c.id"
            class="flex-row flex-wrap"
            role="row"
          >
            <td
              class="fw-semibold flex-fill order-first"
              role="cell"
            >
              {{ c.name }}
            </td>
            <td
              class="d-none d-md-table-cell"
              role="cell"
            >
              <DockerComposeBadge :labels="c.labels" />
            </td>
            <td
              class="text-secondary col-12 col-md-auto"
              role="cell"
            >
              {{ c.image }}
            </td>
            <td
              class="flex-fill"
              role="cell"
            >
              <code>{{ c.image_tag }}</code>
              <template v-if="containerVersion(c)">
                <br class="d-none d-md-inline">
                <DockerVersionBadge
                  :version="containerVersion(c)!"
                  class="mt-1"
                />
              </template>
            </td>
            <td
              class="flex-fill"
              :class="{ 'd-none d-md-table-cell': !containerVersion(c)?.running_version && !containerVersion(c)?.running_built_at }"
              :data-label="containerVersion(c)?.running_version ? t('host.dockerRunningVersionColumn') : undefined"
              role="cell"
            >
              <code v-if="containerVersion(c)?.running_version">{{ containerVersion(c)?.running_version }}</code>
              <span
                v-else-if="containerVersion(c)?.running_built_at"
                class="text-secondary small"
              >{{ builtOn(containerVersion(c)?.running_built_at) }}</span>
              <span
                v-else
                class="text-muted"
              >—</span>
            </td>
            <td
              class="flex-fill text-end text-md-start order-first"
              role="cell"
            >
              <span :class="getEntityStateClass(c.state)">
                {{ getEntityStateLabel(c.state) }}
              </span>
            </td>
            <td
              class="text-secondary small d-none d-md-table-cell"
              role="cell"
            >
              {{ c.status }}
            </td>
            <td
              class="d-none d-md-table-cell"
              role="cell"
            >
              <DockerPortBadges
                :ports="normalizedPortsForContainer(c)"
                kind="internal"
              />
            </td>
            <td
              class="d-none d-md-table-cell"
              role="cell"
            >
              <DockerPortBadges
                :ports="normalizedPortsForContainer(c)"
                kind="exposed"
              />
            </td>
            <td
              v-if="canRun"
              class="text-md-end text-nowrap col-12 col-md-auto"
              role="cell"
            >
              <div class="d-flex align-items-center justify-content-md-end gap-1 flex-wrap flex-md-nowrap">
                <button
                  v-if="['exited', 'dead', 'created', 'paused'].includes(c.state || '')"
                  type="button"
                  :disabled="!!actionLoading[containerKey(c)]"
                  class="btn btn-icon btn-sm btn-ghost-success"
                  :title="t('host.dockerStartTooltip')"
                  :aria-label="t('host.dockerStartAriaLabel')"
                  @click="runAction(c, 'start')"
                >
                  <span
                    v-if="actionLoading[containerKey(c)] === 'start'"
                    class="spinner-border spinner-border-sm"
                  />
                  <IconPlayerPlay
                    v-else
                    :size="16"
                    class="icon icon-sm"
                  />
                </button>
                <button
                  v-if="c.state === 'running'"
                  type="button"
                  :disabled="!!actionLoading[containerKey(c)]"
                  class="btn btn-icon btn-sm btn-ghost-danger"
                  :title="t('host.dockerStopTooltip')"
                  :aria-label="t('host.dockerStopAriaLabel')"
                  @click="runAction(c, 'stop')"
                >
                  <span
                    v-if="actionLoading[containerKey(c)] === 'stop'"
                    class="spinner-border spinner-border-sm"
                  />
                  <IconPlayerStop
                    v-else
                    :size="16"
                    class="icon icon-sm"
                  />
                </button>
                <button
                  v-if="c.state === 'running'"
                  type="button"
                  :disabled="!!actionLoading[containerKey(c)]"
                  class="btn btn-icon btn-sm btn-ghost-warning"
                  :title="t('host.dockerRestartTooltip')"
                  :aria-label="t('host.dockerRestartAriaLabel')"
                  @click="runAction(c, 'restart')"
                >
                  <span
                    v-if="actionLoading[containerKey(c)] === 'restart'"
                    class="spinner-border spinner-border-sm"
                  />
                  <IconRefresh
                    v-else
                    :size="16"
                    class="icon icon-sm"
                  />
                </button>
                <button
                  type="button"
                  :disabled="!!actionLoading[containerKey(c)]"
                  class="btn btn-icon btn-sm btn-ghost-secondary"
                  :title="t('host.viewLogsTooltip')"
                  :aria-label="t('host.dockerViewLogsAriaLabel')"
                  @click="runAction(c, 'logs')"
                >
                  <span
                    v-if="actionLoading[containerKey(c)] === 'logs'"
                    class="spinner-border spinner-border-sm"
                  />
                  <IconList
                    v-else
                    :size="16"
                    class="icon icon-sm"
                  />
                </button>
              </div>
            </td>
          </tr>
          <tr
            v-if="!containers.length"
            role="row"
          >
            <td
              :colspan="canRun ? 10 : 9"
              role="cell"
            >
              <EmptyState :title="t('host.dockerNoContainersTitle')" />
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, toRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconPlayerPlay, IconPlayerStop, IconRefresh, IconList } from '@tabler/icons-vue'
import DockerPortBadges from '../common/DockerPortBadges.vue'
import DockerComposeBadge from '../docker/DockerComposeBadge.vue'
import DockerVersionBadge from '../docker/DockerVersionBadge.vue'
import EmptyState from '../EmptyState.vue'
import SortableHeader from '../common/SortableHeader.vue'
import SortSelect from '../../shared/ui/SortSelect.vue'
import { useTableSort } from '../../composables/useTableSort'
import { useDockerContainerPorts } from '../../composables/useDockerContainerPorts'
import { useConfirmDialog } from '../../composables/useConfirmDialog'
import { addToast } from '../../composables/useGlobalToast'
import apiClient, { getApiErrorMessage } from '../../api'
import { offlineCommandNotice } from '../../utils/offlineNotice'
import { findVersion, indexVersions, useImageVersionLabels } from '../../composables/useImageVersion'
import type { VersionComparison } from '../../types/dockerContainersTab'
import { getEntityStateClass, getEntityStateLabel } from '../../utils/statusClasses'

interface Container {
  id: string
  name?: string
  image: string
  image_tag?: string
  image_digest?: string
  state?: string
  status?: string
  labels?: Record<string, string>
  [key: string]: unknown
}

const props = withDefaults(defineProps<{
  hostId: string | number
  containers?: Container[]
  versionComparisons?: VersionComparison[]
  canRun?: boolean
  // Name of the host when it does not answer.
  offlineHost?: string
}>(), {
  containers: () => [],
  versionComparisons: () => [],
  canRun: false,
  offlineHost: '',
})

const emit = defineEmits<{
  (e: 'open-command', payload: Record<string, unknown>): void
  (e: 'history-changed'): void
}>()

const { t } = useI18n()
const { builtOn } = useImageVersionLabels()
const dialog = useConfirmDialog()
const actionLoading = ref<Record<string, string | null>>({})

const { normalizedPortsForContainer } = useDockerContainerPorts(toRef(props, 'containers'))

const { sortKey, sortDir, toggleSort, sortedItems: sortedContainers } = useTableSort(
  () => props.containers,
  'name',
  {
    name: (c) => c.name ?? '',
    image: (c) => c.image ?? '',
    image_tag: (c) => c.image_tag ?? '',
    state: (c) => c.state ?? '',
    status: (c) => c.status ?? '',
  },
)

const sortOptions = computed(() => [
  { key: 'name' as const, label: t('host.nameColumn') },
  { key: 'image' as const, label: t('host.dockerImageColumn') },
  { key: 'image_tag' as const, label: t('host.dockerTagColumn') },
  { key: 'state' as const, label: t('host.dockerStateColumn') },
  { key: 'status' as const, label: t('host.dockerRawStatusColumn') },
])

// This tab already shows a single host.
const versionMap = computed(() => indexVersions(props.versionComparisons, true))

function containerVersion(container: Container): VersionComparison | null {
  return findVersion(versionMap.value, container, true)
}

function containerKey(container: Container): string {
  return container.name || container.id
}

async function runAction(container: Container, action: string): Promise<void> {
  const name = containerKey(container)
  if (actionLoading.value[name]) return

  const notice = offlineCommandNotice(props.offlineHost ? [props.offlineHost] : [])
  if (action === 'stop' || action === 'restart') {
    const message = t('host.dockerConfirmMessage', {
      action: action === 'stop' ? t('host.dockerStopActionVerb') : t('host.dockerRestartActionVerb'),
      name,
    })
    const ok = await dialog.confirm({
      title: action === 'stop' ? t('host.dockerStopConfirmTitle') : t('host.dockerRestartConfirmTitle'),
      message: notice ? `${message}\n\n${notice}` : message,
      variant: 'warning',
    })
    if (!ok) return
  } else if (notice) {
    if (!(await dialog.confirm({ title: name, message: notice, variant: 'warning' }))) return
  }

  actionLoading.value = { ...actionLoading.value, [name]: action }
  try {
    const res = await apiClient.sendDockerCommand(String(props.hostId), name, action)
    emit('open-command', {
      id: res.data.command_id,
      module: 'docker',
      action,
      target: name,
      status: 'pending',
      output: '',
    })
    emit('history-changed')
  } catch (e: unknown) {
    addToast(getApiErrorMessage(e, t('host.dockerErrorToast')), 'error', 6000)
  } finally {
    actionLoading.value = { ...actionLoading.value, [name]: null }
  }
}
</script>
