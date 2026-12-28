import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { getApiErrorMessage } from '../../../api/client'
import { useRuns } from '../queries'

/** The history of the passes, newest first. */
export function useVulnRuns() {
  const { t } = useI18n()
  const query = useRuns()
  const runs = computed(() => query.data.value ?? [])
  const error = computed(() => (query.error.value ? getApiErrorMessage(query.error.value, t('vulnwatch.runsLoadError')) : ''))
  return { runs, error, loading: query.isPending }
}
