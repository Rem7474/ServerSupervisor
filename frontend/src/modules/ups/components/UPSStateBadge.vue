<template>
  <span
    class="badge d-inline-flex align-items-center gap-1"
    :class="meta.badge"
    data-test="ups-state"
  >
    <component
      :is="meta.icon"
      :size="14"
    />
    {{ t(`ups.state.${asUPSState(state)}`) }}
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { asUPSState, upsStateMeta } from '../lib/ups'

const props = defineProps<{ state: string }>()
const { t } = useI18n()
const meta = computed(() => upsStateMeta(props.state))
</script>
