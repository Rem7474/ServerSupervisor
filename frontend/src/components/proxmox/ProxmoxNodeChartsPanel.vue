<template>
  <div>
    <div class="d-flex align-items-center justify-content-between mb-3">
      <div class="subheader mb-0">
        {{ t('proxmox.rrdHistoryTitle') }}
      </div>
      <div
        v-if="!loading"
        class="btn-group btn-group-sm"
      >
        <button
          v-for="opt in timeframeOptions"
          :key="opt.value"
          type="button"
          :class="timeframe === opt.value ? 'btn btn-primary' : 'btn'"
          @click="$emit('timeframe-changed', opt.value)"
        >
          {{ t(opt.labelKey) }}
        </button>
      </div>
      <span
        v-else
        class="spinner-border spinner-border-sm text-muted"
      />
    </div>

    <div
      v-if="drawn.length"
      class="row row-cards mb-4"
    >
      <div
        v-for="chart in drawn"
        :key="chart.title"
        class="col-12 col-lg-4"
      >
        <RRDChartCard
          :title="chart.title"
          :series="chart.series || undefined"
          :options="chart.options"
        />
      </div>
    </div>
    <!-- One line per reason, not one empty card per curve. -->
    <div
      v-if="missing.length"
      class="card mb-4"
    >
      <div class="list-group list-group-flush">
        <div
          v-for="group in missing"
          :key="group.reason"
          class="list-group-item"
          data-test="missing-charts"
        >
          <div class="fw-medium">
            {{ group.titles.join(' · ') }}
          </div>
          <div class="small text-secondary">
            {{ group.reason }}
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ApexOptions } from 'apexcharts'
import RRDChartCard, { type RRDChartSeries } from './RRDChartCard.vue'
import { getApexChartPalette } from '../../utils/apexChartTheme'
import { formatChartTimestamp } from '../../utils/chartTimeAxis'

const { t } = useI18n()

const props = withDefaults(defineProps<{
  cpuChart?: RRDChartSeries | null
  ramChart?: RRDChartSeries | null
  iowaitChart?: RRDChartSeries | null
  netChart?: RRDChartSeries | null
  tempChart?: RRDChartSeries | null
  fanChart?: RRDChartSeries | null
  timeframe?: string
  loading?: boolean
  error?: string
  tempEmptyText?: string
  fanEmptyText?: string
}>(), {
  cpuChart: null,
  ramChart: null,
  iowaitChart: null,
  netChart: null,
  tempChart: null,
  fanChart: null,
  timeframe: 'hour',
  loading: false,
  tempEmptyText: undefined,
  fanEmptyText: undefined,
  error: '',
})

defineEmits<{
  (e: 'timeframe-changed', value: string): void
}>()

const timeframeOptions = [
  { value: 'hour', labelKey: 'proxmox.timeRange1h' },
  { value: 'day', labelKey: 'proxmox.timeRange24h' },
  { value: 'week', labelKey: 'proxmox.timeRange7d' },
  { value: 'month', labelKey: 'proxmox.timeRange30d' },
  { value: 'year', labelKey: 'proxmox.timeRangeYear' },
]

function formatBytesPerSec(v: number | null | undefined): string {
  if (v == null) return '—'
  if (v >= 1_000_000) return `${(v / 1_000_000).toFixed(1)} MB/s`
  if (v >= 1_000) return `${(v / 1_000).toFixed(1)} KB/s`
  return `${v.toFixed(0)} B/s`
}

function formatAxisTime(value: string): string {
  if (props.timeframe === 'hour' || props.timeframe === 'day') return formatChartTimestamp(value, 'time')
  return formatChartTimestamp(value, props.timeframe === 'week' ? 'dayTime' : 'day')
}

