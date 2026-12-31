import { describe, it, expect, vi, afterEach } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { nextTick, ref } from 'vue'
import { revealOnOpen } from './useReveal'

const realMatchMedia = window.matchMedia
const pointer = (fine: boolean) => {
  window.matchMedia = ((query: string) => ({ matches: query === '(pointer: fine)' && fine, media: query })) as unknown as typeof window.matchMedia
}

describe('revealOnOpen', () => {
  afterEach(() => {
    window.matchMedia = realMatchMedia
    document.body.innerHTML = ''
  })

  it.each([
    [true, 'INPUT'],
    [false, 'BODY'],
  ])('scrolls to the opened form, focusing its first field with a fine pointer only (%s)', async (fine, focused) => {
    pointer(fine)
    const el = document.createElement('div')
    el.innerHTML = '<input type="hidden"><input>'
    el.scrollIntoView = vi.fn()
    document.body.appendChild(el)
    const open = ref(false)
    revealOnOpen(() => open.value, () => el)

    open.value = true
    await nextTick()
    await flushPromises()

    expect(el.scrollIntoView).toHaveBeenCalled()
    expect(document.activeElement?.tagName).toBe(focused)
  })
})
