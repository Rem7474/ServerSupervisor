<template>
  <span
    class="d-inline-flex align-items-center gap-1 text-nowrap"
    :title="label"
  >
    <span
      class="status-dot flex-shrink-0"
      :class="COLORS[state]"
    />
    <span :class="{ 'visually-hidden': dotOnly }">{{ label }}</span>
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { machineState, type TopologyMachine } from '../lib/topology'

const props = defineProps<{ machine: TopologyMachine; dotOnly?: boolean }>()
const { t } = useI18n()
const COLORS = { ok: 'status-success', warning: 'status-warning', down: 'status-danger', unknown: 'status-secondary' }
const state = computed(() => machineState(props.machine))
const label = computed(() => t(`topology.state.${props.machine.kind}.${state.value}`))
</script>
