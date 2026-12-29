import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { nextTick } from 'vue'
import { i18n } from '../../i18n'
import { useTableSort } from '../../composables/useTableSort'
import SortSelect from './SortSelect.vue'

describe('SortSelect', () => {
  it('drives the sort of the table it replaces the header of', async () => {
    const rows = [
      { name: 'b', cpu: 1 },
      { name: 'a', cpu: 9 },
    ]
    const sort = useTableSort(() => rows, 'name', {
      name: (r) => r.name,
      cpu: (r) => r.cpu,
    })
    const wrapper = mount(SortSelect<'name' | 'cpu'>, {
      global: { plugins: [i18n] },
      props: {
        options: [{ key: 'name', label: 'Name' }, { key: 'cpu', label: 'CPU' }],
        sortKey: sort.sortKey.value,
        direction: sort.sortDir.value,
        'onUpdate:sortKey': (key) => { sort.sortKey.value = key },
        'onUpdate:direction': (dir) => { sort.sortDir.value = dir },
      },
    })

    await wrapper.find('select').setValue('cpu')
    expect(sort.sortedItems.value.map((r) => r.cpu)).toEqual([1, 9])

    await wrapper.find('button').trigger('click')
    await nextTick()
    expect(sort.sortedItems.value.map((r) => r.cpu)).toEqual([9, 1])
  })
})
