<template>
  <router-link
    v-if="total"
    :to="machineWatchRoute(name)"
    class="d-inline-flex align-items-center gap-2 text-reset vuln-machine-badge"
    :aria-label="label"
    :title="label"
    data-test="vuln-badge"
  >
    <VulnPriorityBadge :priority="highest" />
    <span>{{ t('vulnwatch.machineBadge', total) }}</span>
  </router-link>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { COUNT_KEYS, machineWatchRoute, PRIORITIES } from '../lib/vulnwatch'
import { useTargets } from '../queries'
import VulnPriorityBadge from './VulnPriorityBadge.vue'

/** The active vulnerabilities of one machine of the inventory; nothing without any, or when they cannot be read. */
const props = defineProps<{ targetId: string; name: string }>()

const { t } = useI18n()
const { data } = useTargets()
const counts = computed(() => data.value?.find((x) => x.id === props.targetId)?.counts)
const total = computed(() => PRIORITIES.reduce((sum, p) => sum + (counts.value?.[COUNT_KEYS[p]] ?? 0), 0))
const highest = computed(() => PRIORITIES.find((p) => counts.value?.[COUNT_KEYS[p]]) ?? 'P3')
const label = computed(() => t('vulnwatch.machineBadgeLabel', { count: total.value, priority: highest.value }, total.value))
</script>

<style scoped>
.vuln-machine-badge {
  min-height: 2rem;
}
</style>
