import { describe, it, expect, beforeEach, afterEach } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { createRouter, createWebHistory, type RouterHistory } from 'vue-router'
import { installScrollMemory } from './scroll'

const page = { template: '<div />' }
let height: number
let history: RouterHistory
const pause = (ms: number) => new Promise((resolve) => { setTimeout(resolve, ms) })

async function start() {
  window.history.replaceState(null, '', '/')
  history = createWebHistory()
  const router = createRouter({
    history,
    routes: [{ path: '/', component: page }, { path: '/hosts/:id', component: page }],
  })
  installScrollMemory(router)
  await router.push('/')
  await flushPromises()
  return router
}

beforeEach(() => {
  height = 3000
  Object.defineProperty(document.body, 'scrollHeight', { configurable: true, get: () => height })
  Object.defineProperty(document.body, 'clientHeight', { configurable: true, value: 500 })
  document.body.scrollTop = 0
})

afterEach(() => { history.destroy() })

/** Leaves `/` scrolled at 900 for a host page, then goes back while `/` is still short. */
async function leaveScrolledAndReturn() {
  const router = await start()
  document.body.scrollTop = 900
  const home = window.history.state
  await router.push('/hosts/a')
  await flushPromises()
  expect(document.body.scrollTop).toBe(0)

  height = 500
  window.history.replaceState(home, '', '/')
  window.dispatchEvent(new PopStateEvent('popstate', { state: home }))
  await flushPromises()
  expect(router.currentRoute.value.path).toBe('/')
  expect(document.body.scrollTop).toBe(0)
  return router
}

describe('installScrollMemory', () => {
  it('opens a new page at the top and leaves a tab change alone', async () => {
    const router = await start()
    await router.push('/hosts/a')
    await flushPromises()
    document.body.scrollTop = 300
    await router.push('/hosts/a?tab=docker')
    await flushPromises()
    expect(document.body.scrollTop).toBe(300)
    await router.push('/hosts/b')
    await flushPromises()
    expect(document.body.scrollTop).toBe(0)
  })

  it('restores the previous position once the page has grown, even if it rewrites its own query first', async () => {
    const router = await leaveScrolledAndReturn()
    await router.replace('/?tab=all')
    height = 3000
    await expect.poll(() => document.body.scrollTop).toBe(900)
  })

  it('gives up when the user scrolls before the page is ready', async () => {
    await leaveScrolledAndReturn()
    window.dispatchEvent(new Event('wheel'))
    height = 3000
    await pause(150)
    expect(document.body.scrollTop).toBe(0)
  })
})
