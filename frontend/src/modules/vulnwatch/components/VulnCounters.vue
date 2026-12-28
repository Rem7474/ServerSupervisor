<template>
  <div class="row g-2 mb-3">
    <div
      v-for="p in PRIORITIES"
      :key="p"
      class="col-3"
    >
      <div
        class="card card-sm h-100"
        :data-test="`count-${p}`"
      >
        <div class="card-body d-flex flex-column flex-sm-row align-items-center gap-1 gap-sm-3">
          <VulnPriorityBadge :priority="p" />
          <span class="h2 mb-0">{{ counts[KEYS[p]] }}</span>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import type { VulnCounts } from '../../../types/generated'
import { PRIORITIES, type Priority } from '../lib/vulnwatch'
import VulnPriorityBadge from './VulnPriorityBadge.vue'

const KEYS: Record<Priority, keyof VulnCounts> = { P0: 'p0', P1: 'p1', P2: 'p2', P3: 'p3' }

defineProps<{ counts: VulnCounts }>()
</script>
