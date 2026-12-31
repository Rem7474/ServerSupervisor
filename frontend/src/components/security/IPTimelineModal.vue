<template>
  <div
    v-if="show"
    ref="modalRef"
    class="timeline-drawer-backdrop"
    role="dialog"
    aria-modal="true"
    @click.self="$emit('close')"
  >
    <div class="timeline-modal card shadow-lg">
      <div class="card-header d-flex align-items-center justify-content-between gap-2 flex-wrap timeline-header">
        <div>
          <h3 class="card-title mb-0">
            {{ t('security.ipTimelineTitlePrefix') }} <span class="font-monospace">{{ ip }}</span>
          </h3>
          <div class="text-secondary small">
            {{ t('security.suspiciousRequestsTimelineSubtitle') }}
          </div>
        </div>
        <div class="d-flex gap-2 flex-wrap timeline-header-actions">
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
                class="form-select form-select-sm"
                style="width: auto;"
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

      <div class="card-body p-0 timeline-body">
        <LoadingSkeleton
          v-if="loading"
          variant="list"
        />
        <EmptyState
          v-else-if="!timeline.length"
          :title="t('security.noRequestsTitle')"
        />
        <template v-else>
          <div class="timeline-frieze border-bottom px-3 py-3">
            <div class="timeline-controls d-flex align-items-center justify-content-between mb-2 gap-2">
              <div class="timeline-interval-row">
                <span class="small text-secondary timeline-interval-label">{{ t('security.intervalLabel') }}</span>
                <div
                  class="timeline-interval-chips"
                  role="group"
                  :aria-label="t('security.intervalGroupAriaLabel')"
                >
                  <button
                    v-for="opt in timelineIntervalOptions"
                    :key="opt.value"
                    type="button"
                    class="timeline-interval-chip btn btn-sm"
                    :class="selectedInterval === opt.value ? 'btn-primary' : ''"
                    @click="setTimelineInterval(opt.value)"
                  >
                    {{ opt.label }}
                  </button>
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
              class="timeline-controls-collapsible"
              :open="statsOpen"
            >
              <summary class="timeline-controls-toggle">
                <span>{{ t('security.statisticsLabel') }}</span>
                <span class="timeline-controls-toggle-arrow">▾</span>
              </summary>
              <div class="timeline-kpis mb-3">
                <div class="timeline-kpi-chip">
                  <span class="timeline-kpi-label">{{ t('security.displayedRequestsLabel') }}</span>
                  <span class="timeline-kpi-value">{{ timelineStats.total }}</span>
                </div>
                <div class="timeline-kpi-chip">
                  <span class="timeline-kpi-label">{{ t('security.errorsLabel') }}</span>
                  <span class="timeline-kpi-value text-danger">{{ timelineStats.errors }}</span>
                </div>
                <div class="timeline-kpi-chip">
                  <span class="timeline-kpi-label">{{ t('security.uniquePathsLabel') }}</span>
                  <span class="timeline-kpi-value">{{ timelineStats.uniquePaths }}</span>
                </div>
                <div class="timeline-kpi-chip">
                  <span class="timeline-kpi-label">{{ t('security.uniqueTargetDomainsLabel') }}</span>
                  <span class="timeline-kpi-value">{{ timelineStats.uniqueVhosts }}</span>
                </div>
              </div>
              <div class="timeline-status-breakdown mb-3">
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

            <div class="timeline-frieze-scroll">
              <div class="timeline-frieze-track">
                <div class="timeline-frieze-line" />
                <button
                  v-for="bucket in timelineBuckets"
                  :key="bucket.key"
                  type="button"
                  class="timeline-frieze-item"
                  :class="{ active: selectedBucketKey === bucket.key }"
                  :title="bucket.title"
                  @click="selectBucket(bucket.key)"
                >
                  <span
                    class="timeline-frieze-dot"
                    :class="bucketToneClass(bucket)"
                  />
                  <span class="timeline-frieze-time">{{ bucket.label }}</span>
                  <span class="timeline-frieze-count">{{ bucket.count }}</span>
                </button>
              </div>
            </div>

            <div
              v-if="selectedBucket"
              class="small text-secondary mt-2"
            >
              {{ t('security.selectedBucketPrefix', { range: selectedBucket.rangeLabel }) }} · {{ t('security.requestCountLabel', { count: selectedBucket.count }, selectedBucket.count) }} · {{ t('security.errorCountLabel', { count: selectedBucket.errorCount }, selectedBucket.errorCount) }}
            </div>
          </div>

          <div class="timeline-groups">
            <div
              v-for="group in groupedTimeline"
              :key="group.key"
              class="timeline-group border-bottom"
            >
              <div class="timeline-group-header px-3 py-2">
                <div class="d-flex align-items-center gap-2 flex-wrap">
                  <span class="badge bg-azure-lt text-azure">{{ group.label }}</span>
                  <span class="small text-secondary">{{ group.rangeLabel }}</span>
                </div>
                <div class="timeline-group-kpis">
                  <span class="badge bg-blue-lt text-blue">{{ t('security.requestsAbbrBadge', { n: group.count }) }}</span>
                  <span class="badge bg-danger-lt text-danger">{{ t('security.errorsCountBadge', { n: group.errorCount }) }}</span>
                  <span class="badge bg-warning-lt text-warning">{{ t('security.pathsCountBadge', { n: group.uniquePaths }) }}</span>
                  <span class="badge bg-indigo-lt text-indigo">{{ t('security.domainsCountBadge', { n: group.uniqueVhosts }) }}</span>
                </div>
              </div>

              <div class="timeline-group-events px-3 pb-3">
                <section
                  v-for="statusGroup in group.statusGroups"
                  :key="`${group.key}-${statusGroup.key}`"
                  class="timeline-status-group"
                >
                  <div class="timeline-status-group-header">
                    <span
                      class="badge"
                      :class="statusGroup.badgeClass"
                    >{{ statusGroup.label }}</span>
                    <span class="small text-secondary">{{ t('security.logsCountLabel', { count: statusGroup.count }, statusGroup.count) }}</span>
                  </div>

                  <div class="timeline-status-group-grid">
                    <article
                      v-for="(r, idx) in statusGroup.events"
                      :key="`${group.key}-${statusGroup.key}-${r.timestamp}-${idx}`"
                      class="timeline-event-card"
                    >
                      <div class="timeline-event-topline">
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
                      <div class="timeline-event-path font-monospace small">
                        {{ r.domain || t('security.unknownDomainLabel') }} {{ r.path }}
                      </div>
                      <div class="timeline-event-meta small text-secondary">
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
            </div>
          </div>
        </template>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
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

