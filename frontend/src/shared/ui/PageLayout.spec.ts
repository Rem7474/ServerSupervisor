import { mount } from '@vue/test-utils'
import { expect, it } from 'vitest'
import PageLayout from './PageLayout.vue'

it('names the browser tab after the page, until the page is left', async () => {
  const first = mount(PageLayout, { props: { title: 'Inventaire' } })
  expect(document.title).toBe('Inventaire · ServerSupervisor')
  await first.setProps({ title: 'Conteneurs' })
  expect(document.title).toBe('Conteneurs · ServerSupervisor')

  const next = mount(PageLayout, { props: { title: 'Logs' } })
  first.unmount()
  expect(document.title).toBe('Logs · ServerSupervisor')
  next.unmount()
  expect(document.title).toBe('ServerSupervisor')
})
