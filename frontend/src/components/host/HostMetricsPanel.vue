<template>
  <!-- Metric cards -->
  <div
    v-if="metrics"
    class="row row-cards mb-4 g-3"
  >
    <div class="col-6 col-lg-3">
      <div class="card card-sm h-100">
        <div class="card-body">
          <div class="subheader d-flex align-items-center gap-2">
            CPU ({{ metrics.cpu_cores }} CORES)
            <MetricsSourceBadge
              v-if="metricsSource === 'proxmox'"
              source="proxmox"
            />
          </div>
          <div
            class="h2 mb-0"
            :class="cpuColor(metrics.cpu_usage_percent)"
          >
            {{ metrics.cpu_usage_percent?.toFixed(1) }}%
          </div>
          <div
            v-if="metricsSource !== 'proxmox'"
            class="text-secondary small"
          >
            {{ metrics.cpu_model }}
          </div>
          <div
            v-if="hasCpuTemp"
            class="mt-2 pt-2 border-top d-flex align-items-center gap-2"
          >
            <span class="text-muted small">Temp:</span>
            <span :class="['text-sm fw-semibold', getTemperatureColorClass(metrics.cpu_temperature)]">
              {{ `${(metrics.cpu_temperature ?? 0).toFixed(1)}°C` }}
            </span>
          </div>
        </div>
      </div>
    </div>
    <div class="col-6 col-lg-3">
      <div class="card card-sm h-100">
        <div class="card-body">
          <div class="subheader d-flex align-items-center gap-2">
            RAM
            <MetricsSourceBadge
              v-if="metricsSource === 'proxmox'"
              source="proxmox"
            />
          </div>
          <div
            class="h2 mb-0"
            :class="memColor(metrics.memory_percent)"
          >
            {{ metrics.memory_percent?.toFixed(1) }}%
          </div>
          <div class="text-secondary small">
            {{ formatBytes(metrics.memory_used) }} / {{ formatBytes(metrics.memory_total) }}
          </div>
        </div>
      </div>
    </div>
    <div class="col-6 col-lg-3">
      <div class="card card-sm h-100">
        <div class="card-body">
          <div class="subheader">
            UPTIME
          </div>
          <div class="h2 mb-0 text-primary">
            {{ formatUptime(metrics.uptime) }}
          </div>
        </div>
      </div>
    </div>
    <div class="col-6 col-lg-3">
      <div class="card card-sm h-100">
        <div class="card-body">
          <div class="subheader">
            LOAD AVG
          </div>
          <div class="h2 mb-0">
            {{ metrics.load_avg_1?.toFixed(2) }}
          </div>
          <div class="text-secondary small">
            {{ metrics.load_avg_5?.toFixed(2) }} / {{ metrics.load_avg_15?.toFixed(2) }}
          </div>
        </div>
      </div>
    </div>
  </div>

  <!-- CPU / Memory charts -->
  <div class="d-flex align-items-center justify-content-between flex-wrap gap-2 mb-3">
    <div class="subheader mb-0">
      {{ t('host.metricsHistoryTitle') }}
    </div>
    <div class="d-flex align-items-center gap-2">
      <span
        v-if="historyLoading"
        class="spinner-border spinner-border-sm text-muted"
      />
      <div class="btn-group btn-group-sm">
        <button
          v-for="opt in timeRangeOptions"
          :key="opt.hours"
          type="button"
          :class="chartHours === opt.hours ? 'btn btn-primary' : 'btn'"
          @click="loadHistory(opt.hours)"
        >
          {{ opt.label }}
        </button>
      </div>
    </div>
  </div>

  <div class="row row-cards mb-4">
    <div class="col-lg-6">
      <div class="card h-100">
        <div class="card-header">
          <h3 class="card-title mb-0">
            CPU
          </h3>
        </div>
        <div class="card-body host-chart-body">
          <ApexChart
            v-if="cpuSeries && cpuChartOptions"
            ref="cpuChartRef"
            type="area"
            height="100%"
            :options="cpuChartOptions"
            :series="cpuSeries"
          />
          <LoadingSkeleton
            v-else-if="initialLoading"
            variant="chart"
          />
          <div
            v-else
            class="h-100 d-flex align-items-center justify-content-center text-secondary"
          >
            {{ t('common.noData') }}
          </div>
        </div>
      </div>
    </div>
    <div class="col-lg-6">
      <div class="card h-100">
        <div class="card-header">
          <h3 class="card-title mb-0">
            {{ t('host.metricsMemoryTitle') }}
          </h3>
        </div>
        <div class="card-body host-chart-body">
          <ApexChart
            v-if="memSeries && memChartOptions"
            ref="memChartRef"
            type="area"
            height="100%"
            :options="memChartOptions"
            :series="memSeries"
          />
          <LoadingSkeleton
            v-else-if="initialLoading"
            variant="chart"
          />
          <div
            v-else
            class="h-100 d-flex align-items-center justify-content-center text-secondary"
          >
            {{ t('common.noData') }}
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, shallowRef, onMounted, watch, toRef } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ApexOptions } from 'apexcharts'
import MetricsSourceBadge from '../common/MetricsSourceBadge.vue'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import { fetchMetricsHistory, type MetricsHistoryPoint } from '../../composables/useHostMetricsHistory'
import dayjs from '../../utils/dayjs'
import { getApexChartPalette, AsyncApexChart as ApexChart, type ApexChartInstance } from '../../utils/apexChartTheme'
import { clampTimestamp, getMinPointTimestamp, getMaxPointTimestamp, formatChartTimestamp, chartTimeDetail } from '../../utils/chartTimeAxis'
import { getMetricColorClass, getTemperatureColorClass } from '../../utils/metricColor'
import { formatUptime, formatBytes as formatBytesShared } from '../../utils/formatters'

