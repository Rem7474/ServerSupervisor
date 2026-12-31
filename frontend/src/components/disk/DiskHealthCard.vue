<template>
  <div class="card">
    <div class="card-header d-flex align-items-center justify-content-between">
      <h3 class="card-title">
        {{ t('monitoring.diskSmartStatusTitle') }}
      </h3>
    </div>
    <div
      v-if="loading && !health.length"
      class="card-body text-center py-4"
    >
      <LoadingSkeleton
        variant="card"
        :lines="3"
      />
    </div>
    <div
      v-else-if="health.length === 0"
      class="card-body"
    >
      <EmptyState
        :icon="IconClock"
        :title="t('monitoring.noSmartData')"
        :subtitle="t('monitoring.noSmartDataHint')"
      />
    </div>
    <div
      v-else
      class="table-responsive scroll-table"
    >
      <table class="table table-vcenter table-striped card-table table-sm">
        <thead class="sticky-md-top">
          <tr>
            <th>
              <SortableHeader
                :label="t('monitoring.device')"
                :active="sortKey === 'device'"
                :direction="sortDir"
                @toggle="toggleSort('device')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('common.status')"
                :active="sortKey === 'smart_status'"
                :direction="sortDir"
                @toggle="toggleSort('smart_status')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('monitoring.temperature')"
                :active="sortKey === 'temperature'"
                :direction="sortDir"
                @toggle="toggleSort('temperature')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('monitoring.powerOnHours')"
                :active="sortKey === 'power_on_hours'"
                :direction="sortDir"
                @toggle="toggleSort('power_on_hours')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('monitoring.sectorsHeader')"
                :active="sortKey === 'sectors'"
                :direction="sortDir"
                @toggle="toggleSort('sectors')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('monitoring.powerCycles')"
                :active="sortKey === 'power_cycles'"
                :direction="sortDir"
                @toggle="toggleSort('power_cycles')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('monitoring.ssdWear')"
                :active="sortKey === 'percentage_used'"
                :direction="sortDir"
                @toggle="toggleSort('percentage_used')"
              />
            </th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="disk in sortedHealth"
            :key="disk.device"
          >
            <td class="text-truncate">
              <div class="fw-semibold">
                {{ disk.device }}
              </div>
              <div class="text-muted small text-truncate">
                {{ disk.model }}
                <span
                  v-if="disk.serial_number"
                  class="ms-1"
                >{{ disk.serial_number }}</span>
              </div>
            </td>
            <td>
              <BadgePill
                :tone="smartStatusTone(disk.smart_status)"
                :text="disk.smart_status"
                compact
              />
            </td>
            <td>
              <span v-if="disk.temperature > 0">{{ disk.temperature }}°C</span>
              <span
                v-else
                class="text-muted"
              >N/A</span>
            </td>
            <td>
              <span v-if="disk.power_on_hours > 0">{{ formatNumber(disk.power_on_hours) }}h</span>
              <span
                v-else
                class="text-muted"
              >N/A</span>
            </td>
            <td>
              <span :class="{ 'text-danger fw-medium': disk.realloc_sectors > 10 }">{{ disk.realloc_sectors }}</span>
              <span class="text-muted mx-1">/</span>
              <span :class="{ 'text-danger fw-medium': disk.pending_sectors > 0 }">{{ disk.pending_sectors }}</span>
              <span class="text-muted mx-1">/</span>
              <span :class="{ 'text-danger fw-medium': (disk.uncorrectable_sectors ?? 0) > 0 }">{{ disk.uncorrectable_sectors ?? 0 }}</span>
            </td>
            <td>
              <span v-if="(disk.power_cycles ?? 0) > 0">{{ formatNumber(disk.power_cycles) }}</span>
              <span
                v-else
                class="text-muted"
              >N/A</span>
            </td>
            <td>
              <template v-if="(disk.percentage_used ?? 0) > 0">
                <div class="d-flex align-items-center gap-2">
                  <div class="progress progress-sm flex-grow-1 disk-wear-progress-min-60">
                    <div
                      class="progress-bar"
                      :class="wearColor(disk.percentage_used ?? 0)"
                      :style="`width:${disk.percentage_used}%`"
                    />
                  </div>
                  <span class="text-muted small">{{ disk.percentage_used }}%</span>
                </div>
              </template>
              <span
                v-else
                class="text-muted"
              >N/A</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconClock } from '@tabler/icons-vue'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import EmptyState from '../EmptyState.vue'
import BadgePill from '../common/BadgePill.vue'
import SortableHeader from '../common/SortableHeader.vue'
import { useTableSort } from '../../composables/useTableSort'
import { useDiskHealth, type DiskHealth } from '../../composables/useDiskHealth'
import { smartStatusTone } from '../../utils/diskHealth'
import { formatNumber } from '../../utils/formatters'

const { t } = useI18n()

const props = withDefaults(defineProps<{
  hostId: string
  initialHealth?: DiskHealth[] | null
}>(), {
  initialHealth: null,
})

const { health, loading, load } = useDiskHealth(props.hostId, props.initialHealth)

const { sortKey, sortDir, toggleSort, sortedItems: sortedHealth } = useTableSort(
  () => health.value,
  'device',
  {
    device: (d) => d.device,
    smart_status: (d) => d.smart_status,
    temperature: (d) => d.temperature || 0,
    power_on_hours: (d) => d.power_on_hours || 0,
    sectors: (d) => (d.realloc_sectors || 0) + (d.pending_sectors || 0) + (d.uncorrectable_sectors || 0),
    power_cycles: (d) => d.power_cycles ?? 0,
    percentage_used: (d) => d.percentage_used ?? 0,
  },
)

onMounted(async () => {
  if (props.initialHealth) return
  await load()
})

// percentage_used is SSD/NVMe wear *consumed* (0 = new, high = worn) — same
// "high is bad" direction as a usage metric, unlike Proxmox's own wearout
// column (ProxmoxNodeDisksTab.vue's wearoutColor), which is remaining life
// and therefore inverted. Keeps this file's original 50/80 thresholds
// instead of switching to utils/metricColor.ts's 75/90 — those are tuned
// for CPU/RAM/disk *usage*, not SMART wear-out, which fails at a much lower
// tolerance than "the disk is 80% busy."
function wearColor(pct: number): string {
  if (pct >= 80) return 'bg-danger'
  if (pct >= 50) return 'bg-warning'
  return 'bg-success'
}
</script>

<style scoped>
.disk-wear-progress-min-60 {
  min-width: 60px;
}
</style>
