<template>
  <!-- Filters -->
  <DataToolbar
    searchable
    :search="composeSearchInput"
    :search-placeholder="t('docker.searchProjectPlaceholder')"
    :active-filters="[composeHostFilter, composeStateFilter].filter(Boolean).length"
    @update:search="composeSearchInput = $event"
  >
    <template #right>
      <div class="d-flex flex-wrap gap-2 align-items-center">
        <select
          v-model="composeHostFilter"
          class="form-select form-select-sm w-auto flex-fill flex-md-grow-0"
        >
          <option value="">
            {{ t('docker.allHosts') }}
          </option>
          <option
            v-for="h in uniqueHosts"
            :key="h"
            :value="h"
          >
            {{ h }}
          </option>
        </select>
        <select
          v-model="composeStateFilter"
          class="form-select form-select-sm w-auto flex-fill flex-md-grow-0"
        >
          <option value="">
            {{ t('docker.allStates') }}
          </option>
          <option value="running">
            {{ t('docker.running') }}
          </option>
          <option value="stopped">
            {{ t('docker.stopped') }}
          </option>
        </select>
      </div>
    </template>
  </DataToolbar>

  <div
    v-if="filteredComposeProjects.length > 0"
    class="card"
  >
    <PhoneListHeader :label="t('docker.projectCount', { count: filteredComposeProjects.length }, filteredComposeProjects.length)" />
    <div class="table-responsive scroll-table">
      <table
        class="table table-vcenter card-table table-mobile-md"
        role="table"
      >
        <thead class="sticky-md-top">
          <tr>
            <th>{{ t('docker.projectColumn') }}</th>
            <th>{{ t('docker.hostColumn') }}</th>
            <th>{{ t('docker.stateColumn') }}</th>
            <th>{{ t('docker.servicesColumn') }}</th>
            <th>{{ t('docker.configFileColumn') }}</th>
            <th />
          </tr>
        </thead>
        <tbody role="rowgroup">
          <tr
            v-for="p in pagedProjects"
            :key="p.id"
            class="flex-row"
            role="row"
          >
            <td
              class="fw-semibold flex-fill overflow-hidden"
              role="cell"
            >
              <div class="d-flex justify-content-between align-items-start gap-2">
                <span class="text-break">{{ p.name }}</span>
                <span
                  class="d-md-none flex-shrink-0"
                  :class="getComposeStatus(p) === 'running' ? 'badge bg-success-lt text-success' : 'badge bg-secondary-lt text-secondary'"
                >{{ getComposeStatus(p) === 'running' ? t('docker.running') : t('docker.stopped') }}</span>
              </div>
              <div class="d-md-none small fw-normal text-secondary text-truncate">
                <router-link
                  :to="`/hosts/${p.host_id}`"
                  class="text-reset"
                >
                  {{ p.hostname }}
                </router-link>
                <template v-if="p.services?.length">
                  · {{ t('docker.serviceCount', { count: p.services.length }, p.services.length) }}
                </template>
              </div>
              <div
                v-if="getComposeUpdates(p).length || getComposeRebuilt(p).length"
                class="d-md-none d-flex flex-wrap align-items-center gap-1 mt-1 small fw-normal"
              >
                <span
                  v-if="getComposeUpdates(p).length"
                  class="badge bg-warning-lt text-warning"
                >{{ t('docker.updatesCountBadge', { count: getComposeUpdates(p).length }, getComposeUpdates(p).length) }}</span>
                <span
                  v-if="getComposeRebuilt(p).length"
                  class="badge bg-azure-lt text-azure"
                >{{ t('docker.rebuiltCountBadge', { count: getComposeRebuilt(p).length }, getComposeRebuilt(p).length) }}</span>
                <span
                  v-if="getComposeUpdates(p).length"
                  class="text-secondary text-break"
                >{{ getComposeUpdates(p).map(updateSummary).join(' · ') }}</span>
              </div>
            </td>
            <td
              class="d-none d-md-table-cell"
              role="cell"
            >
              <router-link
                :to="`/hosts/${p.host_id}`"
                class="text-decoration-none"
              >
                {{ p.hostname }}
              </router-link>
            </td>
            <td
              class="d-none d-md-table-cell"
              role="cell"
            >
              <div class="d-flex flex-wrap gap-1">
                <span
                  :class="getComposeStatus(p) === 'running' ? 'badge bg-success-lt text-success' : 'badge bg-secondary-lt text-secondary'"
                >
                  {{ getComposeStatus(p) === 'running' ? t('docker.running') : t('docker.stopped') }}
                </span>
                <span
                  v-if="getComposeUpdates(p).length > 0"
                  class="badge bg-warning-lt text-warning"
                  :title="getComposeUpdates(p).map(updateTooltip).join('\n')"
                >
                  {{ t('docker.updatesCountBadge', { count: getComposeUpdates(p).length }, getComposeUpdates(p).length) }}
                </span>
                <span
                  v-if="getComposeRebuilt(p).length > 0"
                  class="badge bg-azure-lt text-azure"
                  :title="getComposeRebuilt(p).map(v => v.docker_image).join('\n')"
                >
                  {{ t('docker.rebuiltCountBadge', { count: getComposeRebuilt(p).length }, getComposeRebuilt(p).length) }}
                </span>
              </div>
              <div
                v-if="getComposeUpdates(p).length > 0"
                class="d-flex flex-wrap gap-1 mt-1"
              >
                <template
                  v-for="vc in getComposeUpdates(p)"
                  :key="vc.tracker_id || `${p.id}:${vc.docker_image}`"
                >
                  <router-link
                    v-if="vc.tracker_id && can('releases.manage')"
                    :to="`/release-trackers/${vc.tracker_id}`"
                    class="btn btn-sm"
                    :title="t('docker.viewTracking')"
                  >
                    {{ vc.docker_image }}
                  </router-link>
                  <span
                    v-else-if="vc.tracker_id"
                    class="small"
                  >{{ vc.docker_image }}</span>
                  <button
                    v-if="vc.tracker_id && canRunTracker(vc)"
                    type="button"
                    class="btn btn-icon btn-sm btn-ghost-success"
                    :disabled="isTrackerRunDisabled(vc)"
                    :title="trackerRunTooltip(vc)"
                    :aria-label="t('docker.triggerTracker')"
                    @click="runTracker(vc, p)"
                  >
                    <span
                      v-if="trackerRunLoading[vc.tracker_id]"
                      class="spinner-border spinner-border-sm"
                    />
                    <IconPlayerPlay
                      v-else
                      :size="14"
                      class="icon"
                    />
                  </button>
                </template>
              </div>
            </td>
            <td
              class="d-none d-md-table-cell"
              role="cell"
            >
              <div class="d-flex flex-wrap gap-1">
                <span
                  v-for="svc in p.services"
                  :key="svc"
                  class="badge bg-blue-lt text-blue"
                >{{ svc }}</span>
                <span
                  v-if="!p.services || p.services.length === 0"
                  class="text-secondary"
                >-</span>
              </div>
            </td>
            <td
              class="font-monospace small text-secondary d-none d-md-table-cell"
              role="cell"
            >
              {{ p.config_file || p.working_dir || '-' }}
            </td>
            <td role="cell">
              <RowActions
                :actions="projectActions(p)"
                :name="p.name"
              />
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
    <div
      v-if="trackerFeedback"
      class="alert m-3 mt-0 py-2"
      :class="trackerFeedbackIsError ? 'alert-danger' : 'alert-success'"
      role="status"
    >
      {{ trackerFeedback }}
    </div>
  </div>

  <EmptyState
    v-if="filteredComposeProjects.length === 0"
    :title="composeSearch || composeHostFilter || composeStateFilter ? t('docker.noFilterResultsTitle') : t('docker.noComposeProjectsTitle')"
    :subtitle="composeSearch || composeHostFilter || composeStateFilter ? t('docker.noFilterResultsSubtitle') : t('docker.noComposeProjectsSubtitle')"
  />

  <!-- Modal projet compose (raw config) -->
  <div
    v-if="selectedProject"
    ref="modalRef"
    class="modal modal-blur fade show d-block"
    role="dialog"
    aria-modal="true"
    @click.self="selectedProject = null"
  >
    <div class="modal-dialog modal-xl modal-dialog-centered modal-dialog-scrollable modal-fullscreen-sm-down">
      <div class="modal-content">
        <div class="modal-header">
          <div>
            <h5 class="modal-title">
              {{ selectedProject.name }}
            </h5>
            <div class="text-secondary small font-monospace mt-1">
              {{ selectedProject.config_file || selectedProject.working_dir || '-' }}
            </div>
          </div>
          <button
            type="button"
            class="btn-close"
            :aria-label="t('common.close')"
            @click="selectedProject = null"
          />
        </div>
        <div class="modal-body p-0">
          <div class="row g-0">
            <div class="col-md-3 border-end p-3">
              <div class="mb-3">
                <div class="text-secondary small fw-semibold text-uppercase mb-1">
                  {{ t('docker.hostColumn') }}
                </div>
                <div>{{ selectedProject.hostname }}</div>
              </div>
              <div class="mb-3">
                <div class="text-secondary small fw-semibold text-uppercase mb-1">
                  {{ t('docker.directoryLabel') }}
                </div>
                <div class="font-monospace small text-break">
                  {{ selectedProject.working_dir || '-' }}
                </div>
              </div>
              <div class="mb-3">
                <div class="text-secondary small fw-semibold text-uppercase mb-1">
                  {{ t('docker.fileLabel') }}
                </div>
                <div class="font-monospace small text-break">
                  {{ selectedProject.config_file || '-' }}
                </div>
              </div>
              <div>
                <div class="text-secondary small fw-semibold text-uppercase mb-1">
                  {{ t('docker.servicesWithCount', { count: (selectedProject.services || []).length }) }}
                </div>
                <div class="d-flex flex-wrap gap-1">
                  <span
                    v-for="svc in selectedProject.services"
                    :key="svc"
                    class="badge bg-blue-lt text-blue"
                  >{{ svc }}</span>
                  <span
                    v-if="!selectedProject.services || selectedProject.services.length === 0"
                    class="text-secondary small"
                  >-</span>
                </div>
              </div>
            </div>
            <div class="col-md-9">
              <div class="d-flex align-items-center justify-content-between px-3 pt-3 pb-2 border-bottom">
                <span class="text-secondary small fw-semibold">{{ t('docker.resolvedConfigLabel') }}</span>
                <button
                  type="button"
                  :class="['btn', 'btn-sm', copied ? 'btn-success' : 'btn-ghost-secondary']"
                  @click="copyConfig(selectedProject.raw_config)"
                >
                  {{ copied ? t('docker.copiedBadge') : t('docker.copy') }}
                </button>
              </div>
              <pre
                v-if="selectedProject.raw_config"
                class="m-0 small overflow-auto navbar-nav-scroll"
              >{{ selectedProject.raw_config }}</pre>
              <EmptyState
                v-else
                :title="t('docker.configNotAvailable')"
              />
            </div>
          </div>
        </div>
        <div class="modal-footer">
          <button
            type="button"
            class="btn"
            @click="selectedProject = null"
          >
            {{ t('common.close') }}
          </button>
        </div>
      </div>
    </div>
  </div>
  <div
    v-if="selectedProject"
    class="modal-backdrop fade show"
  />
