import { describe, it, expect, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises } from '@vue/test-utils'

vi.mock('../views/LoginView.vue', () => ({ default: { template: '<div />' } }))

import router from './index'
import { useGlobalToast } from '../composables/useGlobalToast'

describe('a page that cannot be loaded', () => {
  it('says so and leaves the caches and the page alone while the server is away', async () => {
    setActivePinia(createPinia())
    await router.push('/login')
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')))
    router.addRoute({
      path: '/away',
      component: () => Promise.reject(new TypeError('Failed to fetch dynamically imported module: /assets/x.js')),
    })

    await router.push('/away').catch(() => undefined)
    await flushPromises()

    expect(useGlobalToast().toasts.map((toast) => toast.message)).toHaveLength(1)
    expect(sessionStorage.getItem('ss:chunk-retry-once')).toBeNull()
    expect(router.currentRoute.value.path).toBe('/login')
    vi.unstubAllGlobals()
  })
})
