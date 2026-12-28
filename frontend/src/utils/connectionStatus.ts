import { i18n } from '../i18n'

const t = i18n.global.t

interface Polled {
  enabled?: boolean
  last_error?: string
  last_success_at?: string | null
}

/** Badge of a connection the server polls (Proxmox, NPM). */
export function connectionStatus(c: Polled): { class: string; text: string } {
  if (!c.enabled) return { class: 'bg-secondary-lt text-secondary', text: t('settings.disabled') }
  if (c.last_error) return { class: 'bg-danger-lt text-danger', text: t('settings.errorBadge') }
  return c.last_success_at
    ? { class: 'bg-success-lt text-success', text: 'OK' }
    : { class: 'bg-warning-lt text-warning', text: t('settings.pendingBadge') }
}
