import { describe, it, expect } from 'vitest'
import { ref } from 'vue'
import { useTableSort } from './useTableSort'

describe('useTableSort', () => {
  it('sorts by default key, toggles direction, and switches keys cleanly', () => {
    const rows = ref([
      { name: 'zebra', count: 2 },
      { name: 'alpha', count: 10 },
      { name: 'beta', count: 1 },
    ])

    const { sortKey, sortDir, toggleSort, sortedItems } = useTableSort(
      () => rows.value,
      'name',
      {
        name: (r) => r.name,
        count: (r) => r.count,
      },
    )

    expect(sortedItems.value.map((r) => r.name)).toEqual(['alpha', 'beta', 'zebra'])

    toggleSort('name')
    expect(sortDir.value).toBe('desc')
    expect(sortedItems.value.map((r) => r.name)).toEqual(['zebra', 'beta', 'alpha'])

    toggleSort('count')
    expect(sortKey.value).toBe('count')
    expect(sortDir.value).toBe('asc')
    expect(sortedItems.value.map((r) => r.count)).toEqual([1, 2, 10])
  })
})
