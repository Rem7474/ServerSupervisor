<template>
  <span
    class="badge"
    :class="priorityClass(priority)"
  >{{ priority }}</span>
</template>

<script setup lang="ts">
import { priorityClass } from '../lib/vulnwatch'

defineProps<{ priority: string }>()
</script>
