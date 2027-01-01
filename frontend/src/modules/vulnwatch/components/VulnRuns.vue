<template>
  <div class="card">
    <div
      v-if="error"
      class="alert alert-danger m-3"
      role="alert"
    >
      {{ error }}
    </div>
    <LoadingSkeleton
      v-if="loading"
      variant="list"
    />
    <EmptyState
      v-else-if="!runs.length && !error"
      :title="t('vulnwatch.noRun')"
      :subtitle="t('vulnwatch.noRunHint')"
    />
    <ul
      v-else
      class="list-group list-group-flush"
    >
      <li
        v-for="run in runs"
        :key="run.run_date"
        class="list-group-item"
        data-test="run"
      >
        <div class="d-flex flex-wrap align-items-center gap-2">
          <span class="text-secondary small me-auto">{{ runDayLabel(run.run_date) }}</span>
          <span class="d-flex gap-2">
            <span
              v-for="p in PRIORITIES"
              :key="p"
              class="badge"
              :class="run.counts[KEYS[p]] ? priorityClass(p) : NO_ITEM_CLASS"
            >{{ p }} : {{ run.counts[KEYS[p]] }}</span>
          </span>
        </div>
        <div class="fw-medium text-break mt-1">
          {{ run.verdict }}
        </div>
        <VulnNotVerified :entries="run.not_verified" />
      </li>
    </ul>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import EmptyState from '../../../components/EmptyState.vue'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import { useVulnRuns } from '../lib/useVulnRuns'
import { COUNT_KEYS as KEYS, NO_ITEM_CLASS, PRIORITIES, priorityClass, runDayLabel } from '../lib/vulnwatch'
import VulnNotVerified from './VulnNotVerified.vue'

const { t } = useI18n()
const { runs, error, loading } = useVulnRuns()
</script>
