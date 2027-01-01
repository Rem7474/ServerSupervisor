import { computed, ref, watch, type Ref } from 'vue'
import { useMediaQuery } from './useMediaQuery'
import type { ListFooterState } from './usePagination'

interface Batch<T> {
  items: T[]
  /** Rows of the whole list, when the server counts them. */
  total?: number
}

export type ServerPagesFooter = Omit<ListFooterState, 'total'> & { total?: number; loading: boolean; manual: boolean }

interface ServerPagesOptions<T, B extends Batch<T>> {
  pageSize: number
  read: (page: number) => Promise<B>
  /** What makes two rows the same one: pages shift when rows arrive. */
  keyOf: (row: T) => unknown
  /** Filters and sort that `read` applies: other values restart the list. */
  filters?: () => unknown
  /** An answer that is still wanted, before its rows are taken. */
  onBatch?: (batch: B, page: number) => void
  onError: (error: unknown, step: 'load' | 'more') => void
}

/**
 * A list the server pages. From 768 px `rows` is the current page; on a phone
 * `more` appends the next one. Fed to `shared/ui/ListFooter.vue`:
 * `<ListFooter v-bind="footer" @select="load" @more="more" />`.
 */
export function useServerPages<T, B extends Batch<T> = Batch<T>>(
  { pageSize, read, keyOf, filters, onBatch, onError }: ServerPagesOptions<T, B>,
) {
  const isPhone = useMediaQuery('(max-width: 767.98px)')
  const rows = ref([]) as Ref<T[]>
  /** The page shown; on a phone, the last one appended. */
  const page = ref(1)
  const total = ref<number>()
  const loading = ref(false)
  const loaded = ref(false)
  const moreFailed = ref(false)
  const full = ref(false)
  // Filters of the rows on screen; undefined while there is no valid first page.
  const applied = ref<string>()
  let latest = 0

  const wanted = (): string => JSON.stringify(filters?.() ?? null)
  const hasMore = computed(() => {
    if (applied.value === undefined) return false
    if (total.value === undefined) return full.value
    // Rows added on top by a refresh count too: everything may be there already.
    return page.value * pageSize < total.value && (!isPhone.value || rows.value.length < total.value)
  })

  // Only the last request counts: an earlier answer arriving late is dropped.
  async function request(target: number, apply: (batch: B) => void, fail: (e: unknown) => void): Promise<boolean> {
    const id = ++latest
    loading.value = true
    const key = wanted()
    try {
      const batch = await read(target)
      if (id !== latest) return false
      onBatch?.(batch, target)
      apply(batch)
      total.value = batch.total
      applied.value = key
      loaded.value = true
      moreFailed.value = false
      return true
    } catch (e: unknown) {
      if (id === latest) fail(e)
      return false
    } finally {
      if (id === latest) loading.value = false
    }
  }

  function load(target = 1): Promise<boolean> {
    page.value = target
    return request(target, (batch) => {
      rows.value = batch.items
      full.value = batch.items.length === pageSize
    }, (e) => {
      applied.value = undefined
      onError(e, 'load')
    })
  }

  async function more(): Promise<boolean> {
    if (loading.value) return false
    if (wanted() !== applied.value) return load()
    const next = page.value + 1
    return request(next, (batch) => {
      const known = new Set(rows.value.map(keyOf))
      rows.value = [...rows.value, ...batch.items.filter((row) => !known.has(keyOf(row)))]
      full.value = batch.items.length === pageSize
      page.value = next
    }, (e) => {
      moreFailed.value = true
      onError(e, 'more')
    })
  }

  // Periodic reading. A failure keeps what is on screen.
  async function refresh(): Promise<boolean> {
    if (loading.value) return false
    if (wanted() !== applied.value) return load(page.value)
    if (!isPhone.value) {
      return request(page.value, (batch) => { rows.value = batch.items }, () => undefined)
    }
    // The rows already there stay in place; new ones go on top.
    return request(1, (batch) => {
      const known = new Set(rows.value.map(keyOf))
      const fresh = batch.items.filter((row) => !known.has(keyOf(row)))
      const whole = batch.total !== undefined && batch.items.length >= batch.total
      // More new rows than a page holds: keeping the old ones would leave a hole.
      if (whole || fresh.length === batch.items.length) {
        rows.value = batch.items
        full.value = batch.items.length === pageSize
        page.value = 1
        return
      }
      const updated = new Map(batch.items.map((row) => [keyOf(row), row]))
      rows.value = [...fresh, ...rows.value.map((row) => updated.get(keyOf(row)) ?? row)]
    }, () => undefined)
  }

  // Page numbers and a grown list do not translate into each other.
  watch(isPhone, () => {
    if (loaded.value && (page.value > 1 || rows.value.length > pageSize)) void load()
  })

  /** Empties the list and drops the answer on its way. */
  function reset(): void {
    latest += 1
    rows.value = []
    page.value = 1
    total.value = undefined
    applied.value = undefined
    loaded.value = false
    loading.value = false
    moreFailed.value = false
  }

  const totalPages = computed(() => Math.max(1, Math.ceil((total.value ?? 0) / pageSize)))
  const footer = computed<ServerPagesFooter>(() => ({
    currentPage: page.value,
    totalPages: totalPages.value,
    pageSize,
    shown: rows.value.length,
    total: total.value,
    hasMore: hasMore.value,
    loading: loading.value,
    // After a failure the next page waits for the button, instead of retrying in a loop.
    manual: moreFailed.value,
  }))

  return { isPhone, rows, page, total, totalPages, loading, loaded, hasMore, footer, load, more, refresh, reset }
}
