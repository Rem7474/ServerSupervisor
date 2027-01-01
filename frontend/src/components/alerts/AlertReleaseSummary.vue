<template>
  <div class="card">
    <div class="card-header d-flex align-items-center justify-content-between">
      <h3 class="card-title">
        {{ t('alerts.versionTrackingTitle') }}
      </h3>
      <router-link
        v-if="can('webhooks.manage')"
        to="/git-webhooks"
        class="btn btn-sm btn-ghost-secondary"
      >
        {{ t('alerts.manageButton') }}
        <IconCopy
          :size="14"
          class="icon icon-sm ms-1"
        />
      </router-link>
    </div>

    <div
      v-if="loading && !trackers.length"
      class="card-body"
    >
      <LoadingSkeleton variant="table" />
    </div>

    <div
      v-else-if="error"
      class="card-body text-center py-5 text-danger"
    >
      {{ error }}
    </div>

    <div
      v-else-if="trackers.length === 0"
      class="card-body"
    >
      <EmptyState
        :icon="IconActivity"
        :title="t('alerts.noTrackersTitle')"
        :cta-label="can('webhooks.manage') ? t('alerts.createTrackerCta') : ''"
        cta-to="/git-webhooks"
      />
    </div>

    <div
      v-else
      class="table-responsive scroll-table"
    >
      <table class="table table-vcenter table-striped card-table">
        <thead class="sticky-md-top">
          <tr>
            <th>
              <SortableHeader
                :label="t('alerts.trackerColumn')"
                :active="sortKey === 'name'"
                :direction="sortDir"
                @toggle="toggleSort('name')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('alerts.typeColumn')"
                :active="sortKey === 'tracker_type'"
                :direction="sortDir"
                @toggle="toggleSort('tracker_type')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('alerts.lastVersionColumn')"
                :active="sortKey === 'last_release_tag'"
                :direction="sortDir"
                @toggle="toggleSort('last_release_tag')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('alerts.lastExecutionColumn')"
                :active="sortKey === 'execution_status'"
                :direction="sortDir"
                @toggle="toggleSort('execution_status')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('alerts.checkedColumn')"
                :active="sortKey === 'last_checked_at'"
                :direction="sortDir"
                @toggle="toggleSort('last_checked_at')"
              />
            </th>
            <th class="w-1" />
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="tracker in sortedTrackers"
            :key="tracker.id"
          >
            <td>
              <div class="d-flex align-items-center gap-2">
                <span
                  v-if="!tracker.enabled"
                  class="badge bg-secondary-lt text-secondary"
                >{{ t('alerts.disabledBadge') }}</span>
                <span class="fw-bold">{{ tracker.name }}</span>
              </div>
              <div
                v-if="tracker.host_name"
                class="text-muted small"
              >
                {{ tracker.host_name }}
              </div>
              <div
                v-if="tracker.last_error"
                class="text-danger small mt-1"
                :title="tracker.last_error"
              >
                <IconAlertTriangle
                  :size="14"
                  class="icon icon-sm me-1"
                />
                {{ t('alerts.checkErrorLabel') }}
              </div>
            </td>
            <td>
              <span
                class="badge"
                :class="tracker.tracker_type === 'docker' ? 'bg-cyan-lt text-cyan' : 'bg-purple-lt text-purple'"
              >
                {{ tracker.tracker_type === 'docker' ? 'Docker' : 'Git' }}
              </span>
            </td>
            <td>
              <div v-if="tracker.last_release_tag">
                <code class="text-body">{{ tracker.last_release_tag }}</code>
                <div
                  v-if="tracker.last_release_detected_at"
                  class="text-muted small"
                >
                  {{ formatDate(tracker.last_release_detected_at) }}
                </div>
              </div>
              <span
                v-else
                class="text-muted"
              >—</span>
            </td>
            <td>
              <div v-if="tracker.last_execution">
                <span
                  class="badge"
                  :class="executionBadgeClass(tracker.last_execution.status)"
                >{{ executionLabel(tracker.last_execution.status) }}</span>
                <div class="text-muted small">
                  {{ tracker.last_execution.tag_name }}
                </div>
              </div>
              <span
                v-else-if="!tracker.host_id"
                class="text-muted small"
              >{{ t('alerts.monitoringOnlyLabel') }}</span>
              <span
                v-else
                class="text-muted"
              >—</span>
              <div
                v-if="tracker.drift_detected"
                class="badge bg-warning-lt text-warning mt-1"
                :title="t('alerts.driftDetectedTitle')"
              >
                {{ t('alerts.driftDetectedBadge') }}
              </div>
            </td>
            <td>
              <span
                v-if="tracker.last_checked_at"
                class="text-muted small"
              >{{ formatDate(tracker.last_checked_at) }}</span>
              <span
                v-else
                class="text-muted"
              >{{ t('common.never') }}</span>
            </td>
            <td>
              <router-link
                :to="`/release-trackers/${tracker.id}`"
                class="btn btn-sm btn-ghost-secondary"
                :title="t('alerts.viewDetailTooltip')"
              >
                <IconChevronRight
                  :size="16"
                  class="icon"
                />
              </router-link>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useDateFormatter } from '../../composables/useDateFormatter'
import { IconActivity, IconAlertTriangle, IconChevronRight, IconCopy } from '@tabler/icons-vue'
import EmptyState from '../EmptyState.vue'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import SortableHeader from '../common/SortableHeader.vue'
import { useTableSort } from '../../composables/useTableSort'
import { can } from '../../shared/auth'

interface TrackerExecution {
  status: string
  tag_name?: string
}

interface Tracker {
  id: string | number
  name: string
  enabled?: boolean
  host_id?: string
  host_name?: string
  tracker_type?: string
  last_release_tag?: string
  last_release_detected_at?: string
  last_checked_at?: string
  last_error?: string
  last_execution?: TrackerExecution | null
  drift_detected?: boolean
}

const props = withDefaults(defineProps<{
  trackers?: Tracker[]
  loading?: boolean
  error?: string
}>(), {
  trackers: () => [],
  loading: false,
  error: '',
})

const { sortKey, sortDir, toggleSort, sortedItems: sortedTrackers } = useTableSort(
  () => props.trackers,
  'name',
  {
    name: (tr) => tr.name,
    tracker_type: (tr) => tr.tracker_type ?? '',
    last_release_tag: (tr) => tr.last_release_tag ?? '',
    execution_status: (tr) => tr.last_execution?.status ?? '',
    last_checked_at: (tr) => tr.last_checked_at ?? null,
  },
)

const { t, te } = useI18n()
const { formatLocaleDateTime } = useDateFormatter()

function formatDate(dateStr: string | undefined): string {
  return formatLocaleDateTime(dateStr)
}

const EXECUTION_BADGE: Record<string, string> = {
  succeeded: 'bg-success-lt text-success',
  failed: 'bg-danger-lt text-danger',
  running: 'bg-primary-lt text-primary',
  pending: 'bg-warning-lt text-warning',
}

function executionBadgeClass(status: string): string {
  return EXECUTION_BADGE[status] || 'bg-secondary-lt text-secondary'
}

function executionLabel(status: string): string {
  const key = `alerts.execution${status.charAt(0).toUpperCase()}${status.slice(1)}`
  return te(key) ? t(key) : status
}
</script>
