<template>
  <span
    v-if="status !== 'open'"
    class="badge"
    :class="CLASSES[status] ?? 'bg-secondary-lt text-secondary'"
  >{{ t(`vulnwatch.status.${status}`) }}</span>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

// "open" has no badge: it is what a line is unless said otherwise.
const CLASSES: Record<string, string> = {
  to_check: 'bg-warning-lt text-warning',
  fixed: 'bg-success-lt text-success',
}

defineProps<{ status: string }>()
const { t } = useI18n()
</script>
