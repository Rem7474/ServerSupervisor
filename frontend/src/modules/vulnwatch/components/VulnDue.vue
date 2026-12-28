<template>
  <span
    v-if="due"
    :class="{ 'text-danger fw-medium': due.late }"
  >{{ t(`vulnwatch.${due.late ? 'late' : 'due'}.${due.unit}`, { n: due.n }) }}</span>
  <span
    v-else
    class="text-secondary"
  >{{ t('vulnwatch.noDue') }}</span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { dueDelay } from '../lib/vulnwatch'

const props = defineProps<{ dueAt?: string; now: number }>()
const { t } = useI18n()
const due = computed(() => (props.dueAt ? dueDelay(props.dueAt, props.now) : null))
</script>
