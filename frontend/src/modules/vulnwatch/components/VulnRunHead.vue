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
        <details
          v-if="run.not_verified.length"
          class="mt-2"
          data-test="not-verified"
        >
          <summary class="not-verified-toggle">
            {{ t('vulnwatch.notVerified', run.not_verified.length) }}
          </summary>
          <ul class="mb-0 mt-1 ps-3">
            <li
              v-for="(entry, i) in run.not_verified"
              :key="i"
              class="text-break"
            >
              {{ entry }}
            </li>
          </ul>
        </details>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { localeTag } from '../../../i18n'
import type { VulnRun } from '../../../types/generated'
import dayjs from '../../../utils/dayjs'

const props = defineProps<{
  run: VulnRun
  /** Age of the pass when it is too old, otherwise 0. */
  staleDays: number
}>()

const { t } = useI18n()
const runDay = computed(() => dayjs(props.run.run_date).toDate()
  .toLocaleDateString(localeTag(), { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' }))
</script>

<style scoped>
.not-verified-toggle {
  cursor: pointer;
  min-height: 2rem;
  line-height: 2rem;
}
</style>
