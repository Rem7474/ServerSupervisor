<template>
  <div
    class="card h-100"
    data-test="dashboard-posture"
  >
    <div class="card-header">
      <h3 class="card-title">
        {{ t('posture.title') }}
      </h3>
      <div class="card-options">
        <router-link to="/security">
          {{ t('posture.details') }}
        </router-link>
      </div>
    </div>
    <div class="list-group list-group-flush">
      <router-link
        v-for="row in rows"
        :key="row.key"
        :to="row.to"
        class="list-group-item list-group-item-action d-flex align-items-center gap-2"
        :data-test="`posture-${row.key}`"
      >
        <span class="flex-grow-1">{{ row.label }}</span>
        <span
          v-if="row.state === 'unavailable'"
          class="text-muted small"
        >{{ t('posture.unavailable') }}</span>
        <span
          v-else-if="row.state === 'clear'"
          class="text-success small"
        >{{ t('posture.allClear') }}</span>
        <span
          v-else
          class="badge"
          :class="row.badge"
        >{{ row.count }}</span>
      </router-link>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAutoRefresh } from '../../composables/useAutoRefresh'
import { useSecurityPosture } from '../../composables/useSecurityPosture'
import { severityBadgeClass } from '../../utils/exposure'
import { can } from '../../shared/auth'

const { t } = useI18n()
const { exposure, firewall, policy, threats, load } = useSecurityPosture()

interface Row {
  key: string
  to: string
  label: string
  state: 'unavailable' | 'clear' | 'open'
  count?: number
  badge?: string
}

/** The worst severity present decides the badge colour; critical > high > medium > low. */
function worst(counts: Record<string, number>, order: string[]): string {
  return order.find((s) => counts[s] > 0) ?? 'low'
}

const rows = computed<Row[]>(() => {
  const out: Row[] = []

  if (!exposure.value) out.push({ key: 'exposure', to: '/security/exposure', label: t('posture.exposure'), state: 'unavailable' })
  else {
    const e = exposure.value
    const count = e.critical + e.high + e.medium + e.low
    out.push(count === 0
      ? { key: 'exposure', to: '/security/exposure', label: t('posture.exposure'), state: 'clear' }
      : { key: 'exposure', to: '/security/exposure', label: t('posture.exposure'), state: 'open', count, badge: severityBadgeClass(worst({ ...e }, ['critical', 'high', 'medium', 'low'])) })
  }

  if (!firewall.value) out.push({ key: 'firewall', to: '/security/firewall', label: t('posture.firewall'), state: 'unavailable' })
  else {
    const c = firewall.value.counts
    const count = c.high + c.medium + c.low
    out.push(count === 0
      ? { key: 'firewall', to: '/security/firewall', label: t('posture.firewall'), state: 'clear' }
      : { key: 'firewall', to: '/security/firewall', label: t('posture.firewall'), state: 'open', count, badge: severityBadgeClass(worst({ ...c }, ['high', 'medium', 'low'])) })
  }

  if (!policy.value) out.push({ key: 'policy', to: '/security/policy', label: t('posture.policy'), state: 'unavailable' })
  else if (policy.value.open === 0) out.push({ key: 'policy', to: '/security/policy', label: t('posture.policy'), state: 'clear' })
  else out.push({ key: 'policy', to: '/security/policy', label: t('posture.policy'), state: 'open', count: policy.value.open, badge: severityBadgeClass('medium') })

  if (!can('weblogs.read')) return out
  if (!threats.value) out.push({ key: 'threats', to: '/security/threats', label: t('posture.threats'), state: 'unavailable' })
  else if (threats.value.pending === 0) out.push({ key: 'threats', to: '/security/threats', label: t('posture.threats'), state: 'clear' })
  else out.push({ key: 'threats', to: '/security/threats', label: t('posture.threats'), state: 'open', count: threats.value.pending, badge: severityBadgeClass(threats.value.critical ? 'critical' : 'high') })

  return out
})

useAutoRefresh(load, { intervalSec: 60, enabled: ref(true) })
onMounted(() => void load())
</script>
