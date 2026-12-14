/** One stored log line as returned by `/v1/hosts/:id/logs` and `/v1/logs/search`. */
export interface LogEntry {
  time: string
  message: string
  fields: Record<string, string>
}

/** One point of the `/v1/logs/hits` histogram. */
export interface LogHitBucket {
  time: string
  count: number
}

export interface LogQuery {
  host_id?: string
  q?: string
  unit?: string
  /** Keep lines whose syslog priority is <= this value (0 emerg … 7 debug). */
  priority?: number
  start?: string
  end?: string
  limit?: number
  step?: number
}

export interface LogHostIngestStat {
  hostId: string
  lines: number
  lastSent: string
}

export interface LogIngestStatus {
  hosts: LogHostIngestStat[] | null
  rejected: Record<string, number>
  storage?: { dataBytes: number; freeDiskBytes: number }
  healthy: boolean
}

export type { LogDetectionRule } from './generated'

/** Body of the create / update calls on `/v1/log-detection-rules`. */
export interface LogDetectionRuleInput {
  key: string
  name: string
  description: string
  query: string
  window_seconds: number
  enabled: boolean
}
