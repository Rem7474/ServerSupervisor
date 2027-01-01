import { localeTag } from '../../../i18n'
import dayjs from '../../../utils/dayjs'
import type { Vulnerability, VulnCounts, VulnMachine } from '../../../types/generated'

export const PRIORITIES = ['P0', 'P1', 'P2', 'P3'] as const
export type Priority = (typeof PRIORITIES)[number]
export const COUNT_KEYS: Record<Priority, keyof VulnCounts> = { P0: 'p0', P1: 'p1', P2: 'p2', P3: 'p3' }

/** The one place that says how a priority looks. */
export const PRIORITY_CLASS: Record<Priority, string> = {
  P0: 'bg-danger text-danger-fg',
  P1: 'bg-danger-lt text-danger',
  P2: 'bg-warning-lt text-warning',
  P3: 'bg-secondary-lt text-secondary',
}

/** Badge of a priority that counts nothing. */
export const NO_ITEM_CLASS = 'bg-secondary-lt text-secondary'

export const priorityClass = (priority: string): string => PRIORITY_CLASS[priority as Priority] ?? PRIORITY_CLASS.P3

/** A pass is weekly: beyond this age one was missed. */
export const STALE_RUN_DAYS = 8

/** Calendar days since a pass; its date has no time, so hours do not count. */
export const runAgeDays = (runDate: string, now: number): number => dayjs(now).startOf('day').diff(dayjs(runDate), 'day')

/** Most urgent first: priority, then the closest due date, those without one last. */
export function sortItems(items: readonly Vulnerability[]): Vulnerability[] {
  const due = (v: Vulnerability): number => (v.due_at ? Date.parse(v.due_at) : Number.POSITIVE_INFINITY)
  return [...items].sort((a, b) =>
    a.priority.localeCompare(b.priority) || (due(a) === due(b) ? a.product.localeCompare(b.product) : due(a) - due(b)))
}

const HOUR = 3_600_000
// Days only past two of them: "in 1 d" would hide whether it is tonight or tomorrow.
const HOURS_BELOW = 48

export interface Due {
  late: boolean
  unit: 'soon' | 'hours' | 'days'
  n: number
}

export function dueDelay(dueAt: string, now: number): Due {
  const left = Date.parse(dueAt) - now
  const hours = Math.abs(left) / HOUR
  const late = left < 0
  if (hours < 1) return { late, unit: 'soon', n: 0 }
  return hours < HOURS_BELOW
    ? { late, unit: 'hours', n: Math.round(hours) }
    : { late, unit: 'days', n: Math.round(hours / 24) }
}

/**
 * A source comes from a page a model read: only an https address is made a link,
 * named after its host. Anything else stays text.
 */
export function sourceHost(source: string): string | null {
  try {
    const url = new URL(source)
    return url.protocol === 'https:' && url.hostname && !url.username && !url.password ? url.hostname : null
  } catch {
    return null
  }
}

/** Page of a machine; none once it was deleted. */
export function machineRoute(machine: VulnMachine): string | null {
  if (!machine.host_id) return null
  return `/${machine.kind === 'host' ? 'hosts' : 'inventory'}/${encodeURIComponent(machine.host_id)}`
}

/** The watch filtered on a machine: the filter goes by name. */
export const machineWatchRoute = (name: string) => ({ path: '/security/watch', query: { machine: name } })

/**
 * The line's installed version, or the one all its machines agree on. Empty is
 * unknown; null when it depends on the machine, which the details tell.
 */
export function installedVersion(item: Vulnerability): string | null {
  if (item.installed_version) return item.installed_version
  const versions = new Set(item.machines.map((m) => m.installed_version))
  return versions.size > 1 ? null : [...versions][0] ?? ''
}

export const STATUS_FILTERS = ['active', 'to_check', 'accepted', 'fixed', 'not_affected', 'all'] as const
export type StatusFilter = (typeof STATUS_FILTERS)[number]

/** Still to be handled by the watch: the only lines a risk can be accepted on. */
export const isOpen = (item: Vulnerability): boolean => item.status === 'open' || item.status === 'to_check'

/** Still to be handled: open or to be checked, its risk not accepted. */
export const isActive = (item: Vulnerability): boolean => isOpen(item) && !item.accepted

/** What the line is for its owner: an accepted risk hides the status of the watch. */
export const shownStatus = (item: Vulnerability): string => (item.accepted ? 'accepted' : item.status)

function hasStatus(item: Vulnerability, filter: StatusFilter): boolean {
  if (filter === 'all') return true
  if (filter === 'active') return isActive(item)
  return shownStatus(item) === filter
}

export interface VulnFilterValues {
  priority: Priority | ''
  product: string
  /** A machine name, or a location outside supervision. */
  machine: string
  status: StatusFilter
}

export const filterItems = (items: readonly Vulnerability[], f: VulnFilterValues): Vulnerability[] =>
  items.filter((v) =>
    hasStatus(v, f.status)
    && (!f.priority || v.priority === f.priority)
    && (!f.product || v.product === f.product)
    && (!f.machine || v.location === f.machine || v.machines.some((m) => m.name === f.machine)))

/** A date without time, in local time: read as UTC it could show the day before. */
export const calendarDay = (date: string): Date => dayjs(date).toDate()

export const runDayLabel = (runDate: string): string =>
  calendarDay(runDate).toLocaleDateString(localeTag(), { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' })
