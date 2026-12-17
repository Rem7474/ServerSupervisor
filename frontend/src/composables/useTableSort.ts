import { computed, ref, type Ref } from 'vue'
import { compareValues } from '../utils/sort'

export type SortDirection = 'asc' | 'desc'

/**
 * Reusable client-side table sorting state for `SortableHeader`-driven tables.
 * Uses `compareValues` so strings follow the active UI locale collation and
 * nullish values sort last.
 */
export function useTableSort<T, K extends string>(
  items: () => readonly T[],
  defaultKey: NoInfer<K> | null,
  accessors: Record<K, (item: T) => unknown>,
  defaultDir: SortDirection = 'asc',
) {
  const sortKey = ref<K | null>(defaultKey) as Ref<K | null>
  const sortDir = ref<SortDirection>(defaultDir)

  function toggleSort(key: K): void {
    if (sortKey.value === key) {
      sortDir.value = sortDir.value === 'asc' ? 'desc' : 'asc'
    } else {
      sortKey.value = key
      sortDir.value = 'asc'
    }
  }

  const sortedItems = computed<T[]>(() => {
    const list = items()
    if (sortKey.value === null) return [...list]
    const getter = accessors[sortKey.value]
    return [...list].sort((a, b) => compareValues(getter(a), getter(b), sortDir.value))
  })

  return { sortKey, sortDir, toggleSort, sortedItems }
}