<style scoped>
.timeline-drawer-backdrop {
  position: fixed;
  inset: 0;
  background: rgba(var(--tblr-dark-rgb, 15, 23, 42), 0.58);
  display: flex;
  justify-content: center;
  align-items: center;
  padding: 0.75rem;
  z-index: var(--z-index-modal-overlay);
}

.timeline-modal {
  width: min(1400px, 98vw);
  height: min(96dvh, 960px);
  border-radius: 0.75rem;
  border: 1px solid var(--tblr-border-color);
  overflow: hidden;
  display: flex;
  flex-direction: column;
}

.timeline-header {
  position: sticky;
  top: 0;
  z-index: 2;
  background: var(--tblr-bg-surface);
  border-bottom: 1px solid var(--tblr-border-color);
}

.timeline-header-actions {
  justify-content: flex-end;
}

.timeline-frieze-scroll {
  overflow-x: auto;
  padding-bottom: 0.25rem;
}

.timeline-body {
  flex: 1;
  min-height: 0;
  overflow: auto;
  background: linear-gradient(
    180deg,
    rgba(var(--tblr-primary-rgb, 32, 107, 196), 0.04) 0%,
    rgba(var(--tblr-primary-rgb, 32, 107, 196), 0.015) 100%
  );
}

.timeline-frieze {
  position: sticky;
  top: 0;
  z-index: 1;
  backdrop-filter: blur(3px);
  background: linear-gradient(180deg, var(--tblr-bg-surface-secondary) 0%, var(--tblr-bg-surface) 100%);
}

.timeline-interval-row {
  flex: 1 1 auto;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 0.5rem;
}

.timeline-interval-chips {
  display: flex;
  gap: 0.3rem;
  flex-wrap: nowrap;
  overflow-x: auto;
  scroll-snap-type: x mandatory;
  -webkit-overflow-scrolling: touch;
  scrollbar-width: none;
  padding-bottom: 2px;
}

