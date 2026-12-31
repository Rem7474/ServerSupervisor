import { i18n } from '../i18n'

/** What an audit entry did, in words. A code without a label is shown as is. */
export function auditActionLabel(action: string): string {
  const key = `account.auditActions.${action}`
  return i18n.global.te(key) ? i18n.global.t(key) : action
}
