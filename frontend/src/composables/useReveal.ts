import { nextTick, watch } from 'vue'

export function isNarrowScreen(): boolean {
  return window.matchMedia('(max-width: 991.98px)').matches
}

/**
 * Brings a panel or form that was just opened into view. With `focus`, its
 * first field takes the focus, only with a mouse or trackpad: on a touch
 * screen the keyboard would cover what was just opened.
 */
export async function reveal(target: () => HTMLElement | null | undefined, { focus = false } = {}): Promise<void> {
  await nextTick()
  const el = target()
  if (!el) return
  el.scrollIntoView({ block: isNarrowScreen() ? 'start' : 'nearest' })
  if (focus && window.matchMedia('(pointer: fine)').matches) {
    el.querySelector<HTMLElement>('input:not([type="hidden"]), select, textarea')?.focus({ preventScroll: true })
  }
}

/** Reveals a form each time `key` takes a new truthy value: opened, or switched to another item. */
export function revealOnOpen(key: () => unknown, target: () => HTMLElement | null | undefined): void {
  watch(key, (value) => {
    if (value) void reveal(target, { focus: true })
  })
}
