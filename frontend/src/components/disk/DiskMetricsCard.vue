<template>
  <div class="card">
    <div class="card-header d-flex align-items-center justify-content-between">
      <h3 class="card-title">
        {{ t('monitoring.diskUsageTitle') }}
      </h3>
    </div>
    <div
      v-if="loading && !metrics.length"
      class="card-body text-center py-4"
    >
      <LoadingSkeleton
        variant="card"
        :lines="3"
      />
    </div>
    <div
      v-else-if="metrics.length === 0"
      class="card-body"
    >
      <EmptyState
        :icon="IconClock"
        :title="t('monitoring.noDiskData')"
        :subtitle="t('monitoring.noDiskDataHint')"
      />
    </div>
    <div
      v-else
      class="table-responsive"
    >
      <PhoneListHeader :label="t('monitoring.mountCount', { count: metrics.length }, metrics.length)">
        <SortSelect
          v-model:sort-key="sortKey"
          v-model:direction="sortDir"
          class="btn-sm"
          :options="sortOptions"
        />
      </PhoneListHeader>
      <table class="table table-vcenter table-striped card-table table-mobile-md">
        <thead>
          <tr>
            <th>
              <SortableHeader
                :label="t('monitoring.mountPoint')"
                :active="sortKey === 'mount_point'"
                :direction="sortDir"
                @toggle="toggleSort('mount_point')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('monitoring.usage')"
                :active="sortKey === 'used_gb'"
                :direction="sortDir"
                @toggle="toggleSort('used_gb')"
              />
            </th>
            <th class="w-25">
              <SortableHeader
                :label="t('monitoring.spaceUsage')"
                :active="sortKey === 'used_percent'"
                :direction="sortDir"
                @toggle="toggleSort('used_percent')"
              />
            </th>
            <th class="w-25">
              <SortableHeader
                :label="t('monitoring.inodes')"
                :active="sortKey === 'inodes_percent'"
                :direction="sortDir"
                @toggle="toggleSort('inodes_percent')"
              />
            </th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="metric in sortedMetrics"
            :key="metric.mount_point"
            class="flex-row"
          >
            <td class="text-break flex-fill overflow-hidden">
              <div class="d-flex align-items-start gap-2">
                <div class="fw-bold me-auto">
                  {{ metric.mount_point }}
                </div>
                <span
                  class="d-md-none flex-shrink-0"
                  :class="getMetricColorClass(metric.used_percent, 'text')"
                >{{ metric.used_percent.toFixed(1) }}%</span>
              </div>
              <div class="text-muted small">
                {{ metric.filesystem }}<span class="d-md-none"> · {{ formatGB(metric.used_gb) }} / {{ formatGB(metric.size_gb) }}</span>
              </div>
              <div class="d-md-none progress progress-sm mt-1">
                <div
                  class="progress-bar"
                  :class="getMetricColorClass(metric.used_percent, 'bg')"
                  :style="{ width: metric.used_percent + '%' }"
                />
              </div>
              <div
                v-if="metric.forecast_days_until_full != null"
                class="d-md-none small mt-1"
                :class="forecastClass(metric.forecast_days_until_full)"
              >
                {{ t('monitoring.forecastFull', { days: Math.round(metric.forecast_days_until_full) }) }}
              </div>
              <div
                v-if="metric.inodes_percent >= INODES_WARN_PERCENT"
                class="d-md-none small text-muted"
              >
                {{ t('monitoring.inodes') }} : {{ metric.inodes_used }} / {{ metric.inodes_total }}
              </div>
            </td>
            <td class="d-none d-md-table-cell">
              <span class="text-muted">{{ formatGB(metric.used_gb) }} / {{ formatGB(metric.size_gb) }}</span>
            </td>
            <td class="d-none d-md-table-cell">
              <div class="d-flex align-items-center gap-2">
                <div class="progress progress-sm flex-grow-1">
                  <div
                    class="progress-bar"
                    :class="getMetricColorClass(metric.used_percent, 'bg')"
                    :style="{ width: metric.used_percent + '%' }"
                  />
                </div>
                <span class="text-muted small">{{ metric.used_percent.toFixed(1) }}%</span>
              </div>
              <div
                v-if="metric.forecast_days_until_full != null"
                class="small mt-1"
                :class="forecastClass(metric.forecast_days_until_full)"
                :title="t('monitoring.forecastTooltip')"
              >
                {{ t('monitoring.forecastFull', { days: Math.round(metric.forecast_days_until_full) }) }}
              </div>
            </td>
            <td class="d-none d-md-table-cell">
              <div
                v-if="metric.inodes_total > 0"
                class="d-flex align-items-center gap-2"
              >
                <div class="progress progress-sm flex-grow-1">
                  <div
                    class="progress-bar"
                    :class="getMetricColorClass(metric.inodes_percent, 'bg')"
                    :style="{ width: metric.inodes_percent + '%' }"
                  />
                </div>
                <span class="text-muted small">{{ metric.inodes_used }} / {{ metric.inodes_total }}</span>
              </div>
              <span
                v-else
                class="text-muted small"
              >N/A</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconClock } from '@tabler/icons-vue'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import EmptyState from '../EmptyState.vue'
import SortableHeader from '../common/SortableHeader.vue'
import SortSelect from '../../shared/ui/SortSelect.vue'
import PhoneListHeader from '../../shared/ui/PhoneListHeader.vue'
import { useTableSort } from '../../composables/useTableSort'
import { useDiskMetrics, type DiskMetric } from '../../composables/useDiskMetrics'
import { getMetricColorClass } from '../../utils/metricColor'

const { t } = useI18n()

const props = withDefaults(defineProps<{
  hostId: string
  initialMetrics?: DiskMetric[] | null
}>(), {
  initialMetrics: null,
})

const { metrics, loading, load } = useDiskMetrics(props.hostId, props.initialMetrics)

const { sortKey, sortDir, toggleSort, sortedItems: sortedMetrics } = useTableSort(
  () => metrics.value,
  'mount_point',
  {
    mount_point: (m) => m.mount_point,
    used_gb: (m) => m.used_gb,
    used_percent: (m) => m.used_percent,
    inodes_percent: (m) => m.inodes_percent,
  },
)

// Below this, inode usage is left out of the phone card.
const INODES_WARN_PERCENT = 80

const sortOptions = computed(() => [
  { key: 'mount_point', label: t('monitoring.mountPoint') },
  { key: 'used_gb', label: t('monitoring.usage') },
  { key: 'used_percent', label: t('monitoring.spaceUsage') },
  { key: 'inodes_percent', label: t('monitoring.inodes') },
])

onMounted(async () => {
  if (props.initialMetrics) return
  await load()
})

function formatGB(bytes: number): string {
  return `${bytes.toFixed(1)}G`
}

function forecastClass(days: number): string {
  if (days <= 14) return 'text-danger'
  if (days <= 30) return 'text-warning'
  return 'text-muted'
}
</script>
