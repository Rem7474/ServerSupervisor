<template>
  <div>
    <PageHeader
      class="mb-3 mb-md-4"
      :title="t('logs.title')"
      :subtitle="t('logs.subtitle')"
    />
    <LogViewer />
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import PageHeader from '../shared/ui/PageHeader.vue'
import LogViewer from '../components/logs/LogViewer.vue'

const { t } = useI18n()
</script>
