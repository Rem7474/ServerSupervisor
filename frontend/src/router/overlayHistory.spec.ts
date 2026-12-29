import { describe, it, expect, afterEach, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, h, ref } from 'vue'
import { createRouter, createWebHistory, type RouterHistory } from 'vue-router'
import { installScrollMemory } from './scroll'
import { useModalChrome } from '../composables/useModalChrome'
import { useConfirmDialog } from '../composables/useConfirmDialog'

const page = { template: '<div />' }
let history: RouterHistory
const wrappers: VueWrapper[] = []

async function start() {
  window.history.replaceState(null, '', '/')
  history = createWebHistory()
  const router = createRouter({
    history,
    routes: [{ path: '/', component: page }, { path: '/hosts/:id', component: page }],
  })
  installScrollMemory(router)
  await router.push('/')
  await router.push('/hosts/a')
  await flushPromises()
  return router
}

function openOverlay(persistent = false) {
  const open = ref(true)
  wrappers.push(mount(defineComponent({
    setup() {
      const root = ref<HTMLElement | null>(null)
      useModalChrome(root, open, { onClose: () => { open.value = false }, persistent })
      return () => h('div', { ref: root })
    },
  })))
  return open
}

/** A real back, and the popstate vue-router triggers to restore the entry when it refuses it. */
async function back(): Promise<void> {
  window.history.back()
  for (let i = 0; i < 5; i += 1) {
    await new Promise((resolve) => { setTimeout(resolve, 10) })
    await flushPromises()
  }
}

afterEach(() => {
  while (wrappers.length) wrappers.pop()?.unmount()
  history.destroy()
})

describe('overlays and the history', () => {
  it('closes nested overlays one back at a time, then leaves the page', async () => {
    const router = await start()
    const below = openOverlay()
    const above = openOverlay()
    await flushPromises()

    await back()
    expect([below.value, above.value]).toEqual([true, false])
    expect(window.location.pathname).toBe('/hosts/a')

    await back()
    expect(below.value).toBe(false)
    expect(router.currentRoute.value.path).toBe('/hosts/a')

    await back()
    expect(router.currentRoute.value.path).toBe('/')
  })

  it('blocks a back on a persistent overlay without closing it', async () => {
    const router = await start()
    const secret = openOverlay(true)
    await flushPromises()

    await back()
    expect(secret.value).toBe(true)
    expect(router.currentRoute.value.path).toBe('/hosts/a')
    expect(window.location.pathname).toBe('/hosts/a')
  })

  it('still opens the next page at the top after a refused back', async () => {
    const router = await start()
    openOverlay()
    await flushPromises()
    await back()
    Object.defineProperty(document.body, 'scrollHeight', { configurable: true, value: 3000 })
    document.body.scrollTop = 400

    await router.push('/hosts/b')
    await flushPromises()

    await vi.waitFor(() => expect(document.body.scrollTop).toBe(0))
  })

  it('answers "no" to a pending confirmation when the page changes', async () => {
    const router = await start()
    const answer = useConfirmDialog().confirm({ message: 'delete?' })

    await router.push('/hosts/b')

    await expect(answer).resolves.toBe(false)
    expect(useConfirmDialog().isOpen.value).toBe(false)
  })
})

describe('focus when a dialog opens', () => {
  afterEach(() => { vi.mocked(window.matchMedia).mockRestore?.() })

  async function focusedOnOpen(coarse: boolean): Promise<string | undefined> {
    await start()
    const spy = vi.spyOn(window, 'matchMedia').mockReturnValue({ matches: coarse } as MediaQueryList)
    const open = ref(false)
    wrappers.push(mount(defineComponent({
      setup() {
        const root = ref<HTMLElement | null>(null)
        useModalChrome(root, open)
        return () => h('div', { ref: root, class: 'dialog' }, open.value ? [h('input')] : [])
      },
    }), { attachTo: document.body }))
    open.value = true
    await flushPromises()
    spy.mockRestore()
    return document.activeElement?.tagName
  }

  it('focuses the first field with a mouse, the dialog itself on a touch screen', async () => {
    expect(await focusedOnOpen(false)).toBe('INPUT')
    wrappers.pop()?.unmount()
    history.destroy()
    expect(await focusedOnOpen(true)).toBe('DIV')
  })
})
