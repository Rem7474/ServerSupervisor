<template>
  <span
    class="badge fw-normal"
    :class="CLASSES[port.scope]"
    :title="[t(`topology.scope.${port.scope}`), port.name, port.containers.join(', ')].filter(Boolean).join(' · ')"
  >{{ port.port }}/{{ port.protocol }}<span class="visually-hidden"> {{ t(`topology.scope.${port.scope}`) }}</span></span>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { TopologyPort } from '../lib/topology'

defineProps<{ port: TopologyPort }>()
const { t } = useI18n()
const CLASSES = {
  published: 'bg-primary-lt text-primary',
  declared: 'badge-outline text-primary',
  loopback: 'bg-secondary-lt text-secondary',
  internal: 'badge-outline text-secondary',
}
</script>
