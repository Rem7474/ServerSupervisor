import type { Router } from 'vue-router'
import { cancelPendingConfirm } from '../composables/useConfirmDialog'
import { closeTopOverlay, hasOpenOverlay } from '../composables/useModalChrome'

const RESTORE_TIMEOUT_MS = 3000

// Registered on import, so before the router's own popstate listener: that one
// can complete the whole navigation before the next listener gets its turn.
let isHistoryMove = false
window.addEventListener('popstate', () => { isHistoryMove = true })

/**
 * Resolves once the page is tall enough to scroll to `top` (its data loads after
 * the navigation), or after the timeout. Resolves false when the user scrolls or
 * leaves first: their own movement wins.
 */
function waitForHeight(top: number, cancelled: () => boolean): Promise<boolean> {
  return new Promise((resolve) => {
    const deadline = Date.now() + RESTORE_TIMEOUT_MS
    const finish = (restore: boolean) => {
      window.removeEventListener('wheel', cancel)
      window.removeEventListener('touchmove', cancel)
      clearInterval(timer)
      resolve(restore)
    }
    const cancel = () => finish(false)
    const check = () => {
      if (cancelled()) return finish(false)
      const reachable = document.body.scrollHeight - document.body.clientHeight >= top
      if (reachable || Date.now() > deadline) finish(true)
    }
    window.addEventListener('wheel', cancel, { passive: true })
    window.addEventListener('touchmove', cancel, { passive: true })
    const timer = setInterval(check, 50)
    check()
  })
}

const historyPosition = (): number => Number(window.history.state?.position ?? 0)

/**
 * A back or forward move with an overlay open closes the overlay instead of leaving
 * the page, and a pending confirmation is cancelled by any change of page.
 *
 * New page: top. Back/forward: previous position. Tab or filter change: untouched.
 *
 * `<body>` is the scroll container of this layout, while vue-router saves and
 * restores the window's position: hence our own record, per history entry.
 */
export function installScrollMemory(router: Router): void {
  const positions = new Map<number, number>()
  let current = historyPosition()
  let navigation = 0

  router.afterEach((to, from, failure) => {
    if (failure) isHistoryMove = false
    else if (to.path !== from.path) cancelPendingConfirm()
  })

  router.beforeEach(() => {
    if (isHistoryMove && hasOpenOverlay() && historyPosition() !== current) {
      // The browser has already moved. Close only once vue-router has put the entry
      // back, or an address written by the close would land on the wrong one.
      window.addEventListener('popstate', () => {
        isHistoryMove = false
        closeTopOverlay()
      }, { once: true })
      return false
    }
    positions.set(current, document.body.scrollTop)
  })

  // Called once the new page is in the DOM.
  router.options.scrollBehavior = async (to, from): Promise<false> => {
    const restoring = isHistoryMove
    isHistoryMove = false
    current = historyPosition()
    if (to.path === from.path) return false
    const id = ++navigation
    const top = restoring ? positions.get(current) ?? 0 : 0
    if (await waitForHeight(top, () => id !== navigation)) document.body.scrollTop = top
    return false
  }
}