</template>

<script setup lang="ts">
import { ref, computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconChevronRight, IconFile, IconList, IconPlayerPlay, IconRefresh, IconPlayerStop } from '@tabler/icons-vue'
import { useRouter } from 'vue-router'
import apiClient from '../../api'
import DataToolbar from '../common/DataToolbar.vue'
import EmptyState from '../EmptyState.vue'
import PhoneListHeader from '../../shared/ui/PhoneListHeader.vue'
import RowActions, { type RowAction } from '../../shared/ui/RowActions.vue'
import { useMediaQuery } from '../../composables/useMediaQuery'
import { getApiErrorMessage } from '../../api/client'
import { useModalChrome } from '../../composables/useModalChrome'
import ListFooter from '../../shared/ui/ListFooter.vue'
import { usePagination } from '../../composables/usePagination'
import { findVersion, indexVersions } from '../../composables/useImageVersion'
import type { VersionComparisonStatus } from '../../types/docker'
import type { VersionComparison } from '../../types/dockerContainersTab'
import { can } from '../../shared/auth'
import { useQueryParam } from '../../shared/lib/useQueryParam'

interface ComposeProject {
  id: string | number
  name: string
  hostname?: string
  host_id: string
  config_file?: string
  working_dir?: string
  raw_config?: string
  services?: string[]
}

