<template>
  <PhoneListHeader
    v-if="storages.length"
    :label="t('proxmox.storageCount', { count: storages.length }, storages.length)"
  >
    <SortSelect
      v-model:sort-key="sortKey"
      v-model:direction="sortDir"
      class="btn-sm"
      :options="sortOptions"
    />
  </PhoneListHeader>
  <div class="table-responsive">
    <table
      class="table table-vcenter table-striped card-table table-mobile-md"
      role="table"
    >
      <thead>
        <tr>
          <th>
            <SortableHeader
              :label="t('proxmox.storageColumn')"
              :active="sortKey === 'storage_name'"
              :direction="sortDir"
              @toggle="toggleSort('storage_name')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('proxmox.typeColumn')"
              :active="sortKey === 'storage_type'"
              :direction="sortDir"
              @toggle="toggleSort('storage_type')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('proxmox.totalColumn')"
              :active="sortKey === 'total'"
              :direction="sortDir"
              @toggle="toggleSort('total')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('proxmox.usedColumn')"
              :active="sortKey === 'used'"
              :direction="sortDir"
              @toggle="toggleSort('used')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('proxmox.availableColumn')"
              :active="sortKey === 'avail'"
              :direction="sortDir"
              @toggle="toggleSort('avail')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('proxmox.usageColumn')"
              :active="sortKey === 'usage'"
              :direction="sortDir"
              @toggle="toggleSort('usage')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('proxmox.sharedColumn')"
              :active="sortKey === 'shared'"
              :direction="sortDir"
              @toggle="toggleSort('shared')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('proxmox.statusColumn')"
              :active="sortKey === 'status'"
              :direction="sortDir"
              @toggle="toggleSort('status')"
            />
          </th>
        </tr>
      </thead>
      <tbody role="rowgroup">
        <tr v-if="!storages.length">
          <td colspan="8">
            <EmptyState :title="t('proxmox.noStorageTitle')" />
          </td>
        </tr>
        <tr
          v-for="s in sortedStorages"
          :key="s.id"
          class="flex-row"
          role="row"
        >
          <td
            class="fw-medium flex-fill overflow-hidden"
            role="cell"
          >
            <div class="d-flex align-items-center gap-2">
              <span
                class="me-auto"
                :class="{ 'text-truncate': isPhone }"
              >{{ s.storage_name }}</span>
              <span
                class="d-md-none flex-shrink-0"
                :class="statusClass(s)"
              >{{ statusLabel(s) }}</span>
            </div>
            <div class="d-md-none small fw-normal text-secondary text-break">
              {{ [s.storage_type, s.shared ? t('proxmox.sharedColumn') : '', `${t('proxmox.usedColumn')} ${formatBytes(s.used)} / ${formatBytes(s.total)}`].filter(Boolean).join(' · ') }}
            </div>
            <div class="d-md-none d-flex align-items-center gap-2 small fw-normal">
              <div class="progress progress-sm flex-grow-1">
                <div
                  class="progress-bar"
                  :class="storageColor(s.used, s.total)"
                  :style="`width:${storagePct(s)}%`"
                />
              </div>
              <span class="text-secondary text-nowrap">{{ storagePct(s) }}%</span>
            </div>
          </td>
          <td
            class="d-none d-md-table-cell"
            role="cell"
          >
            <span class="badge bg-secondary-lt text-secondary">{{ s.storage_type }}</span>
          </td>
          <td
            class="d-none d-md-table-cell"
            role="cell"
          >
            {{ formatBytes(s.total) }}
          </td>
          <td
            class="d-none d-md-table-cell"
            role="cell"
          >
            {{ formatBytes(s.used) }}
          </td>
          <td
            class="d-none d-md-table-cell"
            role="cell"
          >
            {{ formatBytes(s.avail) }}
          </td>
          <td
            class="d-none d-md-table-cell"
            role="cell"
          >
            <div class="d-flex align-items-center gap-2 flex-grow-1">
              <div class="progress progress-sm flex-grow-1">
                <div
                  class="progress-bar"
                  :class="storageColor(s.used, s.total)"
                  :style="`width:${storagePct(s)}%`"
                />
              </div>
              <span class="text-muted small text-nowrap">{{ storagePct(s) }}%</span>
            </div>
          </td>
          <td
            class="d-none d-md-table-cell"
            role="cell"
          >
            <span
              v-if="s.shared"
              class="badge bg-azure-lt text-azure"
            >{{ t('proxmox.yesLabel') }}</span>
            <span
              v-else
              class="text-muted"
            >—</span>
          </td>
          <td
            class="d-none d-md-table-cell"
            role="cell"
          >
            <span :class="statusClass(s)">{{ statusLabel(s) }}</span>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { ProxmoxStorage } from '../../types/proxmox'
import EmptyState from '../EmptyState.vue'
import SortableHeader from '../common/SortableHeader.vue'
import PhoneListHeader from '../../shared/ui/PhoneListHeader.vue'
import SortSelect from '../../shared/ui/SortSelect.vue'
import { useMediaQuery } from '../../composables/useMediaQuery'
import { computed } from 'vue'
import { useTableSort } from '../../composables/useTableSort'
import { getMetricColorClass } from '../../utils/metricColor'
import { formatBytes as formatBytesShared } from '../../utils/formatters'

const { t } = useI18n()
const isPhone = useMediaQuery('(max-width: 767.98px)')

const props = defineProps<{ storages: ProxmoxStorage[] }>()

const { sortKey, sortDir, toggleSort, sortedItems: sortedStorages } = useTableSort(
  () => props.storages,
  'storage_name',
  {
    storage_name: (s) => s.storage_name,
    storage_type: (s) => s.storage_type,
    total: (s) => s.total || 0,
    used: (s) => s.used || 0,
    avail: (s) => s.avail || 0,
    usage: (s) => (s.total ? s.used / s.total : 0),
    shared: (s) => (s.shared ? 1 : 0),
    status: (s) => (s.active && s.enabled ? 1 : 0),
  },
)

const sortOptions = computed(() => [
  { key: 'storage_name' as const, label: t('proxmox.storageColumn') },
  { key: 'usage' as const, label: t('proxmox.usageColumn') },
  { key: 'total' as const, label: t('proxmox.totalColumn') },
  { key: 'status' as const, label: t('proxmox.statusColumn') },
])

function statusClass(s: ProxmoxStorage): string {
  return s.active && s.enabled ? 'badge bg-success-lt text-success' : 'badge bg-danger-lt text-danger'
}

function statusLabel(s: ProxmoxStorage): string {
  return s.active && s.enabled ? t('proxmox.activeBadge') : t('proxmox.inactiveBadge')
}

function formatBytes(bytes: number): string {
  return formatBytesShared(bytes || 0)
}

function storagePct(s: ProxmoxStorage): string {
  if (!s.total) return '0'
  return ((s.used / s.total) * 100).toFixed(1)
}

function storageColor(used: number, total: number): string {
  if (!total) return 'bg-secondary'
  return getMetricColorClass((used / total) * 100, 'bg')
}
</script>
