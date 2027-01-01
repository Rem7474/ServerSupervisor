<template>
  <div
    class="d-flex align-items-center justify-content-between flex-wrap gap-3"
    :class="compact ? 'mb-0' : 'mb-3'"
    data-test="refresh-bar"
  >
    <!-- On a phone: one button, its dot says whether the page refreshes by itself. -->
    <button
      v-if="isPhone"
      type="button"
      class="btn btn-sm"
      :aria-label="phoneLabel"
      :aria-pressed="modelValue"
      :title="toggleHint"
      @click="$emit('update:modelValue', !modelValue)"
    >
      <span
        class="status-dot me-2"
        :class="modelValue ? 'status-dot-animated bg-success' : 'bg-secondary'"
      />
      {{ modelValue ? (lastUpdatedAt ? formatTime(lastUpdatedAt) : 'Auto') : t('common.pageRefreshPausedLabel') }}
    </button>
    <div
      v-else
      class="d-flex align-items-center gap-2 flex-wrap"
    >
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
        :title="toggleHint"
        @click="$emit('update:modelValue', !modelValue)"
      >
        {{ stateLabel }}
      </button>
      <span class="text-secondary small">{{ t('common.pageRefreshLastUpdateLabel', { time: lastUpdatedLabel }) }}</span>
    </div>
    <slot />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useMediaQuery } from '../composables/useMediaQuery'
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

const isPhone = useMediaQuery('(max-width: 767.98px)')
const toggleHint = computed(() => (props.modelValue ? t('common.pageRefreshPauseTooltip') : t('common.pageRefreshResumeTooltip')))
const stateLabel = computed(() => (props.modelValue ? t('common.pageRefreshAutoLabel', { n: props.intervalSec }) : t('common.pageRefreshPausedLabel')))
const phoneLabel = computed(() => `${stateLabel.value}, ${t('common.pageRefreshLastUpdateLabel', { time: lastUpdatedLabel.value })}`)

const lastUpdatedLabel = computed(() => {
  if (!props.lastUpdatedAt) return t('common.never')
  return formatTime(props.lastUpdatedAt, true)
})
</script>
