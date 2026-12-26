<template>
  <div
    v-if="notices.length"
    class="d-flex flex-column gap-1 small"
  >
    <div
      v-for="n in notices"
      :key="n.key"
      :class="n.class"
      :data-test="`notice-${n.key}`"
    >
      {{ n.text }}
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { formatRelativeTime } from '../../../composables/useDateFormatter'
import type { UPS } from '../../../types/generated'
import { commReason } from '../lib/ups'

const props = defineProps<{ ups: UPS }>()
const { t } = useI18n()

/** What the state alone does not say. */
const notices = computed(() => {
  const u = props.ups
  const out: { key: string; class: string; text: string }[] = []
  const reason = commReason(u)
  if (reason) out.push({ key: 'comm', class: 'text-danger', text: reason })
  if (u.last_ok_at) out.push({ key: 'old', class: 'text-secondary', text: t('ups.valuesFrom', { when: formatRelativeTime(u.last_ok_at) }) })
  if (u.on_battery_since) {
    const when = formatRelativeTime(u.on_battery_since)
    // Out of contact, the power cut is the last thing known, not a fact.
    out.push({ key: 'battery', class: 'text-warning', text: t(u.state === 'unreachable' ? 'ups.wasOnBattery' : 'ups.onBatterySince', { when }) })
  }
  if (u.replace_battery_since) out.push({ key: 'replace', class: 'text-warning', text: t('ups.replaceBattery') })
  if (u.flags.includes('OVER')) out.push({ key: 'overload', class: 'text-danger', text: t('ups.event.overload') })
  if (u.alarm) out.push({ key: 'alarm', class: 'text-warning', text: t('ups.alarm', { text: u.alarm }) })
  return out
})
</script>
