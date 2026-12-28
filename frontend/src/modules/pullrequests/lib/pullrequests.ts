import { getApiErrorMessage } from '../../../api/client'
import { i18n } from '../../../i18n'
import type { GitDependencyUpdate, GitPullRequest } from '../../../types/generated'

const t = i18n.global.t

export interface Badge {
  class: string
  text: string
}

const CI_CLASSES: Record<string, string> = {
  success: 'bg-success-lt text-success',
  failure: 'bg-danger-lt text-danger',
  pending: 'bg-warning-lt text-warning',
}

export function ciBadge(state: string): Badge {
  const known = ['success', 'failure', 'pending', 'none'].includes(state) ? state : 'unknown'
  return { class: CI_CLASSES[state] ?? 'bg-secondary-lt text-secondary', text: t(`pullrequests.ci.${known}`) }
}

export function severityBadge(severity: string): Badge {
  const classes: Record<string, string> = {
    critical: 'bg-danger-lt text-danger', high: 'bg-danger-lt text-danger', medium: 'bg-warning-lt text-warning',
  }
  const known = ['critical', 'high', 'medium', 'low'].includes(severity) ? severity : 'unknown'
  return { class: classes[severity] ?? 'bg-secondary-lt text-secondary', text: t(`pullrequests.severity.${known}`) }
}

/** "1.0 → 1.1"; a version that could not be read is left out. */
export function versions(u: GitDependencyUpdate): string {
  return u.from_version ? `${u.from_version} → ${u.to_version}` : `→ ${u.to_version}`
}

/** What a dependency update moves, on one line; empty for another pull request. */
export function updatesSummary(pull: GitPullRequest): string {
  const [first, second] = pull.updates
  if (!first) return ''
  if (second) {
    const count = new Set(pull.updates.map((u) => u.package)).size
    return t('pullrequests.packageCount', { n: count }, count)
  }
  return `${first.package} ${versions(first)}`
}

/** Why GitHub could not be read, in words. */
export function reasonText(reason: string): string {
  const known = ['unauthorized', 'forbidden', 'not_found', 'rate_limited', 'uninstalled']
  return t(`pullrequests.reason.${known.includes(reason) ? reason : 'unreachable'}`)
}

/** The message of a failed read or write, empty without one. */
export function errorText(e: unknown, fallback: 'load' | 'connect' | 'save' | 'refresh'): string {
  return e ? getApiErrorMessage(e, t(`pullrequests.${fallback}Error`)) : ''
}
