<!-- Header of a list whose table header is hidden (phone): what the list holds, its
     sorting (slot) and, on demand, the selection boxes. -->
<template>
  <div class="d-md-none d-flex align-items-center gap-2 px-3 py-2 border-bottom">
    <label
      v-if="selecting"
      class="form-check mb-0 me-auto"
    >
      <input
        class="form-check-input"
        type="checkbox"
        :checked="allSelected"
        @change="emit('toggle-all', ($event.target as HTMLInputElement).checked)"
      >
      {{ t('common.selectAll') }}
    </label>
    <span
      v-else
      class="text-secondary me-auto"
    >{{ label }}</span>
    <slot />
    <button
      v-if="selectable"
      type="button"
      class="btn btn-sm btn-ghost-secondary"
      data-test="phone-select"
      @click="toggle"
    >
      {{ selecting ? t('common.selectDone') : t('common.select') }}
    </button>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

defineProps<{
  label: string
  selectable?: boolean
  allSelected?: boolean
}>()
const selecting = defineModel<boolean>('selecting', { default: false })
const emit = defineEmits<{
  'toggle-all': [checked: boolean]
  /** The boxes go away: the selection must not outlive them. */
  clear: []
}>()

const { t } = useI18n()

function toggle(): void {
  if (selecting.value) emit('clear')
  selecting.value = !selecting.value
}
</script>
