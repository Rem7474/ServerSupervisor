import type { LogEntry } from '../types/logs'

export const LOG_RANGES = ['15m', '1h', '6h', '24h', '7d'] as const
export type LogRange = (typeof LOG_RANGES)[number]

const RANGE_MS: Record<LogRange, number> = {
  '15m': 15 * 60_000,
  '1h': 60 * 60_000,
  '6h': 6 * 60 * 60_000,
  '24h': 24 * 60 * 60_000,
  '7d': 7 * 24 * 60 * 60_000,
}

/** Start/end (RFC 3339) of a relative window ending at `now`. */
export function rangeBounds(range: LogRange, now: Date = new Date()): { start: string; end: string } {
  return { start: new Date(now.getTime() - RANGE_MS[range]).toISOString(), end: now.toISOString() }
}

/** Histogram step (seconds) giving about 60 bars over the window. */
export function hitStepSeconds(range: LogRange): number {
  return Math.max(60, Math.round(RANGE_MS[range] / 1000 / 60))
}

/** Syslog priority of a line (6 when the source gave none). */
export function logPriority(e: LogEntry): number {
  const n = Number.parseInt(e.fields.priority ?? '', 10)
  return Number.isNaN(n) ? 6 : n
}

/** Semantic badge class for a syslog priority: error (0-3), warning (4), plain otherwise. */
export function priorityBadgeClass(priority: number): string {
  if (priority <= 3) return 'bg-danger-lt text-danger'
  if (priority === 4) return 'bg-warning-lt text-warning'
  if (priority === 5) return 'bg-primary-lt text-primary'
  return 'bg-secondary-lt text-secondary'
}

export const PRIORITY_KEYS = ['emerg', 'alert', 'crit', 'err', 'warning', 'notice', 'info', 'debug'] as const

/** Deep link to the logs page for a host (and optionally a text or time window). */
export function logsLink(opts: { hostId?: string; q?: string; start?: string; end?: string }): {
  path: string
  query: Record<string, string>
} {
  const query: Record<string, string> = {}
  if (opts.hostId) query.host_id = opts.hostId
  if (opts.q) query.q = opts.q
  if (opts.start) query.start = opts.start
  if (opts.end) query.end = opts.end
  return { path: '/logs', query }
}

/** Window of ±`minutes` around an instant, for "logs around this incident". */
export function aroundInstant(iso: string, minutes = 10): { start: string; end: string } {
  const t = new Date(iso).getTime()
  return { start: new Date(t - minutes * 60_000).toISOString(), end: new Date(t + minutes * 60_000).toISOString() }
}
