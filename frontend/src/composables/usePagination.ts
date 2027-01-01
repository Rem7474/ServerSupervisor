import { computed, isRef, ref, watch, Ref, ComputedRef, type WatchSource } from 'vue'
import { useMediaQuery } from './useMediaQuery'

type RefLike<T> = { value: T } | Ref<T>

interface PaginationOptions<T> {
  items?: T[] | RefLike<T[]>
  pageSize?: number
  initialPage?: number
  /** Search, filters and sort of the list: a change goes back to its start. */
  resetOn?: WatchSource<unknown>[]
  /** From 768 px, show the whole list instead of numbered pages. */
  allFromTablet?: boolean
}

/** What `shared/ui/ListFooter.vue` shows: `<ListFooter v-bind="footer" @select="setPage" @more="nextPage" />`. */
export interface ListFooterState {
  currentPage: number
  totalPages: number
  pageSize: number
  shown: number
  total: number
  hasMore: boolean
}

interface PaginationApi<T> {
  currentPage: Ref<number>
  totalItems: ComputedRef<number>
  totalPages: ComputedRef<number>
  pagedItems: ComputedRef<T[]>
  nextPage: () => void
  prevPage: () => void
  resetPage: () => void
  setPage: (page: number) => void
  footer: ComputedRef<ListFooterState>
}

/**
 * Slices a list that is already loaded. From 768 px `pagedItems` is the current
 * page; on a phone it is everything up to that page, so that `nextPage` makes the
 * list grow.
 */
export function usePagination<T>(
  { items, pageSize = 10, initialPage = 1, resetOn, allFromTablet = false }: PaginationOptions<T> = {},
): PaginationApi<T> {
  const isPhone = useMediaQuery('(max-width: 767.98px)')
  const currentPage: Ref<number> = ref(initialPage)
  const safePageSize = Math.max(1, pageSize)

  const sourceItems: ComputedRef<T[]> = computed(() => {
    if (!items) return []
    if (Array.isArray(items)) return items
    if (isRef(items)) return items.value
    return Array.isArray(items.value) ? items.value : []
  })

  const totalItems: ComputedRef<number> = computed(() => sourceItems.value.length)
  const totalPages: ComputedRef<number> = computed(() =>
    allFromTablet && !isPhone.value ? 1 : Math.max(1, Math.ceil(totalItems.value / safePageSize)))

  watch(totalPages, (maxPage) => {
    if (currentPage.value > maxPage) currentPage.value = maxPage
  })

  const pagedItems: ComputedRef<T[]> = computed(() => {
    if (allFromTablet && !isPhone.value) return sourceItems.value
    const start = isPhone.value ? 0 : (currentPage.value - 1) * safePageSize
    return sourceItems.value.slice(start, currentPage.value * safePageSize)
  })

  function nextPage(): void {
    if (currentPage.value < totalPages.value) currentPage.value += 1
  }

  function prevPage(): void {
    if (currentPage.value > 1) currentPage.value -= 1
  }

  function resetPage(): void {
    currentPage.value = 1
  }

  function setPage(page: number): void {
    currentPage.value = Math.min(Math.max(1, page), totalPages.value)
  }

  if (resetOn) watch(resetOn, resetPage)

  const footer = computed<ListFooterState>(() => ({
    currentPage: currentPage.value,
    totalPages: totalPages.value,
    pageSize: safePageSize,
    shown: pagedItems.value.length,
    total: totalItems.value,
    hasMore: currentPage.value < totalPages.value,
  }))

  return {
    currentPage,
    totalItems,
    totalPages,
    pagedItems,
    nextPage,
    prevPage,
    resetPage,
    setPage,
    footer,
  }
}