interface Container {
  id?: string
  host_id: string
  state?: string
  image: string
  image_tag?: string
  image_digest?: string
  labels?: Record<string, string>
}

const props = withDefaults(defineProps<{
  composeProjects?: ComposeProject[]
  containers?: Container[]
  versionComparisons?: VersionComparison[]
  canRunDocker?: boolean
  actionLoading?: Record<string, string | boolean | null>
}>(), {
  composeProjects: () => [],
  containers: () => [],
  versionComparisons: () => [],
  canRunDocker: false,
  actionLoading: () => ({}),
})

const emit = defineEmits<{
  (e: 'compose-action', payload: { hostId: string; name: string; action: string; workingDir?: string }): void
}>()

const { t } = useI18n()
const router = useRouter()
const isPhone = useMediaQuery('(max-width: 767.98px)')

const composeSearch = useQueryParam<string>('pq', '')
const composeSearchInput = ref<string>(composeSearch.value)
let composeSearchDebounce: ReturnType<typeof setTimeout> | null = null
watch(composeSearchInput, (val) => {
  if (composeSearchDebounce) clearTimeout(composeSearchDebounce)
  composeSearchDebounce = setTimeout(() => { composeSearch.value = val }, 300)
})
const composeHostFilter = useQueryParam<string>('phost', '')
const composeStateFilter = useQueryParam<string>('pstate', '')
const selectedProject = ref<ComposeProject | null>(null)
const modalRef = ref<HTMLElement | null>(null)
useModalChrome(modalRef, () => !!selectedProject.value, { onClose: () => { selectedProject.value = null } })
const copied = ref(false)
const trackerRunLoading = ref<Record<string, boolean>>({})
const trackerFeedback = ref('')
const trackerFeedbackIsError = ref(false)

