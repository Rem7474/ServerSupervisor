<template>
  <button
    type="button"
    class="table-sort"
    :class="active ? (direction === 'asc' ? 'asc' : 'desc') : undefined"
    :aria-pressed="active"
    :aria-label="ariaLabel"
    @click="$emit('toggle')"
  >
    {{ label }}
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

const ariaLabel = computed(() => {
  if (!props.active) return props.label
  return `${props.label} (${props.direction === 'asc' ? 'ASC' : 'DESC'})`
})
</script>
