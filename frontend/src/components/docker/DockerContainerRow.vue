<template>
  <tr
    class="flex-row flex-wrap"
    :class="{ 'table-active': selected }"
    role="row"
  >
    <td
      v-if="canRunDocker"
      class="col-auto col-md-auto order-first"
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
      class="fw-semibold text-nowrap flex-fill order-first"
      role="cell"
    >
      {{ container.name }}
    </td>
    <td
      class="col-4 col-md-auto"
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
      class="small col-8 col-md-auto"
      role="cell"
    >
      <div>{{ container.image }}</div>
      <div class="mt-1 d-flex align-items-center gap-1 flex-wrap">
        <code>{{ version?.running_version || container.image_tag }}</code>
        <span
          v-if="version && !version.running_version && version.running_built_at"
          class="text-secondary text-nowrap"
        >{{ builtOn(version.running_built_at) }}</span>
        <DockerVersionBadge
          v-if="version"
          :version="version"
        />
      </div>
    </td>
    <td
      class="flex-fill text-end text-md-start order-first"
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
    <td
      class="text-md-end col-12 col-md-auto"
      role="cell"
    >
      <div class="d-flex align-items-center justify-content-md-end gap-1 flex-wrap flex-md-nowrap">
        <template v-if="canRunDocker">
          <button
            v-if="['exited', 'dead', 'created', 'paused'].includes(container.state)"
            type="button"
            :disabled="!!actionLoading"
            class="btn btn-icon btn-sm btn-ghost-success"
            :title="t('docker.verbStart')"
            :aria-label="t('docker.startContainerAriaLabel')"
            @click="emit('action', 'start')"
          >
            <span
              v-if="actionLoading === 'start'"
              class="spinner-border spinner-border-sm"
            />
            <IconPlayerPlay
              v-else
              :size="16"
              class="icon icon-sm"
            />
          </button>
          <button
            v-if="container.state === 'running'"
            type="button"
            :disabled="!!actionLoading"
            class="btn btn-icon btn-sm btn-ghost-danger"
            :title="t('docker.verbStop')"
            :aria-label="t('docker.stopContainerTitle')"
            @click="emit('action', 'stop')"
          >
            <span
              v-if="actionLoading === 'stop'"
              class="spinner-border spinner-border-sm"
            />
            <IconPlayerStop
              v-else
              :size="16"
              class="icon icon-sm"
            />
          </button>
          <button
            v-if="container.state === 'running'"
            type="button"
            :disabled="!!actionLoading"
            class="btn btn-icon btn-sm btn-ghost-warning"
            :title="t('docker.verbRestart')"
            :aria-label="t('docker.restartContainerTitle')"
            @click="emit('action', 'restart')"
          >
            <span
              v-if="actionLoading === 'restart'"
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
            :disabled="!!actionLoading"
            class="btn btn-icon btn-sm btn-ghost-secondary"
            :title="t('docker.viewProjectLogsTooltip')"
            :aria-label="t('docker.viewContainerLogsAriaLabel')"
            @click="emit('action', 'logs')"
          >
            <span
              v-if="actionLoading === 'logs'"
              class="spinner-border spinner-border-sm"
            />
            <IconList
              v-else
              :size="16"
              class="icon icon-sm"
            />
          </button>
        </template>
        <button
          type="button"
          class="btn btn-icon btn-sm btn-ghost-secondary"
          :title="t('docker.inspectTooltip')"
          :aria-label="t('docker.inspectContainerAriaLabel')"
          @click="emit('inspect')"
        >
          <IconSearch
            :size="16"
            class="icon icon-sm"
          />
        </button>
        <button
          v-if="version?.tracker_id && can('releases.manage')"
          type="button"
          class="btn btn-icon btn-sm btn-ghost-secondary"
          :class="{ 'd-none d-md-inline-flex': !moreOpen }"
          :title="t('docker.viewVersionTrackingTooltip')"
          :aria-label="t('docker.viewVersionTrackingTooltip')"
          @click="emit('open-tracker')"
        >
          <IconChevronRight
            :size="16"
            class="icon icon-sm"
          />
        </button>
        <button
          v-if="version?.tracker_id && can('releases.run', { hostId: container.host_id })"
          type="button"
          :disabled="trackerRunDisabled"
          class="btn btn-icon btn-sm btn-ghost-success"
          :class="{ 'd-none d-md-inline-flex': !moreOpen }"
          :title="trackerRunTooltip"
          :aria-label="t('docker.triggerTracker')"
          @click="emit('run-tracker')"
        >
          <span
            v-if="trackerRunLoading"
            class="spinner-border spinner-border-sm"
          />
          <IconPlayerPlay
            v-else
            :size="16"
            class="icon icon-sm"
          />
        </button>
        <div
          v-if="version?.tracker_id && trackerRunDisabled && moreOpen && can('releases.run', { hostId: container.host_id })"
          class="w-100 small text-secondary text-wrap d-md-none"
        >
          {{ trackerRunTooltip }}
        </div>
        <button
          v-if="can('releases.manage')"
          type="button"
          class="btn btn-icon btn-sm btn-ghost-secondary"
          :class="{ 'd-none d-md-inline-flex': !moreOpen }"
          :title="t('docker.trackUpdatesTooltip')"
          :aria-label="t('docker.createTrackerAriaLabel')"
          @click="emit('track-image')"
        >
          <IconActivity
            :size="16"
            class="icon icon-sm"
          />
        </button>
        <button
          v-if="composeInfo.project || Object.keys(container.labels || {}).length > 0"
          type="button"
          class="btn btn-sm btn-ghost-secondary"
          :class="{ 'd-none d-md-inline-flex': !moreOpen }"
          :title="composeInfo.project ? t('docker.composeInfoLabelsTooltip') : t('docker.labelsOnlyTooltip')"
          @click="emit('show-info')"
        >
          <IconClipboard
            :size="16"
            class="icon icon-sm"
          />
        </button>
        <button
          v-if="hasMoreActions"
          type="button"
          class="btn btn-icon btn-sm btn-ghost-secondary d-md-none"
          :title="t('docker.moreActions')"
          :aria-label="t('docker.moreActions')"
          :aria-expanded="moreOpen"
          data-test="more-actions"
          @click="moreOpen = !moreOpen"
        >
          <IconDots
            :size="16"
            class="icon icon-sm"
          />
        </button>
      </div>
    </td>
  </tr>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconActivity, IconChevronRight, IconClipboard, IconDots, IconList, IconPlayerPlay, IconRefresh, IconSearch, IconPlayerStop } from '@tabler/icons-vue'
