<template>
  <div class="row g-2 mb-3">
    <div
      v-for="p in PRIORITIES"
      :key="p"
      class="col-3"
    >
      <button
        type="button"
        class="card card-sm h-100 w-100 vuln-counter"
        :class="{ 'border-primary': selected === p }"
        :aria-pressed="selected === p"
        :data-test="`count-${p}`"
        @click="emit('toggle', p)"
      >
        <span class="card-body d-flex flex-column flex-sm-row align-items-center gap-1 gap-sm-3 w-100">
          <VulnPriorityBadge :priority="p" />
          <span class="h2 mb-0">{{ counts[KEYS[p]] }}</span>
        </span>
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import type { VulnCounts } from '../../../types/generated'
import { COUNT_KEYS as KEYS, PRIORITIES, type Priority } from '../lib/vulnwatch'
import VulnPriorityBadge from './VulnPriorityBadge.vue'

defineProps<{ counts: VulnCounts; selected: Priority | '' }>()
const emit = defineEmits<{ toggle: [priority: Priority] }>()
</script>

<style scoped>
.vuln-counter {
  color: inherit;
  text-align: left;
  cursor: pointer;
}

.vuln-counter:hover {
  background-color: rgba(var(--tblr-secondary-rgb), 0.12);
}

.vuln-counter:focus-visible {
  outline: 2px solid var(--tblr-primary);
}
</style>
