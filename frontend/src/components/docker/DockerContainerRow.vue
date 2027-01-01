<template>
  <tr
    class="flex-row"
    :class="{ 'table-active': selected }"
    role="row"
  >
    <td
      v-if="canRunDocker"
      :class="{ 'd-none d-md-table-cell': !selecting }"
      role="cell"
    >
      <label class="form-check mb-0">
        <input
          class="form-check-input"
          type="checkbox"
          :checked="selected"
          :aria-label="t('docker.selectContainerAriaLabel', { name: container.name })"
          @change="emit('toggle-select', ($event.target as HTMLInputElement).checked)"
        >
      </label>
    </td>
    <td
      class="flex-fill overflow-hidden"
      role="cell"
    >
      <div class="d-flex align-items-center gap-2">
        <span
          class="fw-semibold me-auto"
          :class="isPhone ? 'text-break' : 'text-nowrap'"
        >{{ container.name }}</span>
        <span
          class="d-md-none flex-shrink-0"
          :class="getEntityStateClass(container.state)"
        >{{ getEntityStateLabel(container.state) }}</span>
      </div>
      <div class="d-md-none small text-secondary text-truncate">
        <router-link
          :to="`/hosts/${container.host_id}`"
          class="text-reset"
        >
          {{ container.hostname }}
        </router-link>
        · {{ container.image }}
      </div>
      <div class="d-md-none mt-1">
        <DockerContainerVersion
          :tag="container.image_tag"
          :version="version"
        />
      </div>
    </td>
    <td
      class="d-none d-md-table-cell"
      role="cell"
    >
      <router-link
        :to="`/hosts/${container.host_id}`"
        class="text-decoration-none"
      >
        {{ container.hostname }}
      </router-link>
    </td>
    <td
      v-if="showCompose"
      class="d-none d-md-table-cell"
      role="cell"
    >
      <DockerComposeBadge :labels="container.labels" />
    </td>
    <td
      class="small d-none d-md-table-cell"
      role="cell"
    >
      <div>{{ container.image }}</div>
      <div class="mt-1">
        <DockerContainerVersion
          :tag="container.image_tag"
          :version="version"
        />
      </div>
    </td>
    <td
      class="d-none d-md-table-cell"
      role="cell"
    >
      <span :class="getEntityStateClass(container.state)">{{ getEntityStateLabel(container.state) }}</span>
    </td>
    <td
      class="small d-none d-md-table-cell"
      role="cell"
    >
      <div
        v-if="hasExposedPorts || hasInternalPorts"
        class="d-flex flex-column gap-1"
      >
        <DockerPortBadges
          v-if="hasExposedPorts"
          :ports="ports"
          kind="exposed"
        />
        <DockerPortBadges
          v-if="hasInternalPorts"
          :ports="ports"
          kind="internal"
        />
      </div>
      <span
        v-else
        class="text-muted"
      >—</span>
    </td>
    <td
      class="text-secondary small font-monospace d-none d-md-table-cell"
      role="cell"
    >
      <template v-if="container.state === 'running' && ((container.net_rx_bytes ?? 0) > 0 || (container.net_tx_bytes ?? 0) > 0)">
        ↓ {{ formatBytes(container.net_rx_bytes) }} / ↑ {{ formatBytes(container.net_tx_bytes) }}
      </template>
      <span
        v-else
        class="text-muted"
      >—</span>
    </td>
    <td role="cell">
      <RowActions
        :actions="actions"
        :name="container.name"
      />
    </td>
  </tr>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconActivity, IconChevronRight, IconClipboard, IconList, IconPlayerPlay, IconRefresh, IconSearch, IconPlayerStop } from '@tabler/icons-vue'
import DockerPortBadges from '../common/DockerPortBadges.vue'
import DockerComposeBadge from './DockerComposeBadge.vue'
import DockerContainerVersion from './DockerContainerVersion.vue'
import RowActions, { type RowAction } from '../../shared/ui/RowActions.vue'
import { getEntityStateClass, getEntityStateLabel } from '../../utils/statusClasses'
import { getComposeInfo } from '../../utils/dockerCompose'
import { formatBytes as formatBytesShared } from '../../utils/formatters'
import type { DockerPortMapping } from '../../utils/dockerPorts'
import type { Container, VersionComparison } from '../../types/dockerContainersTab'
import { can } from '../../shared/auth'
import { useMediaQuery } from '../../composables/useMediaQuery'

