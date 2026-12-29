import type { Terminal } from '@xterm/xterm'

/**
 * Finger scrolling for an xterm.js terminal, which has no touch gesture of its
 * own. In the normal buffer the history scrolls by lines. A full-screen program
 * (less, vim, htop) has no history and reads the wheel instead, so each line of
 * finger travel is handed to xterm.js as one wheel step, which it turns into
 * arrow keys or mouse reports depending on what the program asked for.
 *
 * Returns the function that detaches it.
 */
export function attachTerminalTouchScroll(term: Terminal, container: HTMLElement): () => void {
  let lastY = 0
  let pending = 0
  let target: EventTarget | null = null

  function scroll(lines: number, screen: Element, touch: Touch): void {
    if (term.buffer.active.type === 'normal' && term.modes.mouseTrackingMode === 'none') {
      term.scrollLines(lines)
      return
    }
    for (let i = 0; i < Math.abs(lines); i++) {
      screen.dispatchEvent(new WheelEvent('wheel', {
        deltaY: Math.sign(lines),
        deltaMode: WheelEvent.DOM_DELTA_LINE,
        clientX: touch.clientX,
        clientY: touch.clientY,
        bubbles: true,
        cancelable: true,
      }))
    }
  }

  function onMove(event: Event): void {
    const { touches } = event as TouchEvent
    const touch = touches[0]
    const screen = term.element?.querySelector('.xterm-screen')
    if (touches.length !== 1 || !touch || !screen) return
    const lineHeight = screen.getBoundingClientRect().height / term.rows
    if (!lineHeight) return
    event.preventDefault()
    pending += (lastY - touch.clientY) / lineHeight
    lastY = touch.clientY
    const lines = Math.trunc(pending)
    if (!lines) return
    pending -= lines
    scroll(lines, screen, touch)
  }

  function release(): void {
    target?.removeEventListener('touchmove', onMove)
    target?.removeEventListener('touchend', release)
    target?.removeEventListener('touchcancel', release)
    target = null
  }

  // The move listeners go on the touched node itself: the renderer replaces the
  // row under the finger while scrolling, and events of a detached node no
  // longer reach the container.
  function onStart(event: TouchEvent): void {
    release()
    const touch = event.touches[0]
    if (event.touches.length !== 1 || !touch || !event.target) return
    // The scrollbar drags on its own, in the opposite direction.
    if ((event.target as Element).closest?.('.scrollbar')) return
    lastY = touch.clientY
    pending = 0
    target = event.target
    target.addEventListener('touchmove', onMove, { passive: false })
    target.addEventListener('touchend', release)
    target.addEventListener('touchcancel', release)
  }

  container.addEventListener('touchstart', onStart, { passive: true })
  return () => {
    release()
    container.removeEventListener('touchstart', onStart)
  }
}
