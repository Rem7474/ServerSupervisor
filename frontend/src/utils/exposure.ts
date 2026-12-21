import type { ExposureFinding } from '../types/generated'

export const EXPOSURE_SEVERITIES = ['critical', 'high', 'medium', 'low'] as const
export type ExposureSeverity = (typeof EXPOSURE_SEVERITIES)[number]

const SEVERITY_BADGE: Record<string, string> = {
  critical: 'bg-danger-lt text-danger',
  high: 'bg-warning-lt text-warning',
  medium: 'bg-primary-lt text-primary',
  low: 'bg-secondary-lt text-secondary',
}

export function severityBadgeClass(severity: string): string {
  return SEVERITY_BADGE[severity] ?? 'bg-secondary-lt text-secondary'
}

/** Human-readable detail of a finding's evidence, rule by rule. */
export function evidenceSummary(f: ExposureFinding): string {
  const ev = (f.evidence ?? {}) as Record<string, unknown>
  const parts: string[] = []
  if (ev.port !== undefined) parts.push(`${ev.proto ?? 'tcp'}/${ev.port}`)
  if (typeof ev.bind_ip === 'string' && ev.bind_ip) parts.push(ev.bind_ip)
  if (typeof ev.source === 'string' && ev.source) parts.push(ev.source)
  if (typeof ev.listener === 'string' && ev.listener) parts.push(ev.listener)
  if (Array.isArray(ev.tcp_hosts) && ev.tcp_hosts.length) parts.push(ev.tcp_hosts.join(', '))
  if (typeof ev.permit_root_login === 'string' && ev.permit_root_login) parts.push(`PermitRootLogin ${ev.permit_root_login}`)
  if (typeof ev.version === 'string' && ev.version) parts.push(`Docker ${ev.version} < ${ev.min_major}`)
  return parts.join(' · ')
}

export function isAcknowledged(f: ExposureFinding): boolean {
  return !!f.acknowledged_at
}
