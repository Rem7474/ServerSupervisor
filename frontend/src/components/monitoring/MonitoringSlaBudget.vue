<template>
  <div>
    <div
      class="d-flex justify-content-between gap-2 small flex-grow-1"
      :title="t('monitoring.sla.budgetTitle', { minutes: formatPercent(window.allowed_downtime_minutes, 1) })"
    >
      <span>{{ t('monitoring.sla.budgetLeft', { pct: formatPercent(window.budget_remaining_percent, 0) }) }}</span>
      <span
        class="badge"
        :class="slaStatusClass(window.status)"
      >{{ t(`monitoring.sla.${slaStatusKey(window.status)}`) }}</span>
    </div>
    <div
      class="progress progress-sm mt-1 w-100"
      role="progressbar"
      :aria-label="t('monitoring.sla.colBudget')"
      :aria-valuenow="Math.round(window.budget_remaining_percent ?? 0)"
      aria-valuemin="0"
      aria-valuemax="100"
    >
      <div
        class="progress-bar"
        :class="barClass"
        :style="{ width: `${window.budget_remaining_percent ?? 0}%` }"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { SLAWindow } from '../../types/uptime'
import { formatPercent, slaStatusClass, slaStatusKey } from '../../utils/sla'

const props = defineProps<{ window: SLAWindow }>()

const { t } = useI18n()

const barClass = computed(() => {
  if (props.window.status === 'breached') return 'bg-danger'
  if (props.window.status === 'at_risk') return 'bg-warning'
  return 'bg-success'
})
</script>
