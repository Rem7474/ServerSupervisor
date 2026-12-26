import type { SSLCertificate, UptimeBoardProbe } from '../../../types/generated'
import { compareStrings } from '../../../utils/formatters'
import { mergeMonitoringRows, type MonitoringRow } from '../../../utils/monitoringRows'

/** From the most to the least urgent. */
export const LEVELS = ['down', 'warning', 'unknown', 'ok', 'disabled'] as const
export type Level = (typeof LEVELS)[number]

export interface BoardTile {
  row: MonitoringRow
  /** Figures of the probe, absent for a certificate followed alone. */
  figures?: UptimeBoardProbe
  level: Level
}

/** Same limit as the amber of sslDaysClass. */
const CERT_WARNING_DAYS = 30

function certLevel(cert: SSLCertificate): Level {
  if (!cert.enabled) return 'disabled'
  const days = cert.days_remaining
  if (days != null && days < 0) return 'down'
  if (cert.last_error || (days != null && days <= CERT_WARNING_DAYS)) return 'warning'
  return days == null ? 'unknown' : 'ok'
}

export function rowLevel({ probe, cert }: MonitoringRow): Level {
  const levels: Level[] = []
  if (probe) {
    if (!probe.enabled) levels.push('disabled')
    else if (probe.last_status === 'down') levels.push('down')
    else levels.push(probe.last_status === 'up' ? 'ok' : 'unknown')
  }
  if (cert) levels.push(certLevel(cert))
  return LEVELS.find((level) => levels.includes(level)) ?? 'unknown'
}

/** Everything monitored, the most urgent first, then by name so that a tile keeps its place. */
export function buildTiles(probes: readonly UptimeBoardProbe[], certs: readonly SSLCertificate[]): BoardTile[] {
  const figures = new Map(probes.map((p) => [p.probe.id, p]))
  return mergeMonitoringRows(probes.map((p) => p.probe), certs)
    .map((row) => ({ row, figures: row.probe && figures.get(row.probe.id), level: rowLevel(row) }))
    .sort((a, b) => LEVELS.indexOf(a.level) - LEVELS.indexOf(b.level) || compareStrings(a.row.name, b.row.name))
}
