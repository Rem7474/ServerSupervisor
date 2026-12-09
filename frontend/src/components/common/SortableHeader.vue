<template>
  <button
    type="button"
    class="btn btn-link btn-sm p-0 text-decoration-none ui-sortable-header"
    :class="{ 'is-active': active }"
    :aria-pressed="active"
    :aria-label="ariaLabel"
    @click="$emit('toggle')"
  >
    <span>{{ label }}</span>
    <span
      class="ui-sortable-indicator"
      :class="{ 'opacity-50': !active }"
      aria-hidden="true"
    >{{ indicator }}</span>
  </button>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps({
  label: { type: String, required: true },
  active: { type: Boolean, default: false },
  direction: { type: String, default: 'asc' },
})

defineEmits(['toggle'])

const indicator = computed(() => {
  if (!props.active) return '↕'
  return props.direction === 'asc' ? '↑' : '↓'
})

const ariaLabel = computed(() => {
  if (!props.active) return props.label
  return `${props.label} (${props.direction === 'asc' ? 'ASC' : 'DESC'})`
})
</script>

<style scoped>
.ui-sortable-header {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  border: 0;
  color: inherit;
  font-size: inherit;
  font-weight: inherit;
  text-transform: inherit;
  letter-spacing: inherit;
  line-height: inherit;
  vertical-align: baseline;
}

.ui-sortable-header:hover,
.ui-sortable-header.is-active {
  color: var(--tblr-primary);
}

.ui-sortable-indicator {
  font-size: 0.75rem;
  line-height: 1;
}
</style>
