import { i18n } from '../i18n'

/**
 * Sentence added to a command confirmation when a target does not answer, empty
 * otherwise. The server drops a command still waiting 10 minutes after it was
 * sent when the host next reports (CleanupHostStalledCommands).
 */
export function offlineCommandNotice(offlineHosts: string[]): string {
  return offlineHosts.length ? i18n.global.t('common.offlineCommandNotice', { hosts: offlineHosts.join(', ') }) : ''
}
