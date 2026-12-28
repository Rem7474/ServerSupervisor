import type { NotificationItem } from '../types/generated'
import { getAlertMetricMeta, isUPSMetric } from './alertMetrics'
import { resolveIncidentHostRoute } from './incidentRouting'
import { i18n } from '../i18n'

const { t } = i18n.global

type TrackerFields = Pick<NotificationItem, 'type'>
type TitleFields = Pick<NotificationItem, 'type' | 'rule_name' | 'metric'>
type RouteFields = Pick<NotificationItem, 'type' | 'tracker_id' | 'host_id' | 'metric' | 'link_host_id'>
type ResolvedFields = Pick<NotificationItem, 'type' | 'resolved_at' | 'status'>
interface ValueFields {
  metric?: NotificationItem['metric']
  value: NotificationItem['value'] | null | undefined
  value_label?: NotificationItem['value_label']
}
type HintFields = Pick<NotificationItem, 'metric' | 'clear_threshold' | 'operator'>
type IdFields = Pick<NotificationItem, 'id' | 'type'>

export function isTrackerType(item: TrackerFields): boolean {
  return item.type === 'release_tracker_detected' || item.type === 'release_tracker_execution'
}

export function notificationResolved(item: ResolvedFields): boolean {
  if (isTrackerType(item)) {
    return !!item.resolved_at || ['completed', 'success', 'failed', 'error'].includes((item.status || '').toLowerCase())
  }
  return !!item.resolved_at
}

// "En cours de traitement" — acknowledged but not yet resolved. Only ever
// true for an alert_incident item (release trackers have no ack concept);
// once resolved, acknowledged_at is irrelevant (notificationResolved wins).
export function notificationAcknowledged(item: Pick<NotificationItem, 'type' | 'acknowledged_at' | 'resolved_at' | 'status'>): boolean {
  return !isTrackerType(item) && !!item.acknowledged_at && !notificationResolved(item)
}

export function trackerStatusLabel(status?: string): string {
  if (status === 'pending' || status === 'running') return t('alerts.trackerStatusDetecting')
  if (status === 'completed' || status === 'success') return t('alerts.trackerStatusSuccess')
  if (status === 'failed' || status === 'error') return t('alerts.trackerStatusFailed')
  return status || t('alerts.trackerStatusUnknown')
}

export function metricLabel(metric?: string): string {
  if (!metric) return '-'
  return getAlertMetricMeta(metric).label
}

// Single source of truth for a metric's display unit — was previously
// reimplemented as two different (and differently wrong) heuristics in
// useNotifications.ts (exact match, missed proxmox_guest_cpu_percent) and
// useNotificationCenter.ts (substring match, wrongly added "%" to
// disk_smart_status). getAlertMetricMeta is the canonical per-metric table
// already used by the alert rule creation form.
export function metricUnit(metric?: string): string {
  return getAlertMetricMeta(metric || '').unit
}

export function notificationTitle(item: TitleFields): string {
  if (item.rule_name) return item.rule_name
  if (item.type === 'release_tracker_detected') return t('alerts.newVersionDetected')
  if (item.type === 'release_tracker_execution') return t('alerts.trackerExecution')
  return item.metric ? metricLabel(item.metric) : t('alerts.notification')
}

export function notificationRoute(item: RouteFields): string {
  if (isTrackerType(item)) {
    if (item.tracker_id) return `/release-trackers/${encodeURIComponent(String(item.tracker_id))}`
    return '/git-webhooks?tab=trackers'
  }
  return resolveIncidentHostRoute(item.host_id, item.metric, item.link_host_id)
}

