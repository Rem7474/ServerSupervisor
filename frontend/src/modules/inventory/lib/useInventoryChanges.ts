import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { inventoryApi as api } from '../api'
import { getApiErrorMessage, isApiAbort } from '../../../api/client'
import type { InventoryChange } from '../../../types/generated'
import dayjs from '../../../utils/dayjs'
import { useAbortSignal } from '../../../composables/useAbortSignal'

export const CHANGE_PERIODS = [7, 30, 90] as const
const PAGE = 200

export interface ChangeGroup {
  targetId: string
  targetName: string
  changes: InventoryChange[]
}
export interface ChangeDay {
  day: string
  groups: ChangeGroup[]
}

/** Changes arrive newest first: one entry per local day, then per machine. */
export function groupChanges(changes: readonly InventoryChange[]): ChangeDay[] {
  const days: ChangeDay[] = []
  for (const c of changes) {
    const day = dayjs.utc(c.detected_at).local().format('YYYY-MM-DD')
    let last = days[days.length - 1]
    if (last?.day !== day) {
      last = { day, groups: [] }
      days.push(last)
    }
    let group = last.groups.find((g) => g.targetId === c.target_id)
    if (!group) {
      group = { targetId: c.target_id, targetName: c.target_name, changes: [] }
      last.groups.push(group)
    }
    group.changes.push(c)
  }
  return days
}

/** History of version changes, by period, machine and type. */
export function useInventoryChanges() {
  const { t } = useI18n()
  const signal = useAbortSignal()
  const changes = ref<InventoryChange[]>([])
  const nextCursor = ref('')
  const loading = ref(false)
  const error = ref('')
  const period = ref<number>(30)
  const targetId = ref('')
  const kind = ref('')

  let request = 0
  async function fetchPage(cursor: string): Promise<void> {
    const current = ++request
    loading.value = true
    error.value = ''
    try {
      const { data } = await api.getInventoryChanges({
        since: dayjs().subtract(period.value, 'day').toISOString(),
        target_id: targetId.value || undefined,
        kind: kind.value || undefined,
        cursor: cursor || undefined,
        limit: PAGE,
      }, signal)
      if (current !== request) return
      changes.value = cursor ? [...changes.value, ...data.items] : data.items
      nextCursor.value = data.next_cursor ?? ''
    } catch (e: unknown) {
      if (current === request && !isApiAbort(e)) error.value = getApiErrorMessage(e, t('inventory.changesLoadError'))
    } finally {
      if (current === request) loading.value = false
    }
  }
  const load = (): Promise<void> => fetchPage('')
  const loadMore = (): Promise<void> => fetchPage(nextCursor.value)

  const days = computed(() => groupChanges(changes.value))
  watch([period, targetId, kind], () => void load())

  return { days, nextCursor, loading, error, period, targetId, kind, load, loadMore }
}