const props = defineProps<{
  container: Container
  version: VersionComparison | null
  ports: DockerPortMapping[]
  showCompose?: boolean
  selected: boolean
  /** On a phone, the selection boxes only show while selecting. */
  selecting?: boolean
  canRunDocker: boolean
  /** In-flight lifecycle action for this container, if any. */
  actionLoading?: string | boolean | null
  trackerRunLoading: boolean
  trackerRunDisabled: boolean
  trackerRunTooltip: string
}>()

const emit = defineEmits<{
  (e: 'toggle-select', checked: boolean): void
  (e: 'action', action: 'start' | 'stop' | 'restart' | 'logs'): void
  (e: 'inspect'): void
  (e: 'open-tracker'): void
  (e: 'run-tracker'): void
  (e: 'track-image'): void
  (e: 'show-info'): void
}>()

const { t } = useI18n()
const isPhone = useMediaQuery('(max-width: 767.98px)')

const composeInfo = computed(() => getComposeInfo(props.container.labels))
const hasExposedPorts = computed(() => props.ports.some((p) => Boolean(p.hostPort)))
const hasInternalPorts = computed(() => props.ports.some((p) => Boolean(p.internalPort)))

const actions = computed<RowAction[]>(() => {
  const { container, version } = props
  const canRunTracker = version?.tracker_id && can('releases.run', { hostId: container.host_id })
  // One command at a time on a container: the others wait for the running one.
  const command = (key: 'start' | 'stop' | 'restart' | 'logs') => ({
    key,
    disabled: Boolean(props.actionLoading),
    loading: props.actionLoading === key,
    run: () => emit('action', key),
  })
  const list: (RowAction | false | null | undefined | '')[] = [
    props.canRunDocker && ['exited', 'dead', 'created', 'paused'].includes(container.state)
      && { ...command('start'), label: t('docker.verbStart'), ariaLabel: t('docker.startContainerAriaLabel'), icon: IconPlayerPlay, tone: 'success' },
    props.canRunDocker && container.state === 'running'
      && { ...command('stop'), label: t('docker.verbStop'), ariaLabel: t('docker.stopContainerTitle'), icon: IconPlayerStop, tone: 'danger' },
    props.canRunDocker && container.state === 'running'
      && { ...command('restart'), label: t('docker.verbRestart'), ariaLabel: t('docker.restartContainerTitle'), icon: IconRefresh, tone: 'warning' },
    props.canRunDocker
      && { ...command('logs'), label: t('docker.viewProjectLogsTooltip'), ariaLabel: t('docker.viewContainerLogsAriaLabel'), icon: IconList },
    { key: 'inspect', label: t('docker.inspectTooltip'), ariaLabel: t('docker.inspectContainerAriaLabel'), icon: IconSearch, run: () => emit('inspect') },
    version?.tracker_id && can('releases.manage')
      && { key: 'tracker', label: t('docker.viewVersionTrackingTooltip'), icon: IconChevronRight, run: () => emit('open-tracker') },
    canRunTracker && {
      key: 'run-tracker',
      label: t('docker.triggerTracker'),
      icon: IconPlayerPlay,
      tone: 'success',
      title: props.trackerRunTooltip,
      disabled: props.trackerRunDisabled,
      hint: props.trackerRunTooltip,
      loading: props.trackerRunLoading,
      run: () => emit('run-tracker'),
    },
    can('releases.manage')
      && { key: 'track', label: t('docker.trackUpdatesTooltip'), ariaLabel: t('docker.createTrackerAriaLabel'), icon: IconActivity, run: () => emit('track-image') },
    (composeInfo.value.project || Object.keys(container.labels || {}).length > 0) && {
      key: 'info',
      label: composeInfo.value.project ? t('docker.composeInfoLabelsTooltip') : t('docker.labelsOnlyTooltip'),
      icon: IconClipboard,
      run: () => emit('show-info'),
    },
  ]
  return list.filter((action): action is RowAction => Boolean(action))
})

function formatBytes(bytes: number | undefined): string {
  return formatBytesShared(bytes || 0)
}
</script>
