<template>
  <div class="row row-cards">
    <div class="col-lg-8">
      <div class="card">
        <div
          class="card-status-top"
          :class="upsStateMeta(ups.state).status"
        />
        <div class="card-body">
          <div class="d-flex flex-wrap align-items-center gap-2 mb-2">
            <UPSStateBadge :state="ups.state" />
            <span
              v-for="f in ups.flags"
              :key="f"
              class="badge bg-secondary-lt text-secondary"
              :title="t('ups.rawFlag')"
            >{{ f }}</span>
          </div>
          <UPSNotices :ups="ups" />
          <div
            v-if="measures.length"
            class="row g-3 mt-1"
            :class="{ 'opacity-50': !!ups.last_ok_at }"
          >
            <div
              v-for="m in measures"
              :key="m.key"
              class="col-6 col-md-3"
              :data-test="`metric-${m.key}`"
            >
              <div class="text-secondary small">
                {{ t(`ups.metric.${m.key}`) }}
              </div>
              <div class="h2 mb-0">
                {{ m.text }}
              </div>
            </div>
          </div>
          <div
            v-else
            class="text-secondary mt-3"
          >
            {{ t(ups.state === 'unreachable' ? 'ups.neverRead' : 'ups.noMeasures') }}
          </div>
        </div>
      </div>
    </div>
    <div class="col-lg-4">
      <UPSHostsCard :ups="ups" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { UPS, UPSMetrics } from '../../../types/generated'
import { formatMeasure, upsStateMeta, type Unit } from '../lib/ups'
import UPSHostsCard from './UPSHostsCard.vue'
import UPSNotices from './UPSNotices.vue'
import UPSStateBadge from './UPSStateBadge.vue'

const METRICS: [keyof UPSMetrics, Unit][] = [
  ['battery_charge', 'percent'], ['runtime_sec', 'duration'], ['load_percent', 'percent'], ['input_voltage', 'volt'],
  ['output_voltage', 'volt'], ['battery_voltage', 'volt'], ['real_power', 'watt'], ['temperature', 'celsius'],
]

const props = defineProps<{ ups: UPS }>()
const { t } = useI18n()
/** Only what this UPS gives: an absent measure takes no room. */
const measures = computed(() => METRICS.flatMap(([key, unit]) => {
  const value = props.ups.metrics[key]
  return value == null ? [] : [{ key, text: formatMeasure(value, unit) }]
}))
</script>
