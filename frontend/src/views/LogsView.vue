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
    <LogViewer />
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import LogViewer from '../components/logs/LogViewer.vue'

const { t } = useI18n()
</script>
