<template>
  <div class="card mb-4">
    <div class="card-header">
      <h3 class="card-title">
        {{ t('host.dockerContainersTitle') }} <span v-if="containers.length">({{ containers.length }})</span>
      </h3>
    </div>
    <div class="table-responsive scroll-table">
      <table class="table table-vcenter table-striped card-table">
        <thead>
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
        <tbody>
          <tr
            v-for="c in sortedContainers"
            :key="c.id"
          >
            <td class="fw-semibold">
              {{ c.name }}
            </td>
            <td>
              <DockerComposeBadge :labels="c.labels" />
            </td>
            <td class="text-secondary">
              {{ c.image }}
            </td>
            <td>
              <code>{{ c.image_tag }}</code>
              <template v-if="containerVersion(c)">
                <br>
                <span
                  v-if="containerVersion(c)?.status === 'up_to_date'"
                  class="badge bg-success-lt text-success mt-1"
                >{{ t('host.dockerUpToDate') }}</span>
                <span
                  v-else-if="containerVersion(c)?.status === 'update_available'"
                  class="badge bg-warning-lt text-warning mt-1"
                  :title="t('host.dockerLatestVersionTitle', { version: containerVersion(c)?.latest_version })"
                >{{ t('host.dockerUpdateAvailable') }}</span>
                <span
                  v-else
                  class="badge bg-secondary-lt text-secondary mt-1"
                  :title="unknownVersionTitle(containerVersion(c))"
                >{{ t('host.dockerVersionUnknown') }}</span>
              </template>
            </td>
            <td>
              <code v-if="containerVersion(c)?.running_version">{{ containerVersion(c)?.running_version }}</code>
              <span
                v-else
                class="text-muted"
              >—</span>
            </td>
            <td>
              <span :class="getEntityStateClass(c.state)">
                {{ getEntityStateLabel(c.state) }}
              </span>
            </td>
            <td class="text-secondary small">
              {{ c.status }}
            </td>
            <td>
              <DockerPortBadges
                :ports="normalizedPortsForContainer(c)"
                kind="internal"
              />
            </td>
            <td>
              <DockerPortBadges
                :ports="normalizedPortsForContainer(c)"
                kind="exposed"
              />
            </td>
            <td
              v-if="canRun"
              class="text-end text-nowrap"
            >
              <div class="d-flex align-items-center justify-content-end gap-1">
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
          <tr v-if="!containers.length">
            <td :colspan="canRun ? 10 : 9">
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
import EmptyState from '../EmptyState.vue'
import SortableHeader from '../common/SortableHeader.vue'
import { useTableSort } from '../../composables/useTableSort'
import { useDockerContainerPorts } from '../../composables/useDockerContainerPorts'
import { useConfirmDialog } from '../../composables/useConfirmDialog'
import { addToast } from '../../composables/useGlobalToast'
import apiClient, { getApiErrorMessage } from '../../api'
import type { VersionComparisonStatus } from '../../types/docker'
import { getEntityStateClass, getEntityStateLabel } from '../../utils/statusClasses'

interface Container {
  id: string
  name?: string
  image: string
  image_tag?: string
  state?: string
  status?: string
  labels?: Record<string, string>
  [key: string]: unknown
}

interface VersionComparison {
  docker_image: string
  image_tag?: string
  tracker_id?: string
  custom_task_id?: string
  status?: VersionComparisonStatus
  is_up_to_date?: boolean
  running_version?: string
  latest_version?: string
  update_confirmed?: boolean
  last_error?: string
}

const props = withDefaults(defineProps<{
  hostId: string | number
  containers?: Container[]
  versionComparisons?: VersionComparison[]
  canRun?: boolean
}>(), {
  containers: () => [],
  versionComparisons: () => [],
  canRun: false,
})

const emit = defineEmits<{
  (e: 'open-command', payload: Record<string, unknown>): void
  (e: 'history-changed'): void
}>()

const { t } = useI18n()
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

// This tab is already host-scoped, so rows are keyed by image[+tag] only.
// Ambient rows (one per image+tag group) carry image_tag and win over the
// tag-agnostic tracker row, which stays reachable as the fallback.
const versionMap = computed<Record<string, VersionComparison>>(() => {
  const map: Record<string, VersionComparison> = {}
  for (const vc of props.versionComparisons) {
    if (vc.image_tag) map[`${vc.docker_image}|${vc.image_tag}`] = vc
    else map[vc.docker_image] = vc
  }
  return map
})

function containerVersion(container: Container): VersionComparison | null {
  return versionMap.value[`${container.image}|${container.image_tag || 'latest'}`] ||
         versionMap.value[container.image] ||
         versionMap.value[`${container.image}:${container.image_tag}`] ||
         null
}

// The ambient engine records why it couldn't classify an image — surface it
// instead of leaving "Version inconnue" unexplained.
function unknownVersionTitle(vc: VersionComparison | null | undefined): string {
  return vc?.last_error || t('host.dockerNoVersionInfo')
}

function containerKey(container: Container): string {
  return container.name || container.id
}

async function runAction(container: Container, action: string): Promise<void> {
  const name = containerKey(container)
  if (actionLoading.value[name]) return

  if (action === 'stop' || action === 'restart') {
    const ok = await dialog.confirm({
      title: action === 'stop' ? t('host.dockerStopConfirmTitle') : t('host.dockerRestartConfirmTitle'),
      message: t('host.dockerConfirmMessage', {
        action: action === 'stop' ? t('host.dockerStopActionVerb') : t('host.dockerRestartActionVerb'),
        name,
      }),
      variant: 'warning',
    })
    if (!ok) return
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
