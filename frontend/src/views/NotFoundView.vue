<template>
  <div class="container-xl">
    <EmptyState
      :icon="IconMapOff"
      :title="t('common.notFoundTitle')"
      :subtitle="t('common.notFoundSubtitle')"
      :cta-label="t('common.forbiddenBack')"
      cta-to="/"
    />
  </div>
</template>

<script setup lang="ts">
import { IconMapOff } from '@tabler/icons-vue'
import { useI18n } from 'vue-i18n'
import EmptyState from '../components/EmptyState.vue'

const { t } = useI18n()
</script>
