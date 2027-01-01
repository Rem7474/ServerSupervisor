import { onScopeDispose, watch, type Ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useConfirmDialog } from './useConfirmDialog'

const FIRST_TOUCH_EVENTS = ['pointerdown', 'keydown', 'focusin', 'beforeinput'] as const

/**
 * Asks before a form dialog closes over changes. `state` returns what the person
 * fills in. It is recorded at their first gesture in the dialog rather than at
 * opening, so that values arriving with the data do not count as theirs.
 */
export function useUnsavedGuard(modalRef: Ref<HTMLElement | null>, state: () => unknown) {
  const { t } = useI18n()
  const dialog = useConfirmDialog()
  let baseline: string | null = null
  let asking = false

  const record = () => { baseline ??= JSON.stringify(state()) }
  const listen = (el: HTMLElement | null, on: boolean) => {
    for (const name of FIRST_TOUCH_EVENTS) {
      if (on) el?.addEventListener(name, record, true)
      else el?.removeEventListener(name, record, true)
    }
  }

  watch(modalRef, (el, previous) => {
    listen(previous ?? null, false)
    baseline = null
    listen(el, true)
  }, { flush: 'post' })
  onScopeDispose(() => listen(modalRef.value, false))

  /** Runs `close`, after a confirmation when something was changed. */
  async function guardedClose(close: () => void): Promise<void> {
    if (asking) return
    if (baseline !== null && baseline !== JSON.stringify(state())) {
      asking = true
      const discard = await dialog.confirm({
        title: t('common.discardChangesTitle'),
        message: t('common.discardChangesMessage'),
        okLabel: t('common.discardChangesAction'),
        cancelLabel: t('common.keepEditing'),
      })
      asking = false
      if (!discard) return
    }
    close()
  }

  return { guardedClose }
}
