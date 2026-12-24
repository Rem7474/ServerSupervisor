import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getApiErrorMessage } from '../../../api/client'
import { useQueryParam } from '../../../shared/lib/useQueryParam'
import { useTargets } from '../queries'
import { INVENTORY_STATUSES, asInventoryStatus, sortTargets, type InventoryStatus } from './inventory'

export const INVENTORY_REFRESH_SEC = 60

/** Overview of every machine: state of its reading, pending security updates, reboot. */
export function useInventory() {
  const { t } = useI18n()
  const autoRefresh = ref(true)
  const query = useTargets(() => (autoRefresh.value ? INVENTORY_REFRESH_SEC : 0))
  const targets = computed(() => query.data.value ?? [])
  const loading = query.isPending
  const error = computed(() => (query.error.value ? getApiErrorMessage(query.error.value, t('inventory.loadError')) : ''))
  const lastUpdatedAt = computed(() => (query.dataUpdatedAt.value ? new Date(query.dataUpdatedAt.value) : null))
  const statusFilter = useQueryParam<InventoryStatus | ''>('status', '', INVENTORY_STATUSES)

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
    autoRefresh, lastUpdatedAt, toggleStatus,
  }
}
