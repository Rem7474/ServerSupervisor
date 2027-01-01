<template>
  <div class="card">
    <div
      class="card-header dashboard-docker-header cursor-pointer"
      role="button"
      tabindex="0"
      :aria-expanded="isOpen"
      :aria-controls="panelId"
      @click="toggle"
      @keydown.enter.prevent="toggle"
      @keydown.space.prevent="toggle"
    >
      <h3 class="card-title d-flex flex-wrap align-items-center gap-2">
        {{ t('dashboard.dockerVersionsTitle') }}
        <span
          v-if="outdatedCount > 0"
          class="badge bg-warning-lt text-warning"
        >{{ t('dashboard.outdatedBadge', outdatedCount) }}</span>
        <component
          :is="isOpen ? IconChevronUp : IconChevronDown"
          :size="16"
          class="ms-auto flex-shrink-0"
        />
      </h3>
      <div
        v-if="can('webhooks.manage')"
        class="card-options text-secondary small gap-1 d-none d-sm-flex"
      >
        <span>{{ t('dashboard.trackedVia') }}</span>
        <router-link
          to="/git-webhooks"
          @click.stop
        >
          {{ t('nav.sections.automation.items.gitAutomation') }}
        </router-link>
      </div>
    </div>
    <div
      v-show="isOpen"
      :id="panelId"
      class="table-responsive scroll-table"
    >
      <table class="table table-vcenter card-table table-mobile-md">
        <thead class="sticky-md-top">
          <tr>
            <th>Image</th>
            <th>{{ t('dashboard.hostColumn') }}</th>
            <th>{{ t('dashboard.containersColumn') }}</th>
            <th>{{ t('dashboard.runningColumn') }}</th>
            <th>{{ t('dashboard.latestVersionColumn') }}</th>
            <th>{{ t('common.status') }}</th>
            <th>{{ t('common.task') }}</th>
            <th class="text-end">
              Actions
            </th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="v in versions"
            :key="[v.host_id, v.docker_image, v.image_tag, v.image_digest, v.tracker_id].join('|')"
            class="flex-row"
            :class="{ 'is-outdated order-first order-md-0': v.status === 'update_available' }"
          >
            <td class="fw-semibold text-break flex-fill overflow-hidden">
              <div class="d-flex flex-wrap align-items-center gap-1">
                <span>{{ v.docker_image }}</span>
                <code
                  v-if="v.image_tag"
                  class="fw-normal"
                >{{ v.image_tag }}</code>
              </div>
              <div class="d-md-none d-flex align-items-center gap-2 my-1 small fw-normal text-secondary">
                <DockerVersionBadge :version="v" />
                <span class="text-truncate">{{ v.hostname }}</span>
              </div>
              <div class="d-md-none d-flex flex-wrap column-gap-3 small fw-normal">
                <span>
                  <span class="text-secondary me-1">{{ t('dashboard.runningColumn') }}</span>
                  {{ v.running_version || builtOn(v.running_built_at) || t('dashboard.unknownVersion') }}
                </span>
                <span>
                  <span class="text-secondary me-1">{{ t('dashboard.latestVersionColumn') }}</span>
                  <a
                    v-if="v.release_url && v.latest_version"
                    :href="v.release_url"
                    target="_blank"
                    rel="noopener noreferrer"
                    class="link-primary"
                  >{{ v.latest_version }}</a>
                  <template v-else>{{ v.latest_version || builtOn(v.latest_built_at) || '—' }}</template>
                </span>
              </div>
            </td>
            <td class="text-secondary text-nowrap d-none d-md-table-cell">
              {{ v.hostname }}
            </td>
            <td class="d-none d-md-table-cell">
              <span
                v-if="(v.container_count ?? 0) > 0"
                class="badge bg-azure-lt text-azure"
                :title="t('dashboard.containersUsingImage', v.container_count ?? 0)"
              >{{ v.container_count }}</span>
              <span
                v-else
                class="text-secondary small"
              >—</span>
            </td>
            <td class="d-none d-md-table-cell">
              <code v-if="v.running_version">{{ v.running_version }}</code><span
                v-else
                class="text-secondary small"
              >{{ builtOn(v.running_built_at) || t('dashboard.unknownVersion') }}</span>
            </td>
            <td class="d-none d-md-table-cell">
              <a
                v-if="v.release_url && v.latest_version"
                :href="v.release_url"
                target="_blank"
                rel="noopener noreferrer"
                class="link-primary"
              >{{ v.latest_version }}</a>
              <span v-else-if="v.latest_version">{{ v.latest_version }}</span>
              <span
                v-else
                class="text-secondary small"
              >{{ builtOn(v.latest_built_at) || '—' }}</span>
            </td>
            <td class="d-none d-md-table-cell">
              <DockerVersionBadge :version="v" />
            </td>
            <td class="d-none d-md-table-cell">
              <span
                v-if="v.custom_task_id"
                class="badge bg-success-lt text-success"
                :title="t('dashboard.deploymentConfiguredTooltip')"
              >{{ t('dashboard.deploymentBadge') }}</span>
              <span
                v-else-if="v.tracker_id"
                class="badge bg-warning-lt text-warning"
                :title="t('dashboard.monitoringConfiguredTooltip')"
              >{{ t('dashboard.monitoringBadge') }}</span>
              <span
                v-else
                class="badge bg-secondary-lt text-secondary"
                :title="t('dashboard.noTrackerTooltip')"
              >{{ t('dashboard.notTrackedBadge') }}</span>
            </td>
            <td class="text-md-end">
              <RowActions
                v-if="isPhone"
                :actions="phoneActions(v)"
                :name="v.docker_image"
              />
              <div
                v-else
                class="btn-list justify-content-md-end flex-wrap flex-md-nowrap"
              >
                <router-link
                  v-if="v.tracker_id"
                  :to="`/release-trackers/${v.tracker_id}`"
                  class="btn btn-sm"
                  :title="t('dashboard.viewTrackerTooltip')"
                >
                  {{ t('dashboard.viewTracker') }}
                </router-link>
                <button
                  v-if="v.tracker_id"
                  type="button"
                  class="btn btn-sm btn-ghost-success docker-run"
                  :disabled="isRunDisabled(v)"
                  :title="runTooltip(v)"
                  :aria-label="t('dashboard.triggerTrackerAriaLabel')"
                  @click="runTracker(v)"
                >
                  <span
                    v-if="runningIds[v.tracker_id]"
                    class="spinner-border spinner-border-sm"
                  />
                  <IconPlayerPlay
                    v-else
                    :size="14"
                    class="icon"
                  />
                </button>
              </div>
            </td>
          </tr>
          <tr v-if="versions.length === 0">
            <td colspan="8">
              <EmptyState
                :title="t('dashboard.noTrackersConfigured')"
                :subtitle="t('dashboard.noTrackersSubtitle')"
                :cta-label="can('webhooks.manage') ? t('nav.sections.automation.items.gitAutomation') : ''"
                cta-to="/git-webhooks"
              />
            </td>
          </tr>
        </tbody>
      </table>
      <div
        v-if="feedback"
        class="alert alert-dismissible m-3 mb-0 py-2"
        :class="feedbackIsError ? 'alert-danger' : 'alert-success'"
        role="status"
      >
        {{ feedback }}
        <button
          type="button"
          class="btn-close"
          :aria-label="t('common.close')"
          @click="dismissFeedback"
        />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { IconChevronDown, IconChevronRight, IconChevronUp, IconPlayerPlay } from '@tabler/icons-vue'
