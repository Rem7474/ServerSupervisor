<template>
  <PhoneListHeader
    v-if="disks.length"
    :label="t('proxmox.diskCount', { count: disks.length }, disks.length)"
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
      class="table table-vcenter card-table table-mobile-md"
      role="table"
    >
      <thead>
        <tr>
          <th>
            <SortableHeader
              :label="t('proxmox.deviceColumn')"
              :active="sortKey === 'dev_path'"
              :direction="sortDir"
              @toggle="toggleSort('dev_path')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('proxmox.modelColumn')"
              :active="sortKey === 'model'"
              :direction="sortDir"
              @toggle="toggleSort('model')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('proxmox.typeColumn')"
              :active="sortKey === 'disk_type'"
              :direction="sortDir"
              @toggle="toggleSort('disk_type')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('proxmox.sizeColumn')"
              :active="sortKey === 'size_bytes'"
              :direction="sortDir"
              @toggle="toggleSort('size_bytes')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('proxmox.smartHealthColumn')"
              :active="sortKey === 'health'"
              :direction="sortDir"
              @toggle="toggleSort('health')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('proxmox.ssdWearColumn')"
              :active="sortKey === 'wearout'"
              :direction="sortDir"
              @toggle="toggleSort('wearout')"
            />
          </th>
        </tr>
      </thead>
      <tbody role="rowgroup">
        <tr v-if="!sortedDisks.length">
          <td colspan="6">
            <EmptyState :title="t('proxmox.noDisksTitle')" />
          </td>
        </tr>
        <tr
          v-for="d in sortedDisks"
          :key="d.id"
          class="flex-row"
          role="row"
        >
          <td
            class="fw-medium font-monospace flex-fill overflow-hidden"
            role="cell"
          >
            <div class="d-flex align-items-center gap-2">
              <span class="me-auto">{{ d.dev_path }}</span>
              <span
                class="d-md-none flex-shrink-0 font-sans-serif"
                :class="healthClass(d.health)"
              >{{ d.health }}</span>
            </div>
            <div class="d-md-none small fw-normal font-sans-serif text-secondary text-break">
              {{ [d.model, d.disk_type?.toUpperCase(), formatBytes(d.size_bytes)].filter(Boolean).join(' · ') }}
            </div>
            <div
              v-if="d.serial"
              class="d-md-none small fw-normal text-secondary text-break"
            >
              {{ d.serial }}
            </div>
            <div
              v-if="d.wearout >= 0"
              class="d-md-none d-flex align-items-center gap-2 small fw-normal font-sans-serif"
            >
              <span class="text-secondary text-nowrap">{{ t('proxmox.ssdWearColumn') }} {{ d.wearout }}%</span>
              <div class="progress progress-sm flex-grow-1">
                <div
                  class="progress-bar"
                  :class="getWearoutColorClass(d.wearout)"
                  :style="`width:${d.wearout}%`"
                />
              </div>
            </div>
          </td>
          <td
            class="d-none d-md-table-cell"
            role="cell"
          >
            {{ d.model || '—' }}<div class="text-muted small">
              {{ d.serial }}
            </div>
          </td>
          <td
            class="d-none d-md-table-cell"
            role="cell"
          >
            <span class="badge bg-secondary-lt text-secondary text-uppercase">{{ d.disk_type || '?' }}</span>
          </td>
          <td
            class="d-none d-md-table-cell"
            role="cell"
          >
            {{ formatBytes(d.size_bytes) }}
          </td>
          <td
            class="d-none d-md-table-cell"
            role="cell"
          >
            <span :class="healthClass(d.health)">{{ d.health }}</span>
          </td>
          <td
            class="d-none d-md-table-cell"
            role="cell"
          >
            <template v-if="d.wearout >= 0">
              <div class="d-flex align-items-center gap-2">
                <div class="progress progress-sm flex-grow-1">
                  <div
                    class="progress-bar"
                    :class="getWearoutColorClass(d.wearout)"
                    :style="`width:${d.wearout}%`"
                  />
                </div>
                <span class="text-muted small text-nowrap">{{ d.wearout }}%</span>
              </div>
            </template>
            <span
              v-else
              class="text-muted"
            >—</span>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import SortableHeader from '../common/SortableHeader.vue'
import EmptyState from '../EmptyState.vue'
import PhoneListHeader from '../../shared/ui/PhoneListHeader.vue'
import SortSelect from '../../shared/ui/SortSelect.vue'
import type { ProxmoxDisk } from '../../types/proxmox'
import { compareValues } from '../../utils/sort'
import { getWearoutColorClass } from '../../utils/metricColor'
import { formatBytes as formatBytesShared } from '../../utils/formatters'

const { t } = useI18n()

const props = defineProps<{ disks: ProxmoxDisk[] }>()

const sortKey = ref('dev_path')
const sortDir = ref<'asc' | 'desc'>('asc')

function toggleSort(key: string) {
  if (sortKey.value === key) {
    sortDir.value = sortDir.value === 'asc' ? 'desc' : 'asc'
    return
  }
  sortKey.value = key
  sortDir.value = 'asc'
}

const sortedDisks = computed(() => {
  const list = [...(props.disks ?? [])]
  list.sort((a, b) => compareValues(
    (a as unknown as Record<string, unknown>)?.[sortKey.value],
    (b as unknown as Record<string, unknown>)?.[sortKey.value],
    sortDir.value,
  ))
  return list
})

const sortOptions = computed(() => [
  { key: 'dev_path', label: t('proxmox.deviceColumn') },
  { key: 'size_bytes', label: t('proxmox.sizeColumn') },
  { key: 'health', label: t('proxmox.smartHealthColumn') },
  { key: 'wearout', label: t('proxmox.ssdWearColumn') },
])

function healthClass(health: string): string {
  if (health === 'PASSED') return 'badge bg-success-lt text-success'
  if (health === 'FAILED') return 'badge bg-danger-lt text-danger'
  return 'badge bg-secondary-lt text-secondary'
}

function formatBytes(bytes: number): string {
  return formatBytesShared(bytes || 0)
}
</script>
