<template>
  <div>
    <div class="page-header d-print-none mb-4">
      <h1 class="page-title">
        {{ t('posture.title') }}
      </h1>
      <div class="text-muted small mt-1">
        {{ t('posture.subtitle') }}
      </div>
    </div>

    <LoadingSkeleton
      v-if="loading && !exposure && !firewall && !policy"
      variant="kpi"
    />
    <div
      v-else
      class="row row-cards"
    >
      <div class="col-md-6 col-xl-4">
        <div
          class="card h-100"
          data-test="card-exposure"
        >
          <div class="card-header">
            <h3 class="card-title">
              {{ t('posture.exposure') }}
            </h3>
            <div class="card-options">
              <router-link to="/security/exposure">
                {{ t('posture.details') }}
              </router-link>
            </div>
          </div>
          <div class="card-body">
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
          </div>
        </div>
      </div>

      <div class="col-md-6 col-xl-4">
        <div
          class="card h-100"
          data-test="card-firewall"
        >
          <div class="card-header">
            <h3 class="card-title">
              {{ t('posture.firewall') }}
            </h3>
            <div class="card-options">
              <router-link to="/security/firewall">
                {{ t('posture.details') }}
              </router-link>
            </div>
          </div>
          <div class="card-body">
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
          </div>
        </div>
      </div>

      <div class="col-md-6 col-xl-4">
        <div
          class="card h-100"
          data-test="card-policy"
        >
          <div class="card-header">
            <h3 class="card-title">
              {{ t('posture.policy') }}
            </h3>
            <div class="card-options">
              <router-link to="/security/policy">
                {{ t('posture.details') }}
              </router-link>
            </div>
          </div>
          <div class="card-body">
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
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import { useAutoRefresh } from '../composables/useAutoRefresh'
import { PVE_FIREWALL_SEVERITIES } from '../composables/usePveFirewall'
import { useSecurityPosture } from '../composables/useSecurityPosture'
import { EXPOSURE_SEVERITIES, severityBadgeClass } from '../utils/exposure'

const { t } = useI18n()
const { exposure, firewall, policy, loading, exposureTotal, load } = useSecurityPosture()
const firewallTotal = computed(() => (firewall.value ? Object.values(firewall.value.counts).reduce((a, b) => a + b, 0) : 0))

useAutoRefresh(load, { intervalSec: 60, enabled: ref(true) })
onMounted(() => void load())
</script>
