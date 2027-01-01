<template>
  <span
    class="badge"
    :class="none ? NO_ITEM_CLASS : priorityClass(priority)"
  >{{ priority }}</span>
</template>

<script setup lang="ts">
import { NO_ITEM_CLASS, priorityClass } from '../lib/vulnwatch'

defineProps<{
  priority: string
  /** Nothing has this priority: no alert colour. */
  none?: boolean
}>()
</script>
