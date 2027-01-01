import { vi } from 'vitest'

/** A touch screen: a coarse pointer and no physical keyboard. Undone by vi.unstubAllGlobals(). */
export function stubTouchScreen(): void {
  const real = window.matchMedia.bind(window)
  vi.stubGlobal('matchMedia', (query: string) => {
    if (!query.includes('pointer')) return real(query)
    return { matches: query === '(pointer: coarse)', media: query, addEventListener: () => {}, removeEventListener: () => {} }
  })
}