import DockerPortBadges from '../common/DockerPortBadges.vue'
import DockerComposeBadge from './DockerComposeBadge.vue'
import DockerVersionBadge from './DockerVersionBadge.vue'
import { useImageVersionLabels } from '../../composables/useImageVersion'
import { getEntityStateClass, getEntityStateLabel } from '../../utils/statusClasses'
import { getComposeInfo } from '../../utils/dockerCompose'
import { formatBytes as formatBytesShared } from '../../utils/formatters'
import type { DockerPortMapping } from '../../utils/dockerPorts'
import type { Container, VersionComparison } from '../../types/dockerContainersTab'
import { can } from '../../shared/auth'

const props = defineProps<{
  container: Container
  version: VersionComparison | null
  ports: DockerPortMapping[]
  showCompose?: boolean
  selected: boolean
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
const { builtOn } = useImageVersionLabels()

const composeInfo = computed(() => getComposeInfo(props.container.labels))
const hasExposedPorts = computed(() => props.ports.some((p) => Boolean(p.hostPort)))
const hasInternalPorts = computed(() => props.ports.some((p) => Boolean(p.internalPort)))

// On a phone the secondary actions stay behind a button, so the row keeps to one line.
const moreOpen = ref(false)
const hasMoreActions = computed(() =>
  can('releases.manage')
  || Boolean(props.version?.tracker_id && can('releases.run', { hostId: props.container.host_id }))
  || Object.keys(props.container.labels || {}).length > 0,
)

function formatBytes(bytes: number | undefined): string {
  return formatBytesShared(bytes || 0)
}
</script>
