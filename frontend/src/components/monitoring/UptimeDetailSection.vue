<template>
  <div>
    <PageRefreshBar
      v-if="!hideRefreshBar"
      v-model="autoRefresh"
      :label="t('monitoring.probeTypeToggle')"
      :interval-sec="PROBE_REFRESH_SEC"
      :last-updated-at="lastUpdatedAt"
    />

    <MonitoringSectionSkeleton
      v-if="loading && !probe"
      kind="probe"
      :compact="compact"
    />

    <template v-else-if="probe">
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
              <div
                v-if="!probe.enabled"
                class="small text-secondary"
                data-test="last-checked"
              >
                {{ t('monitoring.lastCheckedColumn') }}
                <RelativeTime
                  v-if="probe.last_checked_at"
                  :date="probe.last_checked_at"
                />
                <span v-else>{{ t('monitoring.neverLabel') }}</span>
              </div>
              <div
                v-if="downSince"
                class="small"
                data-test="down-since"
              >
                <div>{{ t('monitoring.downSince', { date: formatDateTime(downSince) }) }}</div>
                <RelativeTime
                  class="text-secondary"
                  :date="downSince"
                />
                <div
                  v-if="probe.last_error"
                  class="text-danger text-break"
                >
                  {{ probe.last_error }}
                </div>
              </div>
            </div>
          </div>
        </div>
        <div :class="kpiColumn">
          <div class="card card-sm h-100">
            <div class="card-body">
              <div class="subheader">
                {{ t('monitoring.uptimeChartTitle', { window: currentWindowLabel }) }}
              </div>
              <div class="h2 mb-0 mt-1">
                <span
                  v-if="statsLoading"
                  class="spinner-border spinner-border-sm"
                />
                <template v-else>
                  {{ stats?.total_checks ? stats.uptime_percent.toFixed(2) + '%' : '—' }}
                </template>
              </div>
              <div class="text-secondary small">
                {{ stats ? `${stats.successful_checks} OK / ${stats.total_checks} checks` : '' }}
              </div>
            </div>
          </div>
        </div>
        <div :class="kpiColumn">
          <div class="card card-sm h-100">
            <div class="card-body">
              <div class="subheader">
                {{ t('monitoring.avgLatencyLabel') }}
              </div>
              <div class="h2 mb-0 mt-1">
                {{ stats?.total_checks ? Math.round(stats.avg_latency_ms) + ' ms' : '—' }}
              </div>
              <div class="text-secondary small">
                P95: {{ stats?.total_checks ? stats.p95_latency_ms + ' ms' : '—' }}
              </div>
            </div>
          </div>
        </div>
        <div :class="kpiColumn">
          <div class="card card-sm h-100">
            <div class="card-body">
              <div class="subheader">
                {{ t('monitoring.consecutiveFailuresLabel') }}
              </div>
              <div
                class="h2 mb-0 mt-1"
                :class="probe.enabled && (probe.consecutive_failures ?? 0) > 0 ? 'text-danger' : ''"
              >
                {{ probe.consecutive_failures }}
              </div>
            </div>
          </div>
        </div>
      </div>

      <div class="card mb-3">
        <div class="card-header d-flex align-items-center justify-content-between">
          <h3 class="card-title mb-0">
            {{ t('monitoring.availabilityTitle') }}
          </h3>
          <div class="d-flex align-items-center gap-2">
            <span
              v-if="statsLoading"
              class="spinner-border spinner-border-sm text-muted"
            />
            <div class="btn-group btn-group-sm">
              <button
                v-for="w in STATS_WINDOWS"
                :key="w.hours"
                type="button"
                class="btn"
                :class="statsWindow === w.hours ? 'btn-primary' : ''"
                @click="setStatsWindow(w.hours)"
              >
                {{ t(w.labelKey) }}
              </button>
            </div>
          </div>
        </div>
        <div class="card-body">
          <div
            v-if="heartbeatBar.length"
            class="tracking"
          >
            <div
              v-for="b in heartbeatBar"
              :key="b.bucket_start"
              class="tracking-block min-w-0 cursor-pointer"
              :class="bucketColorClass(b)"
              :title="bucketTitle(b)"
              @click="pickedBucket = b"
            />
          </div>
          <div
            v-else
            class="text-secondary small"
          >
            {{ t('monitoring.noChecksYet') }}
          </div>
          <div class="d-flex justify-content-between text-secondary small mt-1">
            <span>{{ heartbeatBar.length ? formatDateTime(heartbeatBar[0].bucket_start) : '' }}</span>
            <span>{{ t('monitoring.nowLabel') }}</span>
          </div>
          <div
            v-if="pickedBucket"
            class="small mt-1"
            data-test="picked-bucket"
            aria-live="polite"
          >
            {{ bucketTitle(pickedBucket) }}
          </div>
        </div>
      </div>

      <div class="card mb-3">
        <div class="card-header d-flex align-items-center justify-content-between">
          <h3 class="card-title mb-0">
            {{ t('monitoring.latencyChartTitle', { window: currentWindowLabel }) }}
          </h3>
          <div class="d-flex align-items-center gap-2">
            <span
              v-if="statsLoading"
              class="spinner-border spinner-border-sm text-muted"
            />
            <div class="btn-group btn-group-sm">
              <button
                v-for="w in STATS_WINDOWS"
                :key="w.hours"
                type="button"
                class="btn"
                :class="statsWindow === w.hours ? 'btn-primary' : ''"
                @click="setStatsWindow(w.hours)"
              >
                {{ t(w.labelKey) }}
              </button>
            </div>
          </div>
        </div>
        <div
          class="card-body chart-lg position-relative"
          data-test="latency-chart"
        >
          <ApexChart
            v-if="chartData"
            type="area"
            height="100%"
            :options="chartOptions"
            :series="chartData.series"
          />
          <LoadingSkeleton
            v-else-if="loading || statsLoading"
            variant="chart"
            class="position-absolute top-0 start-0"
          />
          <div
            v-else
            class="text-secondary small"
          >
            {{ t('monitoring.noChecksYet') }}
          </div>
        </div>
      </div>

      <div class="card">
        <div class="card-header d-flex align-items-center justify-content-between">
          <h3 class="card-title mb-0">
            {{ t('monitoring.recentHistoryTitle') }}
          </h3>
          <small class="text-secondary">
            {{ t('monitoring.sequencesOfChecksCount', { count: groupedResults.length, total: results.length }, groupedResults.length) }}
          </small>
        </div>
        <div class="table-responsive scroll-table">
          <table
            class="table table-vcenter card-table table-mobile-md"
            role="table"
          >
            <thead class="sticky-md-top">
              <tr>
                <th>{{ t('monitoring.periodColumn') }}</th>
                <th>{{ t('monitoring.resultColumn') }}</th>
                <th>{{ t('monitoring.httpStatusColumn') }}</th>
                <th>{{ t('monitoring.latencyColumn') }}</th>
                <th>{{ t('monitoring.checksColumn') }}</th>
                <th>{{ t('monitoring.errorColumn') }}</th>
              </tr>
            </thead>
            <tbody role="rowgroup">
              <tr
                v-for="g in pagedResults"
                :key="g.key"
                class="flex-row flex-wrap"
                role="row"
              >
                <td
                  class="text-secondary small col-8 col-md-auto order-first"
                  role="cell"
                >
                  <div class="d-inline d-md-block">
                    {{ formatDateTime(g.from) }}
                  </div>
                  <div
                    v-if="g.count > 1"
                    class="d-inline d-md-block text-muted ms-1 ms-md-0"
                  >
                    → {{ periodEnd(g) }}
                  </div>
                </td>
                <td
                  class="col-4 col-md-auto order-first text-end text-md-start"
                  role="cell"
                >
                  <span :class="['badge', g.success ? 'bg-success-lt text-success' : 'bg-danger-lt text-danger']">
                    {{ g.success ? t('monitoring.tickOkLabel') : t('monitoring.tickKoLabel') }}
                  </span>
                </td>
                <td
                  class="col-4 col-md-auto"
                  role="cell"
                  data-label="HTTP"
                >
                  {{ g.statusCode ?? '—' }}
                </td>
                <td
                  class="col-4 col-md-auto"
                  role="cell"
                  :data-label="t('monitoring.latencyColumn')"
                >
                  <template v-if="g.minLatency === g.maxLatency">
                    {{ g.minLatency }} ms
                  </template>
                  <template v-else>
                    <span :title="`min ${g.minLatency} / avg ${g.avgLatency} / max ${g.maxLatency}`">
                      {{ g.minLatency }}–{{ g.maxLatency }} ms
                    </span>
                  </template>
                </td>
                <td
                  class="col-4 col-md-auto"
                  role="cell"
                  :data-label="t('monitoring.checksColumn')"
                >
                  <span class="badge bg-secondary-lt text-secondary">×{{ g.count }}</span>
                </td>
                <td
                  class="small col-12 col-md-auto"
                  :class="[g.success ? 'text-secondary' : 'text-danger', { 'd-none d-md-table-cell': !g.error }]"
                  role="cell"
                >
                  {{ g.error || '' }}
                </td>
              </tr>
              <tr v-if="!results.length">
                <td colspan="6">
                  <EmptyState :title="probe.enabled ? t('monitoring.noResultsYet', { sec: probe.interval_sec }) : t('monitoring.noChecksYet')" />
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <ListFooter
          v-bind="footer"
          :manual="compact"
          @select="setPage"
          @more="nextPage"
        />
      </div>
    </template>

    <div
      v-else-if="error"
      class="alert alert-danger"
    >
      {{ error }}
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, watch, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ApexOptions } from 'apexcharts'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import RelativeTime from '../RelativeTime.vue'
import { useDownSince } from '../../modules/monitoring/public'
import { probeHasIssue } from '../../utils/monitoringRows'
import MonitoringSectionSkeleton from './MonitoringSectionSkeleton.vue'
import PageRefreshBar from '../PageRefreshBar.vue'
import EmptyState from '../EmptyState.vue'
import ListFooter from '../../shared/ui/ListFooter.vue'
import { usePagination } from '../../composables/usePagination'
import { formatDate, formatDateTime, formatTime } from '../../utils/formatters'
import { formatChartTimestamp } from '../../utils/chartTimeAxis'
import { getApexChartPalette, AsyncApexChart as ApexChart } from '../../utils/apexChartTheme'
import { useUptimeProbeDetail, STATS_WINDOWS } from '../../composables/useUptimeProbeDetail'
import type { UptimeProbe, UptimeHistoryBucket } from '../../types/generated'

