<template>
  <div>
    <PageRefreshBar
      v-if="!hideRefreshBar"
      v-model="autoRefresh"
      :label="t('monitoring.certTypeToggle')"
      :interval-sec="REFRESH_SEC"
      :last-updated-at="lastUpdatedAt"
    />

    <MonitoringSectionSkeleton
      v-if="loading && !cert"
      kind="cert"
      :compact="compact"
    />

    <div
      v-if="error"
      class="alert alert-danger mb-3"
    >
      {{ error }}
    </div>

    <template v-else-if="cert">
      <!-- KPI row -->
      <div class="row row-cards mb-3">
        <div :class="kpiColumn">
          <div class="card card-sm h-100">
            <div class="card-body">
              <div class="subheader">
                {{ t('monitoring.statusColumn') }}
              </div>
              <div
                class="h2 mb-0 mt-1"
                :class="statusColor"
              >
                {{ statusLabel }}
              </div>
            </div>
          </div>
        </div>
        <div :class="kpiColumn">
          <div class="card card-sm h-100">
            <div class="card-body">
              <div class="subheader">
                {{ t('monitoring.expirationLabel') }}
              </div>
              <div
                class="h2 mb-0 mt-1"
                :class="daysColor"
              >
                {{ daysLabel }}
              </div>
              <div class="text-secondary small">
                {{ cert.valid_to ? formatDate(cert.valid_to) : '—' }}
              </div>
            </div>
          </div>
        </div>
        <div :class="kpiColumn">
          <div class="card card-sm h-100">
            <div class="card-body">
              <div class="subheader">
                {{ t('monitoring.validSinceLabel') }}
              </div>
              <div class="h3 mb-0 mt-1">
                {{ cert.valid_from ? formatDate(cert.valid_from) : '—' }}
              </div>
            </div>
          </div>
        </div>
        <div :class="kpiColumn">
          <div class="card card-sm h-100">
            <div class="card-body">
              <div class="subheader">
                {{ t('monitoring.lastCheckedColumn') }}
              </div>
              <div class="h3 mb-0 mt-1">
                <RelativeTime
                  v-if="cert.last_checked_at"
                  :date="cert.last_checked_at"
                />
                <span
                  v-else
                  class="text-secondary"
                >{{ t('monitoring.neverLabel') }}</span>
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- Cert details -->
      <div class="row row-cards mb-3">
        <div :class="detailColumn">
          <div class="card h-100">
            <div class="card-header d-flex align-items-center justify-content-between">
              <h3 class="card-title mb-0">
                {{ t('monitoring.certDetailsTitle') }}
              </h3>
              <button
                v-if="can('monitoring.manage')"
                type="button"
                class="btn btn-sm btn-outline-primary"
                :disabled="checking"
                @click="checkNow"
              >
                <span
                  v-if="checking"
                  class="spinner-border spinner-border-sm me-1"
                  aria-hidden="true"
                />
                <IconRefresh
                  v-else
                  :size="14"
                  class="icon me-1"
                />
                {{ t('monitoring.checkNowButton') }}
              </button>
            </div>
            <div class="card-body">
              <div class="datagrid">
                <div class="datagrid-item">
                  <div class="datagrid-title">
                    {{ t('monitoring.subjectLabel') }}
                  </div>
                  <div class="datagrid-content text-break">
                    {{ shortDN(cert.subject) || '—' }}
                  </div>
                </div>
                <div class="datagrid-item">
                  <div class="datagrid-title">
                    {{ t('monitoring.issuerLabel') }}
                  </div>
                  <div class="datagrid-content text-break">
                    {{ shortDN(cert.issuer) || '—' }}
                  </div>
                </div>
                <div class="datagrid-item">
                  <div class="datagrid-title">
                    {{ t('monitoring.serialNumberLabel') }}
                  </div>
                  <div class="datagrid-content font-monospace small text-break">
                    {{ cert.serial_number || '—' }}
                  </div>
                </div>
                <div class="datagrid-item">
                  <div class="datagrid-title">
                    {{ t('monitoring.sanDnsLabel') }}
                  </div>
                  <div class="datagrid-content">
                    <template v-if="cert.dns_names && cert.dns_names.length">
                      <code
                        v-for="n in cert.dns_names"
                        :key="n"
                        class="me-1 small"
                      >{{ n }}</code>
                    </template>
                    <span
                      v-else
                      class="text-secondary"
                    >—</span>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>

        <div
          v-if="cert.last_error"
          :class="detailColumn"
        >
          <div
            class="card h-100"
            :class="{ 'border-danger': cert.enabled }"
            data-test="cert-error"
          >
            <div
              class="card-header"
              :class="{ 'text-danger': cert.enabled }"
            >
              <h3 class="card-title mb-0">
                {{ t('monitoring.verificationErrorTitle') }}
              </h3>
            </div>
            <div class="card-body">
              <p
                class="mb-0"
                :class="cert.enabled ? 'text-danger' : 'text-secondary'"
              >
                {{ cert.last_error }}
              </p>
            </div>
          </div>
        </div>
      </div>

      <!-- Renewal timeline -->
      <div class="card">
        <div class="card-header d-flex align-items-center justify-content-between">
          <h3 class="card-title mb-0">
            {{ t('monitoring.renewalHistoryTitle') }}
          </h3>
          <small class="text-secondary">{{ t('monitoring.versionsDetectedCount', { count: events.length }, events.length) }}</small>
        </div>

        <div
          v-if="loadingEvents && !events.length"
          class="card-body"
        >
          <LoadingSkeleton variant="list" />
        </div>

        <div
          v-else-if="!events.length"
          class="card-body"
        >
          <EmptyState
            :title="t('monitoring.noRenewalsTitle')"
            :subtitle="t('monitoring.noRenewalsSubtitle')"
          />
        </div>

        <div
          v-else
          class="table-responsive scroll-table"
        >
          <table class="table table-vcenter card-table">
            <thead class="sticky-md-top">
              <tr>
                <th>{{ t('monitoring.detectedOnColumn') }}</th>
                <th>{{ t('monitoring.validFromColumn') }}</th>
                <th>{{ t('monitoring.validToColumn') }}</th>
                <th>{{ t('monitoring.durationColumn') }}</th>
                <th>{{ t('monitoring.issuerLabel') }}</th>
                <th>{{ t('monitoring.serialNumberLabel') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="(ev, idx) in pagedEvents"
                :key="ev.id"
              >
                <td class="text-secondary small">
                  <RelativeTime :date="ev.detected_at" />
                  <div class="text-muted small">
                    {{ formatDate(ev.detected_at) }}
                  </div>
                </td>
                <td class="text-secondary small">
                  {{ ev.valid_from ? formatDate(ev.valid_from) : '—' }}
                </td>
                <td class="text-secondary small">
                  <span :class="idx === 0 ? daysColor : ''">
                    {{ ev.valid_to ? formatDate(ev.valid_to) : '—' }}
                  </span>
                </td>
                <td class="text-secondary small">
                  {{ certDuration(ev.valid_from, ev.valid_to) }}
                </td>
                <td class="text-secondary small">
                  {{ shortDN(ev.issuer) || '—' }}
                </td>
                <td class="font-monospace small text-secondary text-break">
                  {{ ev.serial_number }}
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
  </div>
</template>

<script setup lang="ts">
import { computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconRefresh } from '@tabler/icons-vue'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import MonitoringSectionSkeleton from './MonitoringSectionSkeleton.vue'
import EmptyState from '../EmptyState.vue'
import ListFooter from '../../shared/ui/ListFooter.vue'
import { usePagination } from '../../composables/usePagination'
import RelativeTime from '../RelativeTime.vue'
import PageRefreshBar from '../PageRefreshBar.vue'
import { useSSLCertificateDetail } from '../../composables/useSSLCertificateDetail'
import { can } from '../../shared/auth'
import type { SSLCertificate } from '../../types/ssl'

// hideRefreshBar/autoRefresh: set together by MonitoringHostDetailView when
// both a probe and a cert are configured, so the two sections share one
// PageRefreshBar instead of each rendering its own "last updated" + dot.
// Neither is passed by the standalone /monitoring/ssl/:id route, which keeps
// its own independent bar exactly as before.
const { t } = useI18n()

const props = defineProps<{
  certId: string
  hideRefreshBar?: boolean
  autoRefresh?: boolean
  /** Shares the width with the other section. */
  compact?: boolean
}>()
const kpiColumn = computed(() => (props.compact ? 'col-6' : 'col-6 col-md-3'))
const detailColumn = computed(() => (props.compact ? 'col-12' : 'col-md-6'))
const emit = defineEmits<{
  (e: 'loaded', cert: SSLCertificate | null): void
  (e: 'update:autoRefresh', value: boolean): void
}>()

// Gated on hideRefreshBar, not on `props.autoRefresh === undefined`: Vue
// casts an optional `boolean` prop that isn't bound at all (every caller
// except MonitoringHostDetailView's merged-bar case) to `false`, not
// `undefined` — checking the raw value here would permanently freeze
// autoRefresh off on every standalone route. hideRefreshBar and autoRefresh
// are always set together by the one caller that uses either.
const autoRefreshOverride = props.hideRefreshBar ? computed({
  get: () => props.autoRefresh as boolean,
  set: (v) => emit('update:autoRefresh', v),
}) : undefined

const {
  cert,
  events,
  loading,
  loadingEvents,
  checking,
  error,
  autoRefresh,
  lastUpdatedAt,
  REFRESH_SEC,
  formatDate,
  shortDN,
  certDuration,
  statusLabel,
  statusColor,
  daysColor,
  daysLabel,
  checkNow,
} = useSSLCertificateDetail(props.certId, autoRefreshOverride)

const { pagedItems: pagedEvents, footer, setPage, nextPage } = usePagination({
  items: events,
  pageSize: 25,
  allFromTablet: true,
})

watch(cert, (c) => emit('loaded', c), { immediate: true })

// Read by MonitoringHostDetailView's merged PageRefreshBar to compute the
// most-recent of this section's and UptimeDetailSection's own lastUpdatedAt.
defineExpose({ lastUpdatedAt })
</script>
