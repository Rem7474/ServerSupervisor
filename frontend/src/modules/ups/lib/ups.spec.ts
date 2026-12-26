import { beforeEach, describe, expect, it } from 'vitest'
import { setLocale } from '../../../i18n'
import type { UPSHistory } from '../../../types/generated'
import { asUPSState, chargeClass, connectionReason, eventLabel, formatMeasure } from './ups'
import { batteryPeriods, buildUPSCharts } from './upsCharts'

beforeEach(() => setLocale('fr'))

describe('measures', () => {
  it('never shows an absent measure as zero', () => {
    expect(formatMeasure(undefined, 'percent')).toBe('—')
    expect(formatMeasure(null, 'volt')).toBe('—')
    expect(formatMeasure(0, 'percent')).toBe('0 %')
  })
  it('rounds the estimated runtime to the minute, except in the last one', () => {
    expect(formatMeasure(2467.4, 'duration')).toBe('41min')
    expect(formatMeasure(42.6, 'duration')).toBe('43s')
  })
  it('colours a battery the opposite way of a disk', () => {
    expect([100, 45, 12].map(chargeClass)).toEqual(['bg-success', 'bg-warning', 'bg-danger'])
  })
})

it('copes with words this version does not know', () => {
  expect(asUPSState('melting')).toBe('unknown')
  expect(eventLabel('new_kind')).toBe('new_kind')
  expect(connectionReason('new_reason')).toBe('Serveur injoignable')
})

describe('charts', () => {
  const at = (minute: number): string => new Date(Date.UTC(2026, 0, 1, 12, minute)).toISOString()
  const history: UPSHistory = {
    bucket_sec: 60,
    points: [
      { timestamp: at(0), battery_charge: 100, on_battery: false },
      { timestamp: at(1), battery_charge: 98, on_battery: true },
      { timestamp: at(2), battery_charge: 96, on_battery: true },
      { timestamp: at(30), battery_charge: 90, on_battery: true },
    ],
  }

  it('draws only what the UPS gives, with a hole where nothing was read', () => {
    const charts = buildUPSCharts(history, 1, Date.parse(at(31)))
    expect(charts.map((c) => c.key)).toEqual(['charge'])
    expect(charts[0]!.series[0]!.data.map((p) => p.y)).toEqual([100, 98, 96, null, 90])
    expect(buildUPSCharts({ bucket_sec: 60, points: [] }, 1)).toEqual([])
  })

  it('joins consecutive slices on battery, not those apart', () => {
    expect(batteryPeriods(history)).toEqual([
      [Date.parse(at(1)), Date.parse(at(3))],
      [Date.parse(at(30)), Date.parse(at(31))],
    ])
  })
})
