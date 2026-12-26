<template>
  <InventoryTargetPanel :target-id="hostId" />
</template>

<script setup lang="ts">
import InventoryTargetPanel from './InventoryTargetPanel.vue'

defineProps<{ hostId: string }>()
</script>