interface MetricsData {
  cpu_cores?: number
  cpu_usage_percent?: number
  cpu_model?: string
  cpu_temperature?: number
  memory_percent?: number
  memory_used?: number
  memory_total?: number
  uptime?: number
  load_avg_1?: number
  load_avg_5?: number
  load_avg_15?: number
}

type HistoryPoint = MetricsHistoryPoint

interface ChartPoint { x: number; y: number }
interface MemChartPoint extends ChartPoint { memory_used?: number; memory_total?: number }

const props = withDefaults(defineProps<{
  hostId: string
  metrics?: MetricsData | null
  metricsSource?: string
  proxmoxGuestId?: string | null
  refreshTick?: number
}>(), {
  metrics: null,
  metricsSource: 'agent',
  proxmoxGuestId: null,
  refreshTick: 0,
})

const { t } = useI18n()
const chartHours = ref(24)
const historyLoading = ref(false)
const initialLoading = ref(false)
const metricsHistory = ref<HistoryPoint[]>([])
const cpuPoints = ref<ChartPoint[]>([])
const memPoints = ref<MemChartPoint[]>([])
const cpuSeries = shallowRef<{ name: string; data: ChartPoint[] }[] | null>(null)
const memSeries = shallowRef<{ name: string; data: MemChartPoint[] }[] | null>(null)
const cpuChartOptions = shallowRef<ApexOptions | null>(null)
const memChartOptions = shallowRef<ApexOptions | null>(null)
const cpuChartRef = ref<ApexChartInstance | null>(null)
const memChartRef = ref<ApexChartInstance | null>(null)

const hasCpuTemp = computed(() => Number(props.metrics?.cpu_temperature) > 0)

const timeRangeOptions = computed(() => [
  { hours: 1,    label: t('monitoring.timeRange1h') },
  { hours: 6,    label: t('monitoring.timeRange6h') },
  { hours: 24,   label: t('monitoring.timeRange24h') },
  { hours: 168,  label: t('monitoring.timeRange7d') },
  { hours: 720,  label: t('monitoring.timeRange30d') },
  { hours: 2160, label: t('monitoring.timeRange90d') },
  { hours: 8760, label: t('monitoring.timeRange1y') },
])

// Built once (on first data load) rather than as a `computed` over
// cpuPoints/memPoints: vue3-apexcharts clones the whole `:options` prop via
// JSON.parse(JSON.stringify(...)) on every *reactive* update after mount
// (see its scheduleUpdate/copyData) — which silently drops every function
// (labels.formatter, tooltip.custom) since JSON can't represent them. That
// path is only exercised when the `options` object's *identity* changes;
// keeping it stable after the initial build means later data refreshes flow
// through the (function-free, always-safe) `:series` prop only. The
// time-range window (xaxis.min/max) still needs to move as new data arrives
// — pushed via the exposed updateOptions() method directly (bypasses the
// wrapper's buggy watcher entirely, since we call the real ApexCharts
// instance ourselves with a plain partial-update object).
function buildCpuChartOptions(): ApexOptions {
  const palette = getApexChartPalette()
  return {
    chart: { type: 'area', background: 'transparent', toolbar: { show: false }, zoom: { enabled: false }, animations: { enabled: false }, parentHeightOffset: 0 },
    theme: { mode: 'dark' },
    colors: [palette.cpu],
    fill: { type: 'solid', opacity: 0.12 },
    stroke: { curve: 'smooth', width: 2 },
    markers: { size: 0, hover: { size: 4 } },
    dataLabels: { enabled: false },
    legend: { show: false },
    grid: { borderColor: palette.grid, strokeDashArray: 0 },
    xaxis: {
      type: 'datetime',
      min: getMinPointTimestamp(cpuPoints.value),
      max: getMaxPointTimestamp(cpuPoints.value),
      labels: { style: { colors: palette.tickText }, formatter: (v: string) => formatChartTime(Number(v)) },
      axisBorder: { show: false },
      axisTicks: { show: false },
      tooltip: { enabled: false },
    },
    yaxis: { min: 0, max: 100, labels: { style: { colors: palette.tickText }, formatter: (v: number) => `${v.toFixed(0)}%` } },
    tooltip: {
      x: { formatter: (v: number) => formatChartTime(v) },
      y: { formatter: (v: number) => `${v.toFixed(1)}%` },
    },
  }
}

