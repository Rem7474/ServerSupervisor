<template>
  <div>
    <PageHeader
      class="mb-3 mb-md-4"
      :title="t('posture.title')"
      :subtitle="t('posture.subtitle')"
    />

    <LoadingSkeleton
      v-if="loading && !exposure && !firewall && !policy && !threats"
      variant="kpi"
    />
    <div
      v-else
      :class="isPhone ? 'card' : 'row row-cards'"
    >
      <PostureCard
        :title="t('posture.exposure')"
        to="/security/exposure"
        data-test="card-exposure"
      >
        <div
          v-if="!exposure"
          class="text-muted"
          data-test="unavailable"
        >
          {{ t('posture.unavailable') }}
        </div>
        <div
          v-else-if="exposureTotal === 0"
          class="text-success"
        >
          {{ t('posture.allClear') }}
        </div>
        <div
          v-else
          class="d-flex flex-wrap gap-3"
        >
          <span
            v-for="sev in EXPOSURE_SEVERITIES.filter((s) => exposure![s] > 0)"
            :key="sev"
          >
            <span
              class="badge fs-4"
              :class="severityBadgeClass(sev)"
            >{{ exposure[sev] }}</span>
            <span class="ms-1 text-secondary">{{ t(`exposure.severity.${sev}`) }}</span>
          </span>
        </div>
      </PostureCard>

      <PostureCard
        :title="t('posture.firewall')"
        to="/security/firewall"
        data-test="card-firewall"
      >
        <div
          v-if="!firewall"
          class="text-muted"
          data-test="unavailable"
        >
          {{ t('posture.unavailable') }}
        </div>
        <template v-else>
          <div
            v-if="firewallTotal === 0"
            class="text-success"
          >
            {{ t('posture.allClear') }}
          </div>
          <div
            v-else
            class="d-flex flex-wrap gap-3"
          >
            <span
              v-for="sev in PVE_FIREWALL_SEVERITIES.filter((s) => firewall!.counts[s] > 0)"
              :key="sev"
            >
              <span
                class="badge fs-4"
                :class="severityBadgeClass(sev)"
              >{{ firewall.counts[sev] }}</span>
              <span class="ms-1 text-secondary">{{ t(`firewall.severity.${sev}`) }}</span>
            </span>
          </div>
          <div
            v-if="firewall.unreadable > 0"
            class="text-warning small mt-2"
            data-test="firewall-unreadable"
          >
            {{ t('posture.firewallUnreadable', { count: firewall.unreadable }, firewall.unreadable) }}
          </div>
        </template>
      </PostureCard>

      <PostureCard
        :title="t('posture.policy')"
        to="/security/policy"
        data-test="card-policy"
      >
        <div
          v-if="!policy"
          class="text-muted"
          data-test="unavailable"
        >
          {{ t('posture.unavailable') }}
        </div>
        <div
          v-else-if="!policy.configured"
          class="text-muted"
          data-test="policy-unconfigured"
        >
          {{ t('posture.policyUnconfigured') }}
        </div>
        <template v-else>
          <div>
            <span class="h1 me-2">{{ policy.open }}</span>
            <span class="text-secondary">{{ t('posture.policyOpen', { count: policy.open }, policy.open) }}</span>
          </div>
          <div
            v-if="policy.pendingFlows > 0"
            class="text-warning small mt-2"
            data-test="policy-pending"
          >
            {{ t('posture.policyPending', { count: policy.pendingFlows }, policy.pendingFlows) }}
          </div>
        </template>
      </PostureCard>

      <PostureCard
        v-if="can('weblogs.read')"
        :title="t('posture.threats')"
        to="/security/threats"
        data-test="card-threats"
      >
        <div
          v-if="!threats"
          class="text-muted"
          data-test="unavailable"
        >
          {{ t('posture.unavailable') }}
        </div>
        <div
          v-else-if="threats.pending === 0"
          class="text-success"
        >
          {{ t('posture.allClear') }}
        </div>
        <template v-else>
          <div>
            <span class="h1 me-2">{{ threats.pending }}</span>
            <span class="text-secondary">{{ t('posture.threatsPending', threats.pending) }}</span>
          </div>
          <ul class="list-unstyled small mb-0 mt-2">
            <li
              v-for="ip in threats.top"
              :key="ip.ip"
            >
              <router-link
                :to="{ path: '/security/threats', query: { ip: ip.ip } }"
                class="d-flex align-items-center gap-2 py-2 text-decoration-none"
              >
                <span class="font-monospace text-break">{{ ip.ip }}</span>
                <span
                  class="badge"
                  :class="severityBadgeClass(ip.level === 'CRITICAL' ? 'critical' : 'high')"
                >{{ ip.level }}</span>
              </router-link>
            </li>
          </ul>
        </template>
      </PostureCard>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import PageHeader from '../shared/ui/PageHeader.vue'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import PostureCard from '../components/security/PostureCard.vue'
import { useMediaQuery } from '../composables/useMediaQuery'
import { useAutoRefresh } from '../composables/useAutoRefresh'
import { PVE_FIREWALL_SEVERITIES } from '../composables/usePveFirewall'
import { useSecurityPosture } from '../composables/useSecurityPosture'
import { EXPOSURE_SEVERITIES, severityBadgeClass } from '../utils/exposure'
import { can } from '../shared/auth'

const { t } = useI18n()
const isPhone = useMediaQuery('(max-width: 767.98px)')
const { exposure, firewall, policy, threats, loading, exposureTotal, load } = useSecurityPosture()
const firewallTotal = computed(() => (firewall.value ? Object.values(firewall.value.counts).reduce((a, b) => a + b, 0) : 0))

useAutoRefresh(load, { intervalSec: 60, enabled: ref(true) })
onMounted(() => void load())
</script>
