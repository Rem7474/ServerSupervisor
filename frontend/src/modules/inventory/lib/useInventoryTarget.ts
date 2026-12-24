import { ref, watch, type Ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { inventoryApi as api } from '../api'
import { getApiErrorMessage, isApiAbort } from '../../../api/client'
import type { InventoryComponent, InventoryTarget } from '../../../types/generated'
import { useAbortSignal } from '../../../composables/useAbortSignal'

const SEARCH_DELAY_MS = 250

/** Inventory of one machine: its dated sections, and its components by page. */
export function useInventoryTarget(targetId: Ref<string>) {
  const { t } = useI18n()
  const signal = useAbortSignal()
  const target = ref<InventoryTarget | null>(null)
  const loading = ref(true)
  const error = ref('')

  const components = ref<InventoryComponent[]>([])
  const nextCursor = ref('')
  const componentsLoading = ref(false)
  const kind = ref('')
  const name = ref('')

  async function loadTarget(): Promise<void> {
    loading.value = true
    error.value = ''
    try {
      target.value = (await api.getInventoryTarget(targetId.value, signal)).data
    } catch (e: unknown) {
      if (!isApiAbort(e)) error.value = getApiErrorMessage(e, t('inventory.loadError'))
    } finally {
      loading.value = false
    }
  }

  // An answer to a search the user has since changed is dropped.
  let request = 0
  async function fetchComponents(cursor: string): Promise<void> {
    const current = ++request
    componentsLoading.value = true
    try {
      const { data } = await api.getInventoryComponents(targetId.value, {
        kind: kind.value || undefined, name: name.value.trim() || undefined, cursor: cursor || undefined,
      }, signal)
      if (current !== request) return
      components.value = cursor ? [...components.value, ...data.items] : data.items
      nextCursor.value = data.next_cursor ?? ''
    } catch (e: unknown) {
      if (current === request && !isApiAbort(e)) error.value = getApiErrorMessage(e, t('inventory.loadError'))
    } finally {
      if (current === request) componentsLoading.value = false
    }
  }
  const loadMore = (): Promise<void> => fetchComponents(nextCursor.value)

  async function load(): Promise<void> {
    await Promise.all([loadTarget(), fetchComponents('')])
  }

  let timer: ReturnType<typeof setTimeout> | undefined
  watch(name, (_, __, onCleanup) => {
    timer = setTimeout(() => void fetchComponents(''), SEARCH_DELAY_MS)
    onCleanup(() => clearTimeout(timer))
  })
  watch(kind, () => void fetchComponents(''))
  watch(targetId, () => void load())

  return { target, loading, error, components, nextCursor, componentsLoading, kind, name, load, loadMore }
}
