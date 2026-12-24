<template>
  <span
    class="badge d-inline-flex align-items-center gap-1"
    :class="meta.badgeClass"
  >
    <component
      :is="meta.icon"
      :size="14"
      aria-hidden="true"
    />
    {{ t(`inventory.status.${asInventoryStatus(status)}`) }}
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { asInventoryStatus, inventoryStatusMeta } from '../../utils/inventory'

const props = defineProps<{ status: string }>()
const { t } = useI18n()
const meta = computed(() => inventoryStatusMeta(props.status))
</script>
