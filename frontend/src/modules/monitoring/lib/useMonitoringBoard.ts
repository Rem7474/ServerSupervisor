import { computed } from 'vue'
import { useQueryParam } from '../../../shared/lib/useQueryParam'
import { matchesMonitoringSearch } from '../../../utils/monitoringRows'
import { useCertificates, useUptimeBoard } from '../queries'
import { buildTiles, LEVELS, type BoardTile } from './board'

export const PERIODS = ['24h', '90d'] as const
export type Period = (typeof PERIODS)[number]
export const DENSITIES = ['full', 'compact'] as const

export interface BarSlice {
  start: Date
  percent: number | null | undefined
}

const DAY_MS = 86_400_000

export function useMonitoringBoard() {
  const board = useUptimeBoard()
  const certificates = useCertificates()

  const search = useQueryParam('q', '')
  const period = useQueryParam<Period>('period', '24h', PERIODS)
  const density = useQueryParam('density', 'full', DENSITIES)

  const all = computed(() => buildTiles(board.data.value?.probes ?? [], certificates.data.value ?? []))
  const tiles = computed(() => all.value.filter((tile) => matchesMonitoringSearch(tile.row, search.value)))
  const counts = computed(() => LEVELS
    .map((level) => ({ level, count: all.value.filter((tile) => tile.level === level).length }))
    .filter(({ count }) => count > 0))

  const outages = computed(() => {
    const names = new Map(tiles.value.map(({ row }) => [row.probe?.id, row.name]))
    return (board.data.value?.outages ?? []).flatMap((o) => {
      const name = names.get(o.probe_id)
      return name ? [{ ...o, name }] : []
    })
  })

  /** What the bar of a tile shows, oldest first. */
  function bar({ figures }: BoardTile): BarSlice[] {
    const data = board.data.value
    if (!figures || !data) return []
    if (period.value === '24h') {
      const start = Date.parse(data.slot_start)
      return figures.slots.map((percent, i) => ({ start: new Date(start + i * data.slot_minutes * 60_000), percent }))
    }
    const today = Math.floor(Date.parse(data.generated_at) / DAY_MS) * DAY_MS
    return figures.days.map((percent, i) => ({ start: new Date(today - (figures.days.length - 1 - i) * DAY_MS), percent }))
  }

  return {
    search,
    period,
    density,
    all,
    tiles,
    counts,
    outages,
    bar,
    loading: computed(() => board.isPending.value || certificates.isPending.value),
    failed: computed(() => board.isError.value || certificates.isError.value),
    updatedAt: computed(() => board.data.value?.generated_at),
  }
}
