<template>
  <div>
    <div class="d-flex flex-wrap align-items-center gap-2 mb-3">
      <div
        class="btn-group"
        role="group"
        :aria-label="t('ups.period')"
      >
        <button
          v-for="p in PERIODS"
          :key="p"
          type="button"
          class="btn btn-sm"
          :class="{ 'btn-primary': p === period }"
          :aria-pressed="p === period"
          @click="period = p"
        >
          {{ t(`ups.periods.${p}`) }}
        </button>
      </div>
      <span
        v-if="onBattery"
        class="small text-secondary"
      ><span class="badge bg-warning me-1" />{{ t('ups.batteryPeriods') }}</span>
    </div>
    <div
      v-if="error"
      class="alert alert-danger"
      role="alert"
    >
      {{ error }}
    </div>
    <LoadingSkeleton
      v-if="query.isPending.value"
      variant="chart"
    />
    <div
      v-else-if="charts.length"
      class="row row-cards"
    >
      <div
        v-for="c in charts"
        :key="c.key"
        class="col-lg-6"
      >
        <div class="card">
          <div class="card-header">
            <h3 class="card-title">
              {{ t(`ups.chart.${c.key}`) }}
            </h3>
          </div>
          <div class="card-body p-2">
            <!-- A new key per reading: the library drops the formatters of options changed in place. -->
            <ApexChart
              :key="query.dataUpdatedAt.value"
              type="line"
              :height="isPhone ? 160 : 220"
              :options="c.options"
              :series="c.series"
            />
          </div>
        </div>
      </div>
    </div>
    <div
      v-else-if="!error"
      class="card"
    >
      <EmptyState
        :title="t('ups.noHistory')"
        :subtitle="t('ups.noHistoryHint')"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import EmptyState from '../../../components/EmptyState.vue'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import { useMediaQuery } from '../../../composables/useMediaQuery'
import { useQueryParam } from '../../../shared/lib/useQueryParam'
import { AsyncApexChart as ApexChart } from '../../../utils/apexChartTheme'
import { buildUPSCharts } from '../lib/upsCharts'
import { failure } from '../lib/ups'
import { useUPSHistory } from '../queries'

const PERIODS = ['1h', '6h', '24h', '7d', '30d'] as const
const HOURS = { '1h': 1, '6h': 6, '24h': 24, '7d': 168, '30d': 720 }

const props = defineProps<{ upsId: string }>()
const { t } = useI18n()
const isPhone = useMediaQuery('(max-width: 767.98px)')
const period = useQueryParam<(typeof PERIODS)[number]>('period', '24h', PERIODS)
const hours = computed(() => HOURS[period.value])
const query = useUPSHistory(() => props.upsId, hours)
const charts = computed(() => (query.data.value ? buildUPSCharts(query.data.value, hours.value, query.dataUpdatedAt.value) : []))
const onBattery = computed(() => query.data.value?.points.some((p) => p.on_battery) ?? false)
const error = computed(() => failure(query.error.value, 'ups.historyError'))
</script>