function baseChartOptions(palette: ReturnType<typeof getApexChartPalette>): ApexOptions {
  return {
    chart: { type: 'area', background: 'transparent', toolbar: { show: false }, zoom: { enabled: false }, animations: { enabled: false }, parentHeightOffset: 0 },
    theme: { mode: 'dark' },
    fill: { type: 'solid', opacity: 0.12 },
    stroke: { curve: 'smooth', width: 2 },
    markers: { size: 0, hover: { size: 4 } },
    dataLabels: { enabled: false },
    legend: { show: false },
    grid: { borderColor: palette.grid, strokeDashArray: 0 },
    xaxis: {
      type: 'datetime',
      labels: { style: { colors: palette.tickText }, formatter: formatAxisTime },
      axisBorder: { show: false },
      axisTicks: { show: false },
      tooltip: { enabled: false },
    },
  }
}

const pctOptions = computed((): ApexOptions => {
  const palette = getApexChartPalette()
  return {
    ...baseChartOptions(palette),
    yaxis: { min: 0, max: 100, labels: { style: { colors: palette.tickText }, formatter: (v: number) => `${v.toFixed(0)}%` } },
    tooltip: {
      x: { formatter: formatAxisTime },
      y: { formatter: (v: number) => (v != null ? `${Number(v).toFixed(1)}%` : '—') },
    },
  }
})

const netOptions = computed((): ApexOptions => {
  const palette = getApexChartPalette()
  return {
    ...baseChartOptions(palette),
    legend: { show: true, position: 'top', labels: { colors: palette.legendText }, markers: { size: 5 } },
    yaxis: { min: 0, labels: { style: { colors: palette.tickText }, formatter: (v: number) => formatBytesPerSec(v) } },
    tooltip: {
      shared: true,
      x: { formatter: formatAxisTime },
      y: { formatter: (v: number) => formatBytesPerSec(v) },
    },
  }
})

const tempOptions = computed((): ApexOptions => {
  const palette = getApexChartPalette()
  return {
    ...baseChartOptions(palette),
    yaxis: { labels: { style: { colors: palette.tickText }, formatter: (v: number) => `${v.toFixed(0)}°C` } },
    tooltip: {
      x: { formatter: formatAxisTime },
      y: { formatter: (v: number) => (v != null ? `${Number(v).toFixed(1)}°C` : '—') },
    },
  }
})

const fanOptions = computed((): ApexOptions => {
  const palette = getApexChartPalette()
  return {
    ...baseChartOptions(palette),
    yaxis: { min: 0, labels: { style: { colors: palette.tickText }, formatter: (v: number) => `${Math.round(v)} RPM` } },
    tooltip: {
      x: { formatter: formatAxisTime },
      y: { formatter: (v: number) => (v != null ? `${Math.round(Number(v))} RPM` : '—') },
    },
  }
})

const charts = computed(() => {
  const noData = props.loading ? t('proxmox.loadingLabel') : (props.error || t('proxmox.noDataLabel'))
  return [
    { title: t('proxmox.cpuChartTitle'), series: props.cpuChart, options: pctOptions.value, reason: noData },
    { title: t('proxmox.ramChartTitle'), series: props.ramChart, options: pctOptions.value, reason: noData },
    { title: t('proxmox.iowaitChartTitle'), series: props.iowaitChart, options: pctOptions.value, reason: noData },
    { title: t('proxmox.networkChartTitle'), series: props.netChart, options: netOptions.value, reason: noData },
    { title: t('proxmox.cpuTempChartTitle'), series: props.tempChart, options: tempOptions.value, reason: props.tempEmptyText ?? t('proxmox.noTempDataText') },
    { title: t('proxmox.fanRpmChartTitle'), series: props.fanChart, options: fanOptions.value, reason: props.fanEmptyText ?? t('proxmox.noFanDataText') },
  ]
})
const drawn = computed(() => charts.value.filter((chart) => chart.series?.length))
const missing = computed(() => {
  const byReason = new Map<string, string[]>()
  for (const { title, reason } of charts.value.filter((chart) => !chart.series?.length)) {
    byReason.set(reason, [...(byReason.get(reason) ?? []), title])
  }
  return [...byReason].map(([reason, titles]) => ({ reason, titles }))
})
</script>