// hideRefreshBar/autoRefresh: set together by MonitoringHostDetailView when
// both a probe and a cert are configured, so the two sections share one
// PageRefreshBar instead of each rendering its own "last updated" + dot.
// Neither is passed by the standalone /monitoring/probes/:id route, which
// keeps its own independent bar exactly as before.
const { t } = useI18n()

const props = defineProps<{
  probeId: string
  hideRefreshBar?: boolean
  autoRefresh?: boolean
  /** Shares the width with the other section. */
  compact?: boolean
}>()
const downSinceByProbe = useDownSince()
// The board may lag behind a probe that has just recovered.
const downSince = computed(() => (probe.value && probeHasIssue(probe.value) ? downSinceByProbe.value[probe.value.id] : undefined))
const kpiColumn = computed(() => (props.compact ? 'col-6' : 'col-6 col-md-3'))
const emit = defineEmits<{
  (e: 'loaded', probe: UptimeProbe | null): void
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

function bucketColorClass(b: UptimeHistoryBucket): string {
  if (b.total_checks === 0) return 'bg-secondary-lt'
  return b.down_checks > 0 ? 'bg-danger' : 'bg-success'
}

// The day is written once when the period does not leave it.
function periodEnd(g: { from: string; to: string }): string {
  return formatDate(g.from) === formatDate(g.to) ? formatTime(g.to) : formatDateTime(g.to)
}

function bucketTitle(b: UptimeHistoryBucket): string {
  const when = formatDateTime(b.bucket_start)
  if (b.total_checks === 0) return `${when} — ${t('monitoring.noCheckYetTitle')}`
  const outcome = b.down_checks > 0
    ? `${b.down_checks} ${t('monitoring.tickKoLabel')} / ${b.total_checks}`
    : `${b.up_checks} ${t('monitoring.tickOkLabel')}`
  const latency = b.up_checks > 0 ? ` — ${Math.round(b.avg_latency_ms)} ms ${t('monitoring.avgSuffix')}` : ''
  return `${when} — ${outcome}${latency}`
}

// The block last tapped: a finger has no hover.
const pickedBucket = ref<UptimeHistoryBucket | null>(null)

const currentWindowLabel = computed(() => {
  const win = STATS_WINDOWS.find((w) => w.hours === statsWindow.value)
  return win ? t(win.labelKey) : ''
})

const {
  probe,
  results,
  stats,
  loading,
  error,
  statsWindow,
  statsLoading,
  setStatsWindow,
  heartbeatBar,
  groupedResults,
  chartData,
  statusLabel,
  statusColor,
  autoRefresh,
  lastUpdatedAt,
  PROBE_REFRESH_SEC,
} = useUptimeProbeDetail(props.probeId, autoRefreshOverride)

// With the certificate under it (`compact`), the list waits for its button.
const { pagedItems: pagedResults, footer, setPage, nextPage } = usePagination({
  items: groupedResults,
  pageSize: 25,
  allFromTablet: true,
})

watch(probe, (p) => emit('loaded', p), { immediate: true })

// Read by MonitoringHostDetailView's merged PageRefreshBar to compute the
// most-recent of this section's and SslDetailSection's own lastUpdatedAt.
defineExpose({ lastUpdatedAt })

// The latency chart has a real time axis, so ApexCharts places as many labels
// as the card can hold. The options are built once and never reassigned:
// vue3-apexcharts JSON-clones them on a reactive update, which would drop the
// formatters. New data flows through `:series`, and the formatters read the
// selected window when they run.
function formatAxisLabel(value: number | string): string {
  return formatChartTimestamp(Number(value), statsWindow.value > 24 ? 'day' : 'time')
}

function formatTooltipTime(value: number): string {
  return formatChartTimestamp(value, statsWindow.value > 24 ? 'dayTime' : 'timeSeconds')
}

function buildChartOptions(): ApexOptions {
  const palette = getApexChartPalette()
  return {
    chart: { type: 'area', background: 'transparent', toolbar: { show: false }, zoom: { enabled: false }, animations: { enabled: false }, parentHeightOffset: 0 },
    theme: { mode: 'dark' },
    fill: { type: 'solid', opacity: 0.15 },
    stroke: { curve: 'smooth', width: 2 },
    markers: { size: 0, hover: { size: 4 } },
    dataLabels: { enabled: false },
    legend: { show: false },
    // Room for the half of the last label that hangs past the plot.
    grid: { borderColor: palette.grid, padding: { right: 24 } },
    xaxis: {
      type: 'datetime',
      labels: { style: { colors: palette.tickText }, datetimeUTC: false, hideOverlappingLabels: true, formatter: formatAxisLabel },
      axisBorder: { show: false },
      axisTicks: { show: false },
      tooltip: { enabled: false },
    },
    yaxis: { min: 0, labels: { style: { colors: palette.tickText }, formatter: (v: number) => `${Math.round(v)} ms` } },
    tooltip: {
      x: { formatter: formatTooltipTime },
      y: { formatter: (v: number) => (v != null ? `${Number(v)} ms` : '—') },
    },
  }
}

const chartOptions = buildChartOptions()
</script>