function buildMemChartOptions(): ApexOptions {
  const palette = getApexChartPalette()
  return {
    chart: { type: 'area', background: 'transparent', toolbar: { show: false }, zoom: { enabled: false }, animations: { enabled: false }, parentHeightOffset: 0 },
    theme: { mode: 'dark' },
    colors: [palette.ram],
    fill: { type: 'solid', opacity: 0.12 },
    stroke: { curve: 'smooth', width: 2 },
    markers: { size: 0, hover: { size: 4 } },
    dataLabels: { enabled: false },
    legend: { show: false },
    grid: { borderColor: palette.grid, strokeDashArray: 0 },
    xaxis: {
      type: 'datetime',
      min: getMinPointTimestamp(memPoints.value),
      max: getMaxPointTimestamp(memPoints.value),
      labels: { style: { colors: palette.tickText }, formatter: (v: string) => formatChartTime(Number(v)) },
      axisBorder: { show: false },
      axisTicks: { show: false },
      tooltip: { enabled: false },
    },
    yaxis: { min: 0, max: 100, labels: { style: { colors: palette.tickText }, formatter: (v: number) => `${v.toFixed(0)}%` } },
    tooltip: {
      x: { formatter: (v: number) => formatChartTime(v) },
      y: {
        formatter: (v: number, opts?: { dataPointIndex: number }) => {
          const p = opts ? memPoints.value[opts.dataPointIndex] : undefined
          const pct = v.toFixed(1)
          return p?.memory_used && p?.memory_total
            ? `${pct}%  (${formatBytes(p.memory_used)} / ${formatBytes(p.memory_total)})`
            : `${pct}%`
        },
      },
    },
  }
}

function formatBytes(bytes: number | undefined): string {
  return formatBytesShared(bytes || 0)
}

function cpuColor(pct: number | undefined): string {
  return pct ? getMetricColorClass(pct) : 'text-secondary'
}

function memColor(pct: number | undefined): string {
  return pct ? getMetricColorClass(pct) : 'text-secondary'
}

function formatChartTime(timestamp: number | string | undefined): string {
  return formatChartTimestamp(timestamp, chartTimeDetail(chartHours.value))
}

function toChartPoint(metric: HistoryPoint, field: keyof HistoryPoint): { x: number; y: number } | null {
  const timestamp = clampTimestamp(dayjs(metric.timestamp).valueOf())
  const value = metric[field] as number | undefined
  if (!Number.isFinite(timestamp) || value == null) return null
  return { x: timestamp, y: value }
}

let refreshTimer: ReturnType<typeof setTimeout> | null = null
watch(() => props.refreshTick, () => {
  if (refreshTimer) clearTimeout(refreshTimer)
  refreshTimer = setTimeout(() => {
    refreshTimer = null
    void loadHistory(chartHours.value)
  }, 400)
})

async function loadHistory(hours: number): Promise<void> {
  chartHours.value = hours
  if (!cpuSeries.value && !memSeries.value) initialLoading.value = true
  historyLoading.value = true
  try {
    const history = await fetchMetricsHistory(props.hostId, hours, props.metricsSource, props.proxmoxGuestId)
    metricsHistory.value = history
    if (!history.length) { cpuSeries.value = null; memSeries.value = null; return }
    buildCharts()
  } catch (e: unknown) {
    const err = e as { response?: { data?: unknown }; message?: string }
    console.error(`Failed to fetch metrics history (${hours}h):`, err?.response?.data || err?.message)
  } finally {
    initialLoading.value = false
    historyLoading.value = false
  }
}

function buildCharts(): void {
  cpuPoints.value = metricsHistory.value
    .map(m => toChartPoint(m, 'cpu_usage_percent'))
    .filter((p): p is ChartPoint => p != null)

  memPoints.value = metricsHistory.value
    .map((m): MemChartPoint | null => {
      const base = toChartPoint(m, 'memory_percent')
      if (!base) return null
      return { ...base, memory_used: m.memory_used, memory_total: m.memory_total }
    })
    .filter((p): p is MemChartPoint => p != null)

  cpuSeries.value = [{ name: 'CPU', data: cpuPoints.value }]
  memSeries.value = [{ name: t('host.metricsMemoryTitle'), data: memPoints.value }]

  if (!cpuChartOptions.value) {
    cpuChartOptions.value = buildCpuChartOptions()
  } else {
    cpuChartRef.value?.updateOptions(
      { xaxis: { min: getMinPointTimestamp(cpuPoints.value), max: getMaxPointTimestamp(cpuPoints.value) } },
      false, false,
    )
  }

  if (!memChartOptions.value) {
    memChartOptions.value = buildMemChartOptions()
  } else {
    memChartRef.value?.updateOptions(
      { xaxis: { min: getMinPointTimestamp(memPoints.value), max: getMaxPointTimestamp(memPoints.value) } },
      false, false,
    )
  }
}

// Reload chart when the metrics source changes (e.g. user switches agent ↔ proxmox).
watch(toRef(props, 'metricsSource'), () => loadHistory(chartHours.value))

onMounted(() => loadHistory(24))
</script>

<style scoped>
.host-chart-body {
  height: 13rem;
}
</style>
