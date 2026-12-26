import type { Component } from 'vue'
import {
  IconAlertTriangle, IconBattery1, IconBattery3, IconPlayerPause, IconPlug, IconPlugConnectedX, IconPlugOff, IconQuestionMark,
} from '@tabler/icons-vue'
import { getApiErrorMessage } from '../../../api/client'
import { i18n, localeTag } from '../../../i18n'
import type { UPS } from '../../../types/generated'
import { formatDurationSecs } from '../../../utils/formatters'

export type UPSState = 'low_battery' | 'on_battery' | 'off' | 'unreachable' | 'bypass' | 'unknown' | 'online' | 'paused'

/** Every state, the most urgent first. */
export const UPS_STATES: readonly UPSState[] = ['low_battery', 'on_battery', 'off', 'unreachable', 'bypass', 'unknown', 'online', 'paused']

interface StateMeta {
  icon: Component
  badge: string
  status: string
}

const META: Record<UPSState, StateMeta> = {
  low_battery: { icon: IconBattery1, badge: 'bg-danger text-white', status: 'bg-danger' },
  on_battery: { icon: IconBattery3, badge: 'bg-warning-lt text-warning', status: 'bg-warning' },
  off: { icon: IconPlugOff, badge: 'bg-danger-lt text-danger', status: 'bg-danger' },
  unreachable: { icon: IconPlugConnectedX, badge: 'bg-danger-lt text-danger', status: 'bg-danger' },
  bypass: { icon: IconAlertTriangle, badge: 'bg-warning-lt text-warning', status: 'bg-warning' },
  unknown: { icon: IconQuestionMark, badge: 'bg-secondary-lt text-secondary', status: 'bg-secondary' },
  online: { icon: IconPlug, badge: 'bg-success-lt text-success', status: 'bg-success' },
  paused: { icon: IconPlayerPause, badge: 'bg-secondary-lt text-secondary', status: 'bg-secondary' },
}

export const asUPSState = (state: string): UPSState => UPS_STATES.find((s) => s === state) ?? 'unknown'
export const upsStateMeta = (state: string): StateMeta => META[asUPSState(state)]
export const upsLabel = (u: Pick<UPS, 'name' | 'description'>): string => u.description || u.name

export function sortUPS<T extends UPS>(list: readonly T[]): T[] {
  const rank = (u: T): number => UPS_STATES.indexOf(asUPSState(u.state))
  return [...list].sort((a, b) => rank(a) - rank(b))
}

/** What went wrong, `key` being said when the server gave no reason; empty when nothing did. */
export const failure = (error: unknown, key: string): string => (error ? getApiErrorMessage(error, i18n.global.t(key)) : '')

const COMM_REASONS = ['stale', 'driver', 'rejected', 'missing', 'unreachable']

/** Why there is no current reading; empty when there is one, or none expected. */
export function commReason(u: UPS): string {
  return u.state === 'unreachable' && COMM_REASONS.includes(u.comm_state) ? i18n.global.t(`ups.comm.${u.comm_state}`) : ''
}

const REASONS = ['timeout', 'refused', 'dns', 'unreachable', 'not_nut', 'access_denied', 'no_credentials', 'rejected']

export function connectionReason(reason: string): string {
  return i18n.global.t(`ups.reason.${REASONS.includes(reason) ? reason : 'unreachable'}`)
}

export type Unit = 'percent' | 'duration' | 'volt' | 'watt' | 'celsius'
const UNITS: Record<Exclude<Unit, 'duration'>, [string, number]> = {
  percent: [' %', 0], volt: [' V', 1], watt: [' W', 0], celsius: [' °C', 1],
}

/** A measure with its unit, or `empty` when the UPS does not give it: never a zero. */
export function formatMeasure(value: number | null | undefined, unit: Unit, empty = '—'): string {
  if (value == null) return empty
  // The runtime is an estimate: seconds only mean something in the last minute.
  if (unit === 'duration') return formatDurationSecs(value >= 60 ? Math.round(value / 60) * 60 : Math.round(value))
  const [suffix, digits] = UNITS[unit]
  return new Intl.NumberFormat(localeTag(), { maximumFractionDigits: digits }).format(value) + suffix
}

/** The lower, the worse: the opposite of a CPU or a disk. */
export function chargeClass(percent: number): string {
  if (percent <= 20) return 'bg-danger'
  return percent <= 50 ? 'bg-warning' : 'bg-success'
}

const EVENT_CLASS: Record<string, string> = {
  power_lost: 'bg-warning', power_restored: 'bg-success',
  low_battery: 'bg-danger', low_battery_cleared: 'bg-success',
  replace_battery: 'bg-warning', replace_battery_cleared: 'bg-success',
  overload: 'bg-danger', overload_cleared: 'bg-success',
  bypass: 'bg-warning', bypass_cleared: 'bg-success',
  forced_shutdown: 'bg-danger',
  comm_lost: 'bg-danger', comm_restored: 'bg-success',
  command: 'bg-info', variable_set: 'bg-info',
}

export const eventClass = (type: string): string => EVENT_CLASS[type] ?? 'bg-secondary'
export const eventLabel = (type: string): string => (type in EVENT_CLASS ? i18n.global.t(`ups.event.${type}`) : type)

const COMMANDS: Record<string, string> = {
  'beeper.disable': 'beeperDisable', 'beeper.enable': 'beeperEnable', 'beeper.mute': 'beeperMute', 'beeper.toggle': 'beeperToggle',
  'test.battery.start': 'testStart', 'test.battery.start.deep': 'testDeep', 'test.battery.start.low': 'testLow',
  'test.battery.start.quick': 'testQuick', 'test.battery.stop': 'testStop',
}

export const commandLabel = (name: string): string => (name in COMMANDS ? i18n.global.t(`ups.command.${COMMANDS[name]}`) : name)
/** What a command does; empty for one this version does not know. */
export const commandHint = (name: string): string => (name in COMMANDS ? i18n.global.t(`ups.commandHint.${COMMANDS[name]}`) : '')
