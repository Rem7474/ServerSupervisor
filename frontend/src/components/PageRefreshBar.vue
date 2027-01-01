<template>
  <div
    class="d-flex align-items-center justify-content-between flex-wrap gap-3"
    :class="compact ? 'mb-0' : 'mb-3'"
    data-test="refresh-bar"
  >
    <div class="d-flex align-items-center gap-2 flex-wrap">
      <span
        class="status-dot"
        :class="modelValue ? 'status-dot-animated bg-success' : 'bg-secondary'"
      />
      <span
        v-if="label"
        class="fw-semibold"
      >{{ label }}</span>
      <button
        class="badge border-0 cursor-pointer"
        :class="modelValue ? 'bg-success-lt text-success' : 'bg-secondary-lt text-secondary'"
        type="button"
        :title="modelValue ? t('common.pageRefreshPauseTooltip') : t('common.pageRefreshResumeTooltip')"
        @click="$emit('update:modelValue', !modelValue)"
      >
        {{ modelValue ? t('common.pageRefreshAutoLabel', { n: intervalSec }) : t('common.pageRefreshPausedLabel') }}
      </button>
      <span class="text-secondary small">{{ t('common.pageRefreshLastUpdateLabel', { time: lastUpdatedLabel }) }}</span>
    </div>
    <slot />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { formatTime } from '../utils/formatters'

const { t } = useI18n()

const props = defineProps<{
  modelValue: boolean
  intervalSec: number
  lastUpdatedAt: Date | null
  label?: string
  compact?: boolean
}>()

defineEmits<{
  'update:modelValue': [value: boolean]
}>()

const lastUpdatedLabel = computed(() => {
  if (!props.lastUpdatedAt) return t('common.never')
  return formatTime(props.lastUpdatedAt, true)
})
</script>
