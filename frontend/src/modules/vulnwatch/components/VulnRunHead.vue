<template>
  <div>
    <div
      v-if="staleDays"
      class="alert alert-warning mb-3"
      role="alert"
      data-test="stale-run"
    >
      {{ t('vulnwatch.staleRun', staleDays) }}
    </div>
    <div class="card mb-3">
      <div class="card-body">
        <p
          class="h3 mb-1 text-break"
          data-test="verdict"
        >
          {{ run.verdict }}
        </p>
        <div class="text-secondary small">
          {{ t('vulnwatch.runOf', { date: runDay }) }}
        </div>
        <VulnNotVerified :entries="run.not_verified" />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { VulnRun } from '../../../types/generated'
import { runDayLabel } from '../lib/vulnwatch'
import VulnNotVerified from './VulnNotVerified.vue'

const props = defineProps<{
  run: VulnRun
  /** Age of the pass when it is too old, otherwise 0. */
  staleDays: number
}>()

const { t } = useI18n()
const runDay = computed(() => runDayLabel(props.run.run_date))
</script>
