<template>
  <span
    v-if="risk !== 'low'"
    class="badge"
    :class="risk === 'medium' ? 'bg-warning-lt text-warning' : 'bg-danger-lt text-danger'"
  >{{ t(risk === 'medium' ? 'ups.riskMedium' : 'ups.riskHigh') }}</span>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

defineProps<{ risk: string }>()
const { t } = useI18n()
</script>
