<template>
  <div class="card mb-4">
    <div class="card-header">
      <h3 class="card-title">
        {{ t('host.dockerContainersTitle') }} <span
          v-if="containers.length"
          class="d-none d-md-inline"
        >({{ containers.length }})</span>
      </h3>
    </div>
    <PhoneListHeader
      v-if="containers.length"
      :label="t('docker.containerCount', { count: containers.length }, containers.length)"
    >
      <SortSelect
        v-model:sort-key="sortKey"
        v-model:direction="sortDir"
        class="btn-sm"
        :options="sortOptions"
      />
    </PhoneListHeader>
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
            v-for="c in pagedContainers"
            :key="c.id"
            class="flex-row"
            role="row"
          >
            <td
              class="fw-semibold flex-fill overflow-hidden"
              role="cell"
            >
              <div class="d-flex align-items-center gap-2">
                <span
                  class="me-auto"
                  :class="{ 'text-break': isPhone }"
                >{{ c.name }}</span>
                <span
                  class="d-md-none flex-shrink-0"
                  :class="getEntityStateClass(c.state)"
                >{{ getEntityStateLabel(c.state) }}</span>
              </div>
              <div class="d-md-none small fw-normal text-secondary text-truncate">
                {{ c.image }}
              </div>
              <div class="d-md-none mt-1 fw-normal">
                <DockerContainerVersion
                  :tag="c.image_tag"
                  :version="containerVersion(c)"
                />
              </div>
            </td>
            <td
              class="d-none d-md-table-cell"
              role="cell"
            >
              <DockerComposeBadge :labels="c.labels" />
            </td>
            <td
              class="text-secondary d-none d-md-table-cell"
              role="cell"
            >
              {{ c.image }}
            </td>
            <td
              class="d-none d-md-table-cell"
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
              class="d-none d-md-table-cell"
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
              class="d-none d-md-table-cell"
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
              role="cell"
            >
              <RowActions
                :actions="actions(c)"
                :name="containerKey(c)"
              />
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
    <ListFooter
      v-bind="footer"
      @select="setPage"
      @more="nextPage"
    />
  </div>
</template>

<script setup lang="ts">
import { useMediaQuery } from '../../composables/useMediaQuery'
import { computed, ref, toRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconPlayerPlay, IconPlayerStop, IconRefresh, IconList } from '@tabler/icons-vue'
import DockerPortBadges from '../common/DockerPortBadges.vue'
import DockerComposeBadge from '../docker/DockerComposeBadge.vue'
import DockerVersionBadge from '../docker/DockerVersionBadge.vue'
import DockerContainerVersion from '../docker/DockerContainerVersion.vue'
import PhoneListHeader from '../../shared/ui/PhoneListHeader.vue'
import RowActions, { type RowAction } from '../../shared/ui/RowActions.vue'
import EmptyState from '../EmptyState.vue'
import SortableHeader from '../common/SortableHeader.vue'
import SortSelect from '../../shared/ui/SortSelect.vue'
import { useTableSort } from '../../composables/useTableSort'
import ListFooter from '../../shared/ui/ListFooter.vue'
import { usePagination } from '../../composables/usePagination'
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
// Break anywhere on a phone only: on a desktop it would squeeze the column.
const isPhone = useMediaQuery('(max-width: 767.98px)')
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

const { pagedItems: pagedContainers, footer, setPage, nextPage } = usePagination({
  items: sortedContainers,
  pageSize: 25,
  allFromTablet: true,
  resetOn: [sortKey, sortDir],
})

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

function actions(c: Container): RowAction[] {
  const busy = actionLoading.value[containerKey(c)]
  // One command at a time on a container: the others wait for the running one.
  const command = (key: 'start' | 'stop' | 'restart' | 'logs') => ({
    key,
    disabled: Boolean(busy),
    loading: busy === key,
    run: () => { void runAction(c, key) },
  })
  const list: (RowAction | false)[] = [
    ['exited', 'dead', 'created', 'paused'].includes(c.state || '')
      && { ...command('start'), label: t('docker.verbStart'), title: t('host.dockerStartTooltip'), ariaLabel: t('host.dockerStartAriaLabel'), icon: IconPlayerPlay, tone: 'success' },
    c.state === 'running'
      && { ...command('stop'), label: t('docker.verbStop'), title: t('host.dockerStopTooltip'), ariaLabel: t('host.dockerStopAriaLabel'), icon: IconPlayerStop, tone: 'danger' },
    c.state === 'running'
      && { ...command('restart'), label: t('docker.verbRestart'), title: t('host.dockerRestartTooltip'), ariaLabel: t('host.dockerRestartAriaLabel'), icon: IconRefresh, tone: 'warning' },
    { ...command('logs'), label: t('host.viewLogsTooltip'), ariaLabel: t('host.dockerViewLogsAriaLabel'), icon: IconList },
  ]
  return list.filter((action): action is RowAction => Boolean(action))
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