.timeline-interval-chips::-webkit-scrollbar {
  display: none;
}

.timeline-interval-chip {
  flex: 0 0 auto;
  scroll-snap-align: start;
  border-radius: 1rem;
  min-width: 2.5rem;
  padding: 0.2rem 0.6rem;
  font-size: 0.78rem;
}

.timeline-controls-collapsible {
  /* transparent wrapper */
}

.timeline-controls-collapsible > summary {
  display: none;
  list-style: none;
}

.timeline-controls-collapsible > summary::-webkit-details-marker {
  display: none;
}

.timeline-controls-toggle-arrow {
  display: inline-block;
  transition: transform 180ms ease;
}

.timeline-kpis {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 0.5rem;
}

.timeline-kpi-chip {
  border: 1px solid var(--tblr-border-color);
  border-radius: 0.5rem;
  padding: 0.45rem 0.6rem;
  background: var(--tblr-bg-surface-secondary);
  display: flex;
  flex-direction: column;
  gap: 0.15rem;
}

.timeline-kpi-label {
  font-size: 0.72rem;
  color: var(--tblr-secondary);
}

.timeline-kpi-value {
  font-weight: 700;
  font-size: 1rem;
}

.timeline-frieze-track {
  position: relative;
  min-width: max-content;
  display: flex;
  gap: 1rem;
  padding: 1.25rem 0.25rem 0.2rem;
}

.timeline-frieze-line {
  position: absolute;
  left: 0;
  right: 0;
  top: 1.9rem;
  height: 4px;
  border-radius: 4px;
  background: linear-gradient(90deg, var(--tblr-primary) 0%, var(--tblr-azure) 100%);
}

.timeline-frieze-item {
  position: relative;
  z-index: 1;
  border: 1px solid transparent;
  border-radius: 0.5rem;
  background: var(--tblr-bg-surface-secondary);
  color: inherit;
  min-width: 64px;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 0.25rem;
  padding: 0.2rem 0.25rem;
  transition: transform 120ms ease, border-color 120ms ease, background-color 120ms ease;
}

.timeline-frieze-item:hover {
  border-color: rgba(var(--tblr-primary-rgb, 32, 107, 196), 0.35);
  background: rgba(var(--tblr-primary-rgb, 32, 107, 196), 0.08);
  transform: translateY(-1px);
}

.timeline-frieze-dot {
  display: inline-block;
  border-radius: 999px;
  background: var(--tblr-bg-surface);
  width: 14px;
  height: 14px;
  border: 3px solid var(--tblr-primary);
  box-shadow: 0 1px 0 rgba(var(--tblr-dark-rgb, 15, 23, 42), 0.15);
}

.timeline-frieze-dot.is-calm {
  border-color: var(--tblr-primary);
  background: var(--tblr-primary-lt);
}

.timeline-frieze-dot.is-warm {
  border-color: var(--tblr-warning);
  background: var(--tblr-warning-lt);
}

.timeline-frieze-dot.is-hot {
  border-color: var(--tblr-danger);
  background: var(--tblr-danger-lt);
}

.timeline-frieze-item.active .timeline-frieze-dot {
  border-color: var(--tblr-danger);
}

.timeline-frieze-item.active {
  border-color: rgba(var(--tblr-danger-rgb), 0.35);
  background: rgba(var(--tblr-danger-rgb), 0.08);
}

.timeline-frieze-time {
  font-size: 0.72rem;
  color: var(--tblr-secondary);
}

.timeline-frieze-count {
  font-size: 0.72rem;
  font-weight: 600;
}

.timeline-groups {
  display: flex;
  flex-direction: column;
}

.timeline-group {
  background: var(--tblr-bg-surface);
}

.timeline-group-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 0.75rem;
  flex-wrap: wrap;
  background: var(--tblr-bg-surface-secondary);
  border-bottom: 1px solid var(--tblr-border-color);
}

.timeline-group-kpis {
  display: flex;
  gap: 0.35rem;
  flex-wrap: wrap;
}

.timeline-group-events {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}

.timeline-status-breakdown {
  display: flex;
  align-items: center;
  gap: 0.4rem;
  flex-wrap: wrap;
}

