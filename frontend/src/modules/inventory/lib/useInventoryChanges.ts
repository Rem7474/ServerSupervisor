import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { getApiErrorMessage } from '../../../api/client'
import { useQueryParam } from '../../../shared/lib/useQueryParam'
import type { InventoryChange } from '../../../types/generated'
import dayjs from '../../../utils/dayjs'
import { useChanges } from '../queries'

export const CHANGE_PERIODS = ['7', '30', '90'] as const
export const CHANGE_KINDS = ['package', 'container', 'app', 'runtime', 'os', 'kernel', 'section'] as const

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
  const period = useQueryParam<(typeof CHANGE_PERIODS)[number]>('period', '30', CHANGE_PERIODS)
  const targetId = useQueryParam<string>('machine', '')
  const kind = useQueryParam<(typeof CHANGE_KINDS)[number] | ''>('kind', '', CHANGE_KINDS)

  const query = useChanges(() => ({ days: Number(period.value), targetId: targetId.value, kind: kind.value }))
  const changes = computed(() => query.data.value?.pages.flatMap((p) => p.items) ?? [])
  const days = computed(() => groupChanges(changes.value))
  const error = computed(() => (query.error.value ? getApiErrorMessage(query.error.value, t('inventory.changesLoadError')) : ''))

  return {
    days, error, period, targetId, kind,
    loadedCount: computed(() => changes.value.length),
    loading: query.isFetching, hasMore: query.hasNextPage, moreFailed: query.isFetchNextPageError,
    loadMore: () => query.fetchNextPage(),
  }
}
