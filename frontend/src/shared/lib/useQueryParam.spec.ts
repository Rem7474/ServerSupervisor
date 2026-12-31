import { flushPromises, mount } from '@vue/test-utils'
import { expect, it } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useQueryParam } from './useQueryParam'

async function setup(url: string) {
  const page = { template: '<div />' }
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/a', component: page }, { path: '/b', component: page }] })
  await router.push(url)
  let value!: ReturnType<typeof useQueryParam<string>>
  mount({ setup() { value = useQueryParam<string>('kind', 'all', ['all', 'os', 'app']); return () => null } }, { global: { plugins: [router] } })
  return { router, value }
}

it('writes the address, leaves the rest of it alone and drops the default value', async () => {
  const { router, value } = await setup('/a?tab=x#part')
  value.value = 'os'
  await flushPromises()
  expect(router.currentRoute.value.fullPath).toBe('/a?tab=x&kind=os#part')
  value.value = 'all'
  await flushPromises()
  expect(router.currentRoute.value.fullPath).toBe('/a?tab=x#part')
})

it('follows the address, but not the one of the next page', async () => {
  const { router, value } = await setup('/a?kind=nonsense')
  expect(value.value).toBe('all')
  await router.push('/a?kind=app')
  expect(value.value).toBe('app')
  await router.push('/b')
  expect(value.value).toBe('app')
})

it('keeps both of two values written in a row', async () => {
  const page = { template: '<div />' }
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/a', component: page }] })
  await router.push('/a')
  let q!: ReturnType<typeof useQueryParam<string>>
  let kind!: ReturnType<typeof useQueryParam<string>>
  mount({ setup() { q = useQueryParam<string>('q', ''); kind = useQueryParam<string>('kind', 'all'); return () => null } }, { global: { plugins: [router] } })
  q.value = 'web'
  kind.value = 'os'
  await flushPromises()
  expect(router.currentRoute.value.query).toEqual({ q: 'web', kind: 'os' })
})