// Some metrics encode a state, not a percentage — formatting them with the
// generic "value + unit" fallback would show nonsense like "1.00%" for a
// SMART status. Special-case them first, fall back to the generic formatter
// (driven by metricUnit, so a metric added to alertMetrics.ts automatically
// formats correctly here too) for everything else.
export function formatIncidentValue(item: ValueFields): string {
  const { metric, value, value_label: valueLabel } = item
  if (value == null) return '-'
  if (metric === 'status_offline') return value === 1 ? t('alerts.valueOffline') : t('alerts.valueOnline')
  if (metric === 'disk_smart_status') return Number(value) >= 1 ? t('alerts.valueFailed') : t('alerts.valueOk')
  if (metric && isUPSMetric(metric)) return Number(value) >= 1 ? t('alerts.upsConditionActive') : t('alerts.upsConditionOver')
  if (metric === 'docker_container_state') {
    if (valueLabel) return valueLabel
    const n = Number(value)
    if (n < 0.5) return t('alerts.dockerStateRunning')
    if (n < 1.5) return t('alerts.dockerStateDegraded')
    return t('alerts.dockerStateCritical')
  }
  if (metric === 'docker_compose_degraded_services') {
    const n = Number(value)
    return t('alerts.degradedServicesCount', { count: n }, n)
  }
  return `${Number(value).toFixed(2)}${metricUnit(metric)}`
}

// Describes the threshold the live value must cross for an active alert to
// resolve, e.g. "repasse OK ≤ 70°C" for a ">" rule.
export function resolveHint(item: HintFields): string {
  const clearThreshold = item.clear_threshold
  if (clearThreshold == null || isUPSMetric(item.metric)) return ''
  const formatted = formatIncidentValue({ metric: item.metric, value: clearThreshold })
  const op = item.operator || ''
  if (op === '>' || op === '>=') return t('alerts.resolveHintLessEqual', { value: formatted })
  if (op === '<' || op === '<=') return t('alerts.resolveHintGreaterEqual', { value: formatted })
  return t('alerts.resolveThreshold', { value: formatted })
}

// Elapsed time between trigger and resolution (or "now" for a still-active
// incident), same bucketing as the resolved push notification body
// (server/internal/alerts/notify.go's formatDuration) — the two are
// independent implementations (Go/TS share no code across the wire, see
// alertMetricUnit/metricUnit for the same split), kept in step by hand.
export function incidentDuration(item: Pick<NotificationItem, 'triggered_at' | 'resolved_at'>): string {
  if (!item.triggered_at) return ''
  const start = new Date(item.triggered_at).getTime()
  const end = item.resolved_at ? new Date(item.resolved_at).getTime() : Date.now()
  const seconds = Math.max(0, Math.round((end - start) / 1000))
  if (seconds < 60) return `${seconds}s`
  const minutes = Math.floor(seconds / 60)
  if (minutes < 60) return `${minutes} min`
  const hours = Math.floor(minutes / 60)
  if (hours < 24) {
    const remMinutes = minutes % 60
    return remMinutes === 0 ? `${hours}h` : `${hours}h${String(remMinutes).padStart(2, '0')}`
  }
  const days = Math.floor(hours / 24)
  const remHours = hours % 24
  return remHours === 0 ? `${days}j` : `${days}j${remHours}h`
}

export function isUnread(item: Pick<NotificationItem, 'triggered_at'>, readAt: string | null): boolean {
  return !readAt || new Date(item.triggered_at ?? 0) > new Date(readAt)
}

// Alert-incident items carry a synthetic "alert:<numeric id>" id (see
// server/internal/alerts/notify.go's `fmt.Sprintf("alert:%d", incID)`) — the
// resolve endpoint (POST /v1/alerts/incidents/:id/resolve) does a strict
// strconv.ParseInt on :id server-side and 400s on the prefixed form. Tracker
// items are never resolvable through this endpoint (they have no incident
// row to close). Centralizing this avoids the two different behaviors that
// existed before: one caller stripped the prefix, another sent it raw and
// silently failed against the server's numeric parse.
export function resolvableIncidentId(item: IdFields): string | null {
  if (isTrackerType(item)) return null
  const raw = String(item.id ?? '')
  return raw.startsWith('alert:') ? raw.slice('alert:'.length) : raw || null
}
