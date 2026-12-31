<template>
  <div
    v-if="show"
    ref="modalRef"
    class="modal modal-blur fade show d-block"
    tabindex="-1"
    role="dialog"
    aria-modal="true"
    @click.self="$emit('close')"
  >
    <div class="modal-dialog modal-xl modal-dialog-scrollable modal-fullscreen-lg-down">
      <div class="modal-content">
        <div class="modal-header d-flex justify-content-between gap-2 flex-wrap h-auto py-2">
          <div class="min-w-0">
            <h3 class="modal-title text-break">
              {{ t('security.ipTimelineTitlePrefix') }} <span class="font-monospace">{{ ip }}</span>
            </h3>
            <div class="d-none d-sm-block text-secondary small">
              {{ t('security.suspiciousRequestsTimelineSubtitle') }}
            </div>
          </div>
          <div class="btn-list justify-content-end">
            <router-link
              :to="logsLink({ q: ip })"
              class="btn btn-sm"
              data-test="ip-logs-link"
            >
              {{ t('logs.viewLogs') }}
            </router-link>
            <template v-if="!readOnly">
              <template v-if="!blocked">
                <select
                  v-model="banDuration"
                  class="form-select form-select-sm w-auto"
                >
                  <option value="1h">
                    1h
                  </option>
                  <option value="4h">
                    4h
                  </option>
                  <option value="24h">
                    24h
                  </option>
                  <option value="48h">
                    48h
                  </option>
                  <option value="168h">
                    7j
                  </option>
                </select>
                <button
                  type="button"
                  class="btn btn-sm"
                  :class="banError ? 'btn-danger' : 'btn-outline-danger'"
                  :disabled="banLoading || !hostId"
                  :title="!hostId ? t('security.hostNotDeterminedTooltip') : ''"
                  @click="handleBanClick"
                >
                  <span
                    v-if="banLoading"
                    class="spinner-border spinner-border-sm me-1"
                  />
                  <span v-if="banLoading">{{ t('security.blockingInProgressLabel') }}</span>
                  <span v-else-if="banError">{{ t('security.errorRetryTooltip') }}</span>
                  <span v-else>{{ t('security.blockButtonLabel') }}</span>
                </button>
              </template>
              <span
                v-else
                class="badge bg-success-lt text-success align-self-center"
              >
                {{ t('security.ipBlockedByCrowdsecBadge') }}
              </span>
            </template>
            <button
              type="button"
              class="btn btn-sm"
              @click="$emit('close')"
            >
              {{ t('common.close') }}
            </button>
          </div>
        </div>

        <div class="modal-body p-0">
          <LoadingSkeleton
            v-if="loading"
            variant="list"
          />
          <EmptyState
            v-else-if="!timeline.length"
            :title="t('security.noRequestsTitle')"
          />
          <template v-else>
            <!-- On a small screen the frieze scrolls away and leaves the room to the requests. -->
            <div class="sticky-lg-top bg-surface border-bottom p-3">
              <div class="d-flex flex-column flex-md-row align-items-md-center justify-content-between gap-2 mb-2">
                <div class="d-flex align-items-center gap-2 min-w-0">
                  <span class="d-none d-sm-inline small text-secondary">{{ t('security.intervalLabel') }}</span>
                  <div class="overflow-x-auto">
                    <div
                      class="btn-group"
                      role="group"
                      :aria-label="t('security.intervalGroupAriaLabel')"
                    >
                      <button
                        v-for="opt in timelineIntervalOptions"
                        :key="opt.value"
                        type="button"
                        class="btn btn-sm"
                        :class="selectedInterval === opt.value ? 'btn-primary' : ''"
                        @click="setTimelineInterval(opt.value)"
                      >
                        {{ opt.label }}
                      </button>
                    </div>
                  </div>
                </div>
                <div class="small text-secondary">
                  {{ t('security.groupingSummary', { label: timelineBucketLabel, count: timelineBuckets.length }, timelineBuckets.length) }}
                  <span
                    v-if="selectedInterval === 'auto'"
                    class="badge bg-azure-lt text-azure ms-1"
                  >
                    {{ t('security.autoTargetBadge', { n: AUTO_BUCKET_TARGET }) }}
                  </span>
                </div>
                <button
                  type="button"
                  class="btn btn-sm"
                  @click="toggleBucketFilter"
                >
                  {{ bucketFilterEnabled ? t('security.focusModeButtonFocus') : t('security.focusModeButtonGlobal') }}
                </button>
              </div>

              <details
                class="mb-2"
                :open="statsOpen"
              >
                <summary class="small text-secondary mb-2">
                  {{ t('security.statisticsLabel') }}
                </summary>
                <div class="row row-cols-2 row-cols-md-4 g-2 mb-2">
                  <div
                    v-for="kpi in kpis"
                    :key="kpi.label"
                    class="col"
                  >
                    <div class="card card-sm h-100">
                      <div class="card-body">
                        <div class="subheader">
                          {{ kpi.label }}
                        </div>
                        <div
                          class="h3 mb-0"
                          :class="kpi.tone"
                        >
                          {{ kpi.value }}
                        </div>
                      </div>
                    </div>
                  </div>
                </div>
                <div class="d-flex flex-wrap gap-2">
                  <span
                    v-for="item in timelineStatusBreakdown"
                    :key="item.key"
                    class="badge"
                    :class="item.badgeClass"
                  >
                    {{ item.label }}: {{ item.count }}
                  </span>
                </div>
              </details>

              <div class="d-flex gap-2 overflow-x-auto p-1">
                <button
                  v-for="bucket in timelineBuckets"
                  :key="bucket.key"
                  type="button"
                  class="btn btn-sm flex-column flex-shrink-0 gap-1"
                  :class="{ active: selectedBucketKey === bucket.key }"
                  :aria-pressed="selectedBucketKey === bucket.key"
                  :title="bucket.title"
                  @click="selectBucket(bucket.key)"
                >
                  <span
                    class="status-dot"
                    :class="bucketToneClass(bucket)"
                  />
                  <span class="text-secondary">{{ bucket.label }}</span>
                  <span class="fw-bold">{{ bucket.count }}</span>
                </button>
              </div>

              <div
                v-if="selectedBucket"
                class="small text-secondary mt-2"
              >
                {{ t('security.selectedBucketPrefix', { range: selectedBucket.rangeLabel }) }} · {{ t('security.requestCountLabel', { count: selectedBucket.count }, selectedBucket.count) }} · {{ t('security.errorCountLabel', { count: selectedBucket.errorCount }, selectedBucket.errorCount) }}
              </div>
            </div>

            <div
              v-for="group in groupedTimeline"
              :key="group.key"
              class="border-bottom"
            >
              <div class="d-flex align-items-start justify-content-between flex-wrap gap-2 bg-surface-secondary border-bottom px-3 py-2">
                <div class="d-flex align-items-center gap-2 flex-wrap">
                  <span class="badge bg-azure-lt text-azure">{{ group.label }}</span>
                  <span class="small text-secondary">{{ group.rangeLabel }}</span>
                </div>
                <div class="d-flex flex-wrap gap-1">
                  <span class="badge bg-blue-lt text-blue">{{ t('security.requestsAbbrBadge', { n: group.count }) }}</span>
                  <span class="badge bg-danger-lt text-danger">{{ t('security.errorsCountBadge', { n: group.errorCount }) }}</span>
                  <span class="badge bg-warning-lt text-warning">{{ t('security.pathsCountBadge', { n: group.uniquePaths }) }}</span>
                  <span class="badge bg-indigo-lt text-indigo">{{ t('security.domainsCountBadge', { n: group.uniqueVhosts }) }}</span>
                </div>
              </div>

              <section
                v-for="statusGroup in group.statusGroups"
                :key="`${group.key}-${statusGroup.key}`"
                class="card card-sm m-2 m-md-3"
              >
                <div class="card-header justify-content-between gap-2">
                  <span
                    class="badge"
                    :class="statusGroup.badgeClass"
                  >{{ statusGroup.label }}</span>
                  <span class="small text-secondary">{{ t('security.logsCountLabel', { count: statusGroup.count }, statusGroup.count) }}</span>
                </div>

                <div class="list-group list-group-flush">
                  <article
                    v-for="(r, idx) in statusGroup.events"
                    :key="`${group.key}-${statusGroup.key}-${r.timestamp}-${idx}`"
                    class="list-group-item"
                  >
                    <div class="d-flex align-items-center justify-content-between flex-wrap gap-2 mb-1">
                      <div class="d-flex align-items-center gap-2 flex-wrap">
                        <span
                          class="badge"
                          :class="statusClass(r.status)"
                        >{{ r.status }}</span>
                        <span class="badge bg-blue-lt text-blue">{{ r.method }}</span>
                        <span class="badge bg-azure-lt text-azure">{{ r.source || 'log' }}</span>
                      </div>
                      <span class="small text-secondary">{{ formatDate(r.timestamp) }}</span>
                    </div>
                    <div class="font-monospace small text-break mb-1">
                      {{ r.domain || t('security.unknownDomainLabel') }} {{ r.path }}
                    </div>
                    <div class="small text-secondary d-flex flex-column gap-1">
                      <span><strong>{{ t('security.domainLabel') }}:</strong> {{ r.domain || '-' }}</span>
                      <span><strong>{{ t('security.hostColumnLabel') }}:</strong> {{ r.host_name || '-' }}</span>
                      <span
                        class="text-truncate"
                        :title="r.user_agent || '-'"
                      >
                        <strong>User-Agent:</strong> {{ r.user_agent || '-' }}
                      </span>
                      <span v-if="r.blocked">
                        <strong>{{ t('security.blockingLabel') }}:</strong>
                        <span
                          class="badge bg-success-lt text-success ms-1"
                          :title="r.blocked_reason || '-'"
                        >
                          {{ r.blocked_source || 'crowdsec' }}
                        </span>
                        <span
                          v-if="r.blocked_reason"
                          class="ms-1"
                        >
                          {{ truncate(r.blocked_reason, 64) }}
                        </span>
                      </span>
                      <span v-if="r.blocked_until">
                        <strong>{{ t('security.expiresLabel') }}:</strong> {{ formatDate(String(r.blocked_until)) }}
                      </span>
                    </div>
                  </article>
                </div>
              </section>
            </div>
          </template>
        </div>
      </div>
    </div>
  </div>
  <div
    v-if="show"
    class="modal-backdrop fade show"
  />
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useConfirmDialog } from '../../composables/useConfirmDialog'
import { useIpTimeline } from '../../composables/useIpTimeline'
import { useModalChrome } from '../../composables/useModalChrome'
import { isNarrowScreen } from '../../composables/useReveal'
import { logsLink } from '../../utils/logs'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import type { WebLogIPTimelineRow } from '../../types/security'
import EmptyState from '../EmptyState.vue'