const composeProjectStatus = computed<Record<string, string>>(() => {
  const statusMap: Record<string, string> = {}
  for (const project of props.composeProjects) {
    const projectContainers = props.containers.filter(
      (c) => c.labels?.['com.docker.compose.project'] === project.name &&
           c.host_id === project.host_id
    )
    statusMap[`${project.host_id}:${project.name}`] =
      projectContainers.some((c) => c.state === 'running') ? 'running' : 'stopped'
  }
  return statusMap
})

function getComposeStatus(project: ComposeProject): string {
  return composeProjectStatus.value[`${project.host_id}:${project.name}`] || 'stopped'
}

const versionIndex = computed(() => indexVersions(props.versionComparisons))

/** The rows of a project's containers with the given verdict, one per tracker or image. */
function getComposeRows(project: ComposeProject, status: VersionComparisonStatus): VersionComparison[] {
  const rows: VersionComparison[] = []
  const seen = new Set<string>()
  for (const c of props.containers) {
    if (c.labels?.['com.docker.compose.project'] !== project.name || c.host_id !== project.host_id) continue
    const vc = findVersion(versionIndex.value, c)
    if (vc?.status !== status) continue
    const key = vc.tracker_id || `${vc.docker_image}|${vc.image_tag || ''}`
    if (seen.has(key)) continue
    seen.add(key)
    rows.push(vc)
  }
  return rows
}

function getComposeUpdates(project: ComposeProject): VersionComparison[] {
  return getComposeRows(project, 'update_available')
}

function getComposeRebuilt(project: ComposeProject): VersionComparison[] {
  return getComposeRows(project, 'rebuilt')
}

function updateTooltip(vc: VersionComparison): string {
  return vc.latest_version
    ? t('docker.updateAvailableTooltipItem', { image: vc.docker_image, version: vc.latest_version })
    : vc.docker_image
}

// Registry and owner are left out on a phone: the last part names the image.
function shortImage(vc: VersionComparison): string {
  return vc.docker_image.split('/').pop() || vc.docker_image
}

function updateSummary(vc: VersionComparison): string {
  return vc.latest_version ? `${shortImage(vc)} → ${vc.latest_version}` : shortImage(vc)
}

function projectActions(p: ComposeProject): RowAction[] {
  const running = getComposeStatus(p) === 'running'
  const busy = props.actionLoading[p.name]
  // One command at a time on a project: the others wait for the running one.
  const command = (action: string) => ({
    key: action,
    disabled: Boolean(busy),
    loading: busy === action,
    run: () => emit('compose-action', { hostId: p.host_id, name: p.name, action, workingDir: p.working_dir || '' }),
  })
  const list: (RowAction | false)[] = [
    props.canRunDocker && !running
      && { ...command('compose_up'), label: t('docker.verbStart'), title: 'Start (up -d)', ariaLabel: t('docker.startProjectAriaLabel'), icon: IconPlayerPlay, tone: 'success' },
    props.canRunDocker && running
      && { ...command('compose_down'), label: t('docker.verbStop'), title: 'Stop (down)', ariaLabel: t('docker.stopProjectTitle'), icon: IconPlayerStop, tone: 'danger' },
    props.canRunDocker && running
      && { ...command('compose_restart'), label: t('docker.verbRestart'), ariaLabel: t('docker.restartProjectTitle'), icon: IconRefresh, tone: 'warning' },
    props.canRunDocker
      && { ...command('compose_logs'), label: t('docker.viewProjectLogsTooltip'), ariaLabel: t('docker.viewProjectLogsAriaLabel'), icon: IconList },
    { key: 'config', label: t('docker.configTooltip'), icon: IconFile, run: () => { selectedProject.value = p } },
  ]
  const actions = list.filter((action): action is RowAction => Boolean(action))
  // From 768 px the trackers have their own buttons in the state column.
  return isPhone.value ? [...actions, ...trackerActions(p)] : actions
}

