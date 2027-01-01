import { vi } from 'vitest'
import type { VueWrapper } from '@vue/test-utils'

/** Every width query answers "phone". Undo it with `vi.unstubAllGlobals()`. For tests. */
export function onPhone(): void {
  vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener: vi.fn(), removeEventListener: vi.fn() }))
}

/** Opens the actions menu of the row named `name` and returns its entries by text. For tests. */
export async function openRowMenu(wrapper: VueWrapper, name: string): Promise<Map<string, HTMLButtonElement>> {
  await wrapper.get(`[data-test="row-actions"][aria-label$=": ${name}"]`).trigger('click')
  const entries = document.body.querySelectorAll<HTMLButtonElement>('[role="menu"] [role="menuitem"]')
  return new Map([...entries].map((e) => [e.textContent?.trim() ?? '', e]))
}
