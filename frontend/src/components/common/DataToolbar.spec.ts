import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import DataToolbar from './DataToolbar.vue'

describe('DataToolbar', () => {
  it('renders compact card-body with search input and inline #filters slot', async () => {
    const wrapper = mount(DataToolbar, {
      props: { searchable: true, search: 'web' },
      slots: {
        filters: '<select class="form-select form-select-sm my-filter"><option>All</option></select>',
        right: '<button type="button" class="my-action">Action</button>',
      },
    })
    expect(wrapper.find('.card-body.py-2').exists()).toBe(true)
    const input = wrapper.find('input[type="search"], input[type="text"]')
    expect(input.exists()).toBe(true)
    expect((input.element as HTMLInputElement).value).toBe('web')
    expect(wrapper.find('[data-test="toolbar-left"] [data-test="toolbar-filters"] .my-filter').exists()).toBe(true)
    expect(wrapper.find('[data-test="toolbar-right"] .my-action').exists()).toBe(true)

    await input.setValue('db-01')
    expect(wrapper.emitted('update:search')).toEqual([['db-01']])
  })

  it('keeps #left and #bottom slots backward-compatible and omits unused #right/#filters wrappers', () => {
    const wrapper = mount(DataToolbar, {
      slots: {
        left: '<span class="custom-left">Left</span>',
        bottom: '<div class="custom-bottom">Bottom</div>',
      },
    })
    expect(wrapper.find('.custom-left').exists()).toBe(true)
    expect(wrapper.find('.custom-bottom').exists()).toBe(true)
    expect(wrapper.find('[data-test="toolbar-filters"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="toolbar-right"]').exists()).toBe(false)
  })

  it('folds the filters on a phone once told how many are in use', async () => {
    const wrapper = mount(DataToolbar, { props: { searchable: true, activeFilters: 2 }, slots: { right: '<i />' } })
    const filters = () => wrapper.get('[data-test="toolbar-right"]').classes()
    expect(filters()).toContain('d-none')
    expect(wrapper.get('[data-test="toolbar-toggle"]').text()).toBe('2')
    await wrapper.get('[data-test="toolbar-toggle"]').trigger('click')
    expect(filters()).not.toContain('d-none')
  })
})
