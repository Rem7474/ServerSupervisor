import { addToast } from '../composables/useGlobalToast'
import { i18n } from '../i18n'

/** The clipboard API only exists on a secure page: an instance served over plain http has none. */
function copyWithSelection(text: string): boolean {
  if (typeof document.execCommand !== 'function') return false
  const focused = document.activeElement as HTMLElement | null
  const area = document.createElement('textarea')
  area.value = text
  area.readOnly = true
  area.style.position = 'fixed'
  area.style.opacity = '0'
  document.body.appendChild(area)
  area.select()
  const copied = document.execCommand('copy')
  area.remove()
  focused?.focus({ preventScroll: true })
  return copied
}

/**
 * Copies `text` and says whether it really landed in the clipboard. A failure is
 * announced, unless `silent` (a copy nobody asked for).
 */
export async function copyText(text: string, { silent = false } = {}): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    if (copyWithSelection(text)) return true
    if (!silent) addToast(i18n.global.t('common.copyFailed'), 'error')
    return false
  }
}