.timeline-status-group {
  border: 1px solid var(--tblr-border-color);
  border-radius: 0.6rem;
  padding: 0.5rem;
  background: var(--tblr-bg-surface);
}

.timeline-status-group-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.6rem;
  margin-bottom: 0.5rem;
}

.timeline-status-group-grid {
  display: grid;
  gap: 0.55rem;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 320px), 1fr));
}

.timeline-event-card {
  border: 1px solid var(--tblr-border-color);
  border-radius: 0.6rem;
  padding: 0.55rem 0.65rem;
  background: var(--tblr-bg-surface);
}

.timeline-event-topline {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.6rem;
  flex-wrap: wrap;
  margin-bottom: 0.35rem;
}

.timeline-event-path {
  margin-bottom: 0.35rem;
  overflow-wrap: anywhere;
}

.timeline-event-meta {
  display: grid;
  grid-template-columns: 1fr;
  gap: 0.25rem;
}

@media (max-width: 992px) {
  .timeline-modal {
    width: min(1400px, 100vw);
    height: 100dvh;
    border-radius: 0;
  }

  .timeline-kpis {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 640px) {
  .timeline-modal {
    height: 100dvh;
    border-radius: 0;
  }

  .timeline-header.card-header {
    padding-top: 0.5rem;
    padding-bottom: 0.5rem;
  }

  .timeline-header .text-secondary.small {
    display: none;
  }

  .timeline-header .card-title {
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
    font-size: 0.9rem;
  }

  .timeline-header-actions {
    width: 100%;
    flex-wrap: nowrap;
    gap: 0.4rem;
  }

  .timeline-header-actions .form-select {
    flex: 0 0 auto;
    width: auto;
    min-width: 0;
    font-size: 0.8rem;
    padding-inline: 0.4rem;
  }

  .timeline-header-actions .btn-icon {
    flex: 0 0 auto;
  }

  .timeline-header-actions .btn-danger,
  .timeline-header-actions .btn-outline-danger {
    flex: 1 1 auto;
    font-size: 0.78rem;
    padding: 0.25rem 0.5rem;
  }

  .timeline-interval-label {
    display: none;
  }

  .timeline-controls {
    flex-direction: column;
    align-items: stretch;
    gap: 0.35rem;
  }

  .timeline-kpis {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0.3rem;
  }

  .timeline-kpi-chip {
    padding: 0.3rem 0.45rem;
  }

  .timeline-kpi-label {
    font-size: 0.67rem;
  }

  .timeline-kpi-value {
    font-size: 0.85rem;
  }

  .timeline-frieze {
    padding: 0.5rem 0.75rem;
  }

  .timeline-frieze-item {
    min-width: 52px;
    padding: 0.15rem 0.2rem;
  }

  .timeline-frieze-dot {
    width: 11px;
    height: 11px;
    border-width: 2px;
  }

  .timeline-frieze-time,
  .timeline-frieze-count {
    font-size: 0.65rem;
  }

  .timeline-group-header {
    padding-top: 0.35rem;
    padding-bottom: 0.35rem;
  }

  .timeline-group-kpis .badge:nth-child(n+3) {
    display: none;
  }

  .timeline-group-events {
    gap: 0.6rem;
  }

  .timeline-status-group-grid {
    grid-template-columns: 1fr;
  }

  .timeline-event-card {
    padding: 0.4rem 0.5rem;
  }

  .timeline-event-topline {
    margin-bottom: 0.2rem;
  }

  .timeline-event-path {
    margin-bottom: 0.2rem;
  }

  .timeline-event-meta {
    gap: 0.15rem;
  }
}
/* The frieze scrolls away with the requests, and the statistics fold. */
@media (max-width: 991.98px), (max-height: 600px) {
  .timeline-drawer-backdrop {
    padding: 0;
  }

  .timeline-frieze {
    position: static;
  }

  .timeline-controls-collapsible > summary {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 0.3rem 0;
    margin-bottom: 0.4rem;
    cursor: pointer;
    font-size: 0.78rem;
    color: var(--tblr-secondary);
    border-bottom: 1px solid var(--tblr-border-color);
    user-select: none;
    -webkit-tap-highlight-color: transparent;
  }

  .timeline-controls-collapsible:not([open]) .timeline-controls-toggle-arrow {
    transform: rotate(-90deg);
  }
}
</style>
