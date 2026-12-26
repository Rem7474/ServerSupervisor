<template>
  <div class="container-xl">
    <EmptyState
      :icon="IconLock"
      :title="t('common.forbiddenTitle')"
      :subtitle="t('common.forbiddenSubtitle')"
      :cta-label="t('common.forbiddenBack')"
      cta-to="/"
    />
  </div>
</template>

<script setup lang="ts">
import { IconLock } from '@tabler/icons-vue'
import { useI18n } from 'vue-i18n'
import EmptyState from '../components/EmptyState.vue'

const { t } = useI18n()
</script>
