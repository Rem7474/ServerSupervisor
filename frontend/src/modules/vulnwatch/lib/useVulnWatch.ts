import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getApiErrorMessage } from '../../../api/client'
import { useActiveItems, useSummary } from '../queries'
import { runAgeDays, sortItems, STALE_RUN_DAYS } from './vulnwatch'

/** The head, counters and list of the watch. */
export function useVulnWatch() {
  const { t } = useI18n()
  const summaryQuery = useSummary()
  const itemsQuery = useActiveItems()

  const summary = computed(() => summaryQuery.data.value)
  const run = computed(() => summary.value?.last_run)
  const items = computed(() => sortItems(itemsQuery.data.value ?? []))
  // "Now" moves with each reading: due dates age without a timer of their own.
  const now = computed(() => summaryQuery.dataUpdatedAt.value || Date.now())

  const runAge = computed(() => (run.value ? runAgeDays(run.value.run_date, now.value) : 0))
  const staleDays = computed(() => (runAge.value > STALE_RUN_DAYS ? runAge.value : 0))
  /** P3 the last pass counted without giving them a line. */
  const uncountedP3 = computed(() =>
    Math.max(0, (summary.value?.counts.p3 ?? 0) - items.value.filter((v) => v.priority === 'P3').length))

  const loading = computed(() => summaryQuery.isPending.value || itemsQuery.isPending.value)
  const error = computed(() => {
    const e = summaryQuery.error.value ?? itemsQuery.error.value
    return e ? getApiErrorMessage(e, t('vulnwatch.loadError')) : ''
  })

  const expanded = ref(new Set<number>())
  function toggle(id: number): void {
    const next = new Set(expanded.value)
    if (!next.delete(id)) next.add(id)
    expanded.value = next
  }

  return { summary, run, items, now, staleDays, uncountedP3, loading, error, expanded, toggle }
}
