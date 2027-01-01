import { computed, ref, watch, type Ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getApiErrorMessage } from '../../../api/client'
import { useQueryParam } from '../../../shared/lib/useQueryParam'
import { useComponents, useTarget } from '../queries'

export const COMPONENT_KINDS = ['package', 'security_update', 'container', 'app', 'runtime', 'os', 'kernel'] as const
const SEARCH_DELAY_MS = 250

/** Inventory of one machine: its dated sections, and its components by page. */
export function useInventoryTarget(targetId: Ref<string>) {
  const { t } = useI18n()
  const kind = useQueryParam<(typeof COMPONENT_KINDS)[number] | ''>('kind', '', COMPONENT_KINDS)
  const search = useQueryParam<string>('q', '')
  const name = ref(search.value)
  watch(name, (value, _, onCleanup) => {
    const timer = setTimeout(() => { search.value = value.trim() }, SEARCH_DELAY_MS)
    onCleanup(() => clearTimeout(timer))
  })

  const reading = useTarget(targetId)
  const list = useComponents(targetId, () => ({ kind: kind.value, name: search.value }))
  const components = computed(() => list.data.value?.pages.flatMap((p) => p.items) ?? [])
  const error = computed(() => {
    const failure = reading.error.value ?? list.error.value
    return failure ? getApiErrorMessage(failure, t('inventory.loadError')) : ''
  })

  return {
    target: reading.data, loading: reading.isPending, error, components, kind, name,
    componentsLoading: list.isFetching, hasMore: list.hasNextPage, moreFailed: list.isFetchNextPageError,
    loadMore: () => list.fetchNextPage(),
  }
}
