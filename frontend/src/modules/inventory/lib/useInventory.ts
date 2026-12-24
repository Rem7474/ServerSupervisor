import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { inventoryApi as api } from '../api'
import { getApiErrorMessage, isApiAbort } from '../../../api/client'
import type { InventoryTarget } from '../../../types/generated'
import { INVENTORY_STATUSES, asInventoryStatus, sortTargets, type InventoryStatus } from './inventory'
import { useAbortSignal } from '../../../composables/useAbortSignal'
import { useAutoRefresh } from '../../../composables/useAutoRefresh'

export const INVENTORY_REFRESH_SEC = 60

/** Overview of every machine: state of its reading, pending security updates, reboot. */
export function useInventory() {
  const { t } = useI18n()
  const signal = useAbortSignal()
  const targets = ref<InventoryTarget[]>([])
  const loading = ref(true)
  const error = ref('')
  const statusFilter = ref<InventoryStatus | ''>('')

  async function load(): Promise<void> {
    try {
      targets.value = (await api.getInventoryTargets(signal)).data ?? []
      error.value = ''
      lastUpdatedAt.value = new Date()
    } catch (e: unknown) {
      if (isApiAbort(e)) return
      error.value = getApiErrorMessage(e, t('inventory.loadError'))
    } finally {
      loading.value = false
    }
  }
  const { autoRefresh, lastUpdatedAt } = useAutoRefresh(load, { intervalSec: INVENTORY_REFRESH_SEC })

  const segments = computed(() =>
    INVENTORY_STATUSES
      .map((status) => ({ status, count: targets.value.filter((x) => asInventoryStatus(x.status) === status).length }))
      .filter((s) => s.count > 0),
  )
  const currentCount = computed(() => segments.value.find((s) => s.status === 'current')?.count ?? 0)
  // Counts what was read; a machine whose updates are unknown is counted apart.
  const security = computed(() => {
    const read = targets.value.filter((x) => x.security_updates != null)
    return {
      updates: read.reduce((n, x) => n + (x.security_updates ?? 0), 0),
      machines: read.filter((x) => (x.security_updates ?? 0) > 0).length,
      unknown: targets.value.length - read.length,
    }
  })
  const rebootCount = computed(() => targets.value.filter((x) => x.reboot_required).length)

  const visibleTargets = computed(() =>
    sortTargets(targets.value.filter((x) => !statusFilter.value || asInventoryStatus(x.status) === statusFilter.value)),
  )

  function toggleStatus(status: InventoryStatus): void {
    statusFilter.value = statusFilter.value === status ? '' : status
  }

  return {
    targets, loading, error, statusFilter, segments, currentCount, security, rebootCount, visibleTargets,
    autoRefresh, lastUpdatedAt, load, toggleStatus,
  }
}
