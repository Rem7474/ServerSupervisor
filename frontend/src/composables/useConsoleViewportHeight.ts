import { onBeforeUnmount } from 'vue'

/**
 * Keeps --console-vh equal to the height actually visible, which the consoles
 * size themselves with on a phone: `100dvh` does not reliably follow the
 * address bar, and never the on-screen keyboard. On desktop the terminal's
 * sticky side panel uses it so that its bottom edge stays reachable.
 */
export function useConsoleViewportHeight(): void {
  function update(): void {
    const height = window.visualViewport?.height ?? window.innerHeight
    document.documentElement.style.setProperty('--console-vh', `${height}px`)
  }
  update()
  window.visualViewport?.addEventListener('resize', update)
  window.addEventListener('resize', update)
  onBeforeUnmount(() => {
    window.visualViewport?.removeEventListener('resize', update)
    window.removeEventListener('resize', update)
  })
}
