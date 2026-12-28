import { computed, toValue, type MaybeRefOrGetter } from 'vue'
import { useI18n } from 'vue-i18n'
import { getApiErrorMessage } from '../../../api/client'
import type { VulnMachine } from '../../../types/generated'
import { useItems } from '../queries'
import { isActive, machineWatchRoute, sortItems } from './vulnwatch'

/** The active lines of one machine, and where the watch shows them. */
export function useHostVuln(hostId: MaybeRefOrGetter<string>) {
  const { t } = useI18n()
  const { data, error, isPending, dataUpdatedAt } = useItems()
  const onHost = (m: VulnMachine): boolean => m.host_id === toValue(hostId)

  const lines = computed(() => sortItems(data.value ?? []).filter((v) => isActive(v) && v.machines.some(onHost)))
  const watchRoute = computed(() => {
    const name = lines.value[0]?.machines.find(onHost)?.name
    return name ? machineWatchRoute(name) : '/security/watch'
  })

  return {
    lines, watchRoute, isPending,
    loaded: computed(() => data.value !== undefined),
    error: computed(() => (error.value ? getApiErrorMessage(error.value, t('vulnwatch.loadError')) : '')),
    now: dataUpdatedAt,
  }
}