import apiClient from '../../api'
import EmptyState from '../EmptyState.vue'
import DockerVersionBadge from '../docker/DockerVersionBadge.vue'
import RowActions, { type RowAction } from '../../shared/ui/RowActions.vue'
import { useMediaQuery } from '../../composables/useMediaQuery'
import { useImageVersionLabels } from '../../composables/useImageVersion'
import type { VersionComparison } from '../../types/dockerContainersTab'
import { getApiErrorMessage } from '../../api/client'
import { can } from '../../shared/auth'

interface DockerVersion extends VersionComparison {
  host_id: string
  hostname?: string
  container_count?: number
  release_url?: string
  custom_task_id?: string
}

const props = withDefaults(defineProps<{
  versions?: DockerVersion[]
}>(), {
  versions: () => [],
})

const { t } = useI18n()
const { builtOn } = useImageVersionLabels()
const router = useRouter()
const isPhone = useMediaQuery('(max-width: 767.98px)')

const isOpen = ref(false)
const panelId = 'dashboard-docker-versions-panel'
const runningIds = ref<Record<string, boolean>>({})
const feedback = ref('')
const feedbackIsError = ref(false)
const FEEDBACK_TIMEOUT_MS = 6000
let feedbackTimer: ReturnType<typeof setTimeout> | null = null

function showFeedback(message: string, isError = false): void {
  if (feedbackTimer) clearTimeout(feedbackTimer)
  feedback.value = message
  feedbackIsError.value = isError
  feedbackTimer = setTimeout(() => {
    feedback.value = ''
    feedbackTimer = null
  }, FEEDBACK_TIMEOUT_MS)
}

function dismissFeedback(): void {
  if (feedbackTimer) {
    clearTimeout(feedbackTimer)
    feedbackTimer = null
  }
  feedback.value = ''
}

onUnmounted(() => {
  if (feedbackTimer) clearTimeout(feedbackTimer)
})

const outdatedCount = computed(() =>
  props.versions.filter(v => v.status === 'update_available').length
)

const canRunTracker = (v: DockerVersion) => can('releases.run', { hostId: v.host_id })

function toggle() {
  isOpen.value = !isOpen.value
}

function hasManualData(v: DockerVersion): boolean {
  return !!(v.latest_version && String(v.latest_version).trim())
}

function isRunDisabled(v: DockerVersion): boolean {
  if (!canRunTracker(v)) return true
  if (!v?.tracker_id) return true
  if (!hasManualData(v)) return true
  return !!runningIds.value[v.tracker_id]
}

function runTooltip(v: DockerVersion): string {
  if (!canRunTracker(v)) return t('dashboard.adminOperatorOnly')
  if (!hasManualData(v)) return t('dashboard.waitForFirstCheck')
  return t('dashboard.triggerNow')
}

function phoneActions(v: DockerVersion): RowAction[] {
  const id = v.tracker_id
  if (!id) return []
  return [
    { key: 'view', label: t('dashboard.viewTracker'), icon: IconChevronRight, run: () => { router.push(`/release-trackers/${id}`) } },
    {
      key: 'run',
      label: t('dashboard.triggerNow'),
      icon: IconPlayerPlay,
      tone: 'success',
      disabled: isRunDisabled(v),
      hint: runTooltip(v),
      loading: runningIds.value[id],
      run: () => { void runTracker(v) },
    },
  ]
}

async function runTracker(v: DockerVersion): Promise<void> {
  if (isRunDisabled(v)) return
  const id = v.tracker_id!
  runningIds.value = { ...runningIds.value, [id]: true }
  dismissFeedback()
  try {
    await apiClient.runReleaseTracker(id)
    showFeedback(t('dashboard.triggerLaunched', { image: v.docker_image }))
  } catch (e: unknown) {
    showFeedback(getApiErrorMessage(e, t('dashboard.triggerFailed')), true)
  } finally {
    const next = { ...runningIds.value }
    delete next[id]
    runningIds.value = next
  }
}
</script>
