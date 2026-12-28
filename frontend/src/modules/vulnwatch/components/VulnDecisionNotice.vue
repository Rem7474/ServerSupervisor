<template>
  <div
    v-if="decision && (decision.priority_raised || decision.review_due)"
    class="text-warning small text-break"
    data-test="decision-notice"
  >
    <div v-if="decision.priority_raised">
      {{ t('vulnwatch.priorityRaised', { priority: decision.priority }) }}
    </div>
    <div v-if="decision.review_due && decision.review_on">
      {{ t('vulnwatch.reviewDue', { date: formatDateLong(calendarDay(decision.review_on)) }) }}
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { VulnDecision } from '../../../types/generated'
import { formatDateLong } from '../../../utils/formatters'
import { calendarDay } from '../lib/vulnwatch'

defineProps<{ decision?: VulnDecision }>()
const { t } = useI18n()
</script>
