<template>
  <div
    class="card h-100"
    :data-test="`ups-${ups.name}`"
  >
    <div
      class="card-status-top"
      :class="upsStateMeta(ups.state).status"
    />
    <div class="card-body d-flex flex-column gap-3">
      <div class="d-flex flex-wrap align-items-start gap-2">
        <div class="me-auto text-break">
          <h3 class="card-title mb-0">
            <router-link
              :to="`/ups/${ups.id}`"
              class="fw-medium text-decoration-none d-inline-block py-1 py-md-0"
            >
              {{ upsLabel(ups) }}
            </router-link>
          </h3>
          <div class="text-secondary small">
            {{ [ups.manufacturer, ups.model].filter(Boolean).join(' ') || (ups.description && ups.name) }}
          </div>
        </div>
        <UPSStateBadge :state="ups.state" />
      </div>
      <UPSNotices :ups="ups" />
      <div :class="{ 'opacity-50': !!ups.last_ok_at }">
        <template v-if="hasMeasures">
          <div class="row g-2">
            <div
              v-for="m in measures"
              :key="m.key"
              class="col-4"
            >
              <div class="text-secondary small">
                {{ t(`ups.short.${m.key}`) }}
              </div>
              <div
                class="fw-medium"
                :data-test="m.key"
              >
                {{ m.text }}
              </div>
            </div>
          </div>
          <div
            v-if="charge != null"
            class="progress progress-sm mt-2"
            role="progressbar"
            :aria-label="t('ups.metric.battery_charge')"
            :aria-valuenow="Math.round(charge)"
            aria-valuemin="0"
            aria-valuemax="100"
          >
            <div
              class="progress-bar"
              :class="chargeClass(charge)"
              :style="{ width: `${Math.min(100, Math.max(0, charge))}%` }"
            />
          </div>
        </template>
        <div
          v-else
          class="text-secondary small"
        >
          {{ t(ups.state === 'unreachable' ? 'ups.neverRead' : 'ups.noMeasures') }}
        </div>
      </div>
      <div
        v-if="ups.hosts.length"
        class="mt-auto small"
      >
        <span class="text-secondary">{{ t('ups.feeds') }}</span>
        <router-link
          v-for="h in ups.hosts"
          :key="h.id"
          :to="`/hosts/${h.id}`"
          class="text-decoration-none ms-2 d-inline-block py-1"
        >
          {{ h.name }}
        </router-link>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { UPS } from '../../../types/generated'
import { chargeClass, formatMeasure, upsLabel, upsStateMeta } from '../lib/ups'
import UPSNotices from './UPSNotices.vue'
import UPSStateBadge from './UPSStateBadge.vue'

const props = defineProps<{ ups: UPS }>()
const { t } = useI18n()
const charge = computed(() => props.ups.metrics.battery_charge)
const measures = computed(() => {
  const m = props.ups.metrics
  return [
    { key: 'charge', value: m.battery_charge, text: formatMeasure(m.battery_charge, 'percent') },
    { key: 'runtime', value: m.runtime_sec, text: formatMeasure(m.runtime_sec, 'duration') },
    { key: 'load', value: m.load_percent, text: formatMeasure(m.load_percent, 'percent') },
  ]
})
const hasMeasures = computed(() => measures.value.some((m) => m.value != null))
</script>