function trackerActions(p: ComposeProject): RowAction[] {
  return getComposeUpdates(p).flatMap((vc) => {
    const id = vc.tracker_id
    if (!id) return []
    const list: RowAction[] = []
    if (can('releases.manage')) {
      list.push({ key: `tracker-${id}`, label: `${t('docker.viewTracking')} · ${shortImage(vc)}`, icon: IconChevronRight, run: () => { router.push(`/release-trackers/${id}`) } })
    }
    if (canRunTracker(vc)) {
      list.push({
        key: `run-${id}`,
        label: `${t('docker.triggerTracker')} · ${shortImage(vc)}`,
        icon: IconPlayerPlay,
        tone: 'success',
        disabled: isTrackerRunDisabled(vc),
        hint: trackerRunTooltip(vc),
        loading: trackerRunLoading.value[id],
        run: () => runTracker(vc, p),
      })
    }
    return list
  })
}

const uniqueHosts = computed(() => {
  const seen = new Set<string>()
  return props.composeProjects
    .filter((p) => { if (!p.hostname || seen.has(p.hostname)) return false; seen.add(p.hostname); return true })
    .map((p) => p.hostname!)
    .sort()
})

const filteredComposeProjects = computed(() => {
  return props.composeProjects.filter((p) => {
    if (composeSearch.value) {
      const q = composeSearch.value.toLowerCase()
      const match = p.name?.toLowerCase().includes(q) ||
        p.hostname?.toLowerCase().includes(q) ||
        p.config_file?.toLowerCase().includes(q) ||
        p.working_dir?.toLowerCase().includes(q)
      if (!match) return false
    }
    if (composeHostFilter.value && p.hostname !== composeHostFilter.value) return false
    if (composeStateFilter.value && getComposeStatus(p) !== composeStateFilter.value) return false
    return true
  })
})

const { pagedItems: pagedProjects, footer, setPage, nextPage } = usePagination({
  items: filteredComposeProjects,
  pageSize: 25,
  allFromTablet: true,
  resetOn: [composeSearch, composeHostFilter, composeStateFilter],
})

async function copyConfig(text: string | undefined): Promise<void> {
  if (!text) return
  await navigator.clipboard.writeText(text)
  copied.value = true
  setTimeout(() => { copied.value = false }, 2000)
}

function canRunTracker(vc: VersionComparison | undefined): boolean {
  return !!vc?.tracker_id && can('releases.run', { hostId: vc.host_id })
}

function hasManualTrackerData(vc: VersionComparison | undefined): boolean {
  return !!(vc?.latest_version && String(vc.latest_version).trim())
}

function isTrackerRunDisabled(vc: VersionComparison): boolean {
  if (!canRunTracker(vc)) return true
  if (!hasManualTrackerData(vc)) return true
  return !!trackerRunLoading.value[vc.tracker_id!]
}

function trackerRunTooltip(vc: VersionComparison): string {
  if (!hasManualTrackerData(vc)) return t('docker.waitFirstCheck')
  return t('docker.triggerTrackerNow')
}

async function runTracker(vc: VersionComparison, project?: ComposeProject): Promise<void> {
  if (isTrackerRunDisabled(vc)) return
  const id = vc.tracker_id!
  trackerRunLoading.value = { ...trackerRunLoading.value, [id]: true }
  trackerFeedback.value = ''
  trackerFeedbackIsError.value = false
  try {
    await apiClient.runReleaseTracker(id)
    trackerFeedback.value = t('docker.triggerLaunchedFor', { name: project?.name || vc?.docker_image || t('docker.trackerFallbackName') })
  } catch (e: unknown) {
    trackerFeedback.value = getApiErrorMessage(e, t('docker.triggerFailed'))
    trackerFeedbackIsError.value = true
  } finally {
    const next = { ...trackerRunLoading.value }
    delete next[id]
    trackerRunLoading.value = next
  }
}
</script>
