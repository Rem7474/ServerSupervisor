<template>
  <div>
    <div class="page-header d-print-none mb-4">
      <h1 class="page-title">
        {{ t('logs.title') }}
      </h1>
      <div class="text-muted small mt-1">
        {{ t('logs.subtitle') }}
      </div>
    </div>
    <LogViewer :initial="initial" />
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import LogViewer from '../components/logs/LogViewer.vue'
import type { LogFilters } from '../composables/useLogs'

const { t } = useI18n()
const route = useRoute()
const one = (v: unknown): string => (typeof v === 'string' ? v : '')

// Deep links (incident window, IP, exposure finding) arrive as query params.
const initial: Partial<LogFilters> = {
  hostId: one(route.query.host_id),
  q: one(route.query.q),
  start: one(route.query.start),
  end: one(route.query.end),
}
</script>
