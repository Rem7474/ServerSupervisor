import type { ApexOptions } from 'apexcharts'
import { i18n } from '../../../i18n'
import type { UPSHistory, UPSMetrics } from '../../../types/generated'
import { getApexChartPalette } from '../../../utils/apexChartTheme'
import { breakLargeGaps, chartTimeDetail, formatChartTimestamp, type TimeSeriesPoint } from '../../../utils/chartTimeAxis'
import { formatMeasure, type Unit } from './ups'

interface ChartSpec {
  key: string
  unit: Unit
  metrics: (keyof UPSMetrics)[]
  max?: number
  fromZero?: boolean
}

const CHARTS: ChartSpec[] = [
  { key: 'charge', unit: 'percent', metrics: ['battery_charge'], max: 100, fromZero: true },
  { key: 'runtime', unit: 'duration', metrics: ['runtime_sec'], fromZero: true },
  { key: 'load', unit: 'percent', metrics: ['load_percent'], fromZero: true },
  { key: 'voltage', unit: 'volt', metrics: ['input_voltage', 'output_voltage'] },
  { key: 'batteryVoltage', unit: 'volt', metrics: ['battery_voltage'] },
  { key: 'power', unit: 'watt', metrics: ['real_power'], fromZero: true },
  { key: 'temperature', unit: 'celsius', metrics: ['temperature'] },
]

export interface UPSChart {
  key: string
  series: { name: string; data: TimeSeriesPoint[]; color: string }[]
  options: ApexOptions
}

/** Stretches of time spent on battery, as [start, end] in ms. */
export function batteryPeriods(history: UPSHistory): [number, number][] {
  const slice = history.bucket_sec * 1000
  const out: [number, number][] = []
  for (const p of history.points) {
    if (!p.on_battery) continue
    const start = Date.parse(p.timestamp)
    const last = out[out.length - 1]
    if (last && start - last[1] <= slice) last[1] = start + slice
    else out.push([start, start + slice])
  }
  return out
}

/** One chart per measure this UPS gives; a hole in the readings is a hole in the line. */
export function buildUPSCharts(history: UPSHistory, hours: number, now = Date.now()): UPSChart[] {
  const palette = getApexChartPalette()
  const detail = chartTimeDetail(hours)
  const time = (v: number | string): string => formatChartTimestamp(v, detail)
  const colors = [palette.cpu, palette.ram]
  const min = now - hours * 3_600_000
  const xaxis = batteryPeriods(history).map(([x, x2]) => ({
    x: Math.max(x, min), x2: Math.min(x2, now), fillColor: 'var(--tblr-warning)', borderColor: 'transparent', opacity: 0.2,
  }))
  return CHARTS.flatMap((chart) => {
    const series = chart.metrics.flatMap((metric, i) => {
      const points = history.points.flatMap((p) => (p[metric] == null ? [] : [{ x: Date.parse(p.timestamp), y: p[metric] as number }]))
      return points.length
        ? [{ name: i18n.global.t(`ups.metric.${metric}`), data: breakLargeGaps(points, history.bucket_sec * 3000), color: colors[i]! }]
        : []
    })
    if (!series.length) return []
    const format = (v: number | null): string => formatMeasure(v, chart.unit)
    return [{
      key: chart.key,
      series,
      options: {
        chart: { type: 'line', background: 'transparent', toolbar: { show: false }, zoom: { enabled: false }, animations: { enabled: false }, parentHeightOffset: 0 },
        theme: { mode: 'dark' },
        stroke: { curve: 'straight', width: 2 },
        markers: { size: 0, hover: { size: 5 } },
        dataLabels: { enabled: false },
        legend: { show: series.length > 1, position: 'top', labels: { colors: palette.legendText } },
        grid: { borderColor: palette.grid },
        annotations: { xaxis },
        xaxis: {
          type: 'datetime', min, max: now,
          labels: { style: { colors: palette.tickText }, formatter: (v: string) => time(v) },
          axisBorder: { show: false }, axisTicks: { show: false }, tooltip: { enabled: false },
        },
        yaxis: { min: chart.fromZero ? 0 : undefined, max: chart.max, labels: { style: { colors: palette.tickText }, formatter: format } },
        tooltip: { shared: true, x: { formatter: time }, y: { formatter: format } },
      } satisfies ApexOptions,
    }]
  })
}