const props = defineProps({
  show: { type: Boolean, default: false },
  ip: { type: String, default: '' },
  timeline: { type: Array as () => WebLogIPTimelineRow[], default: () => [] },
  loading: { type: Boolean, default: false },
  blocked: { type: Boolean, default: false },
  banLoading: { type: Boolean, default: false },
  banError: { type: Boolean, default: false },
  hostId: { type: String, default: '' },
  readOnly: { type: Boolean, default: false },
})

const emit = defineEmits(['close', 'ban'])

const { t } = useI18n()
// Unfolded, the statistics leave no room for the requests on a small screen.
const statsOpen = !isNarrowScreen() && !window.matchMedia('(max-height: 600px)').matches

const modalRef = ref<HTMLElement | null>(null)
useModalChrome(modalRef, () => props.show, { onClose: () => emit('close') })

const dialog = useConfirmDialog()
const banDuration = ref('4h')

const {
  selectedInterval,
  selectedBucketKey,
  bucketFilterEnabled,
  timelineIntervalOptions,
  AUTO_BUCKET_TARGET,
  timelineBucketLabel,
  timelineBuckets,
  selectedBucket,
  timelineStats,
  timelineStatusBreakdown,
  groupedTimeline,
  setTimelineInterval,
  selectBucket,
  toggleBucketFilter,
  bucketToneClass,
  statusClass,
  formatDate,
  truncate,
} = useIpTimeline(() => props.timeline, () => props.show)

const kpis = computed(() => [
  { label: t('security.displayedRequestsLabel'), value: timelineStats.value.total, tone: '' },
  { label: t('security.errorsLabel'), value: timelineStats.value.errors, tone: 'text-danger' },
  { label: t('security.uniquePathsLabel'), value: timelineStats.value.uniquePaths, tone: '' },
  { label: t('security.uniqueTargetDomainsLabel'), value: timelineStats.value.uniqueVhosts, tone: '' },
])

async function handleBanClick() {
  const confirmed = await dialog.confirm({
    title: t('security.blockIpConfirmTitle', { ip: props.ip }),
    message: t('security.blockIpConfirmMessage', { ip: props.ip, duration: banDuration.value }),
    variant: 'danger',
  })
  if (!confirmed) return
  emit('ban', banDuration.value)
}
</script>
