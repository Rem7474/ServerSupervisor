<template>
  <div
    v-if="total > 0"
    class="card"
    data-test="dashboard-exposure"
  >
    <div class="card-header">
      <h3 class="card-title">
        {{ t('exposure.dashboardTitle') }}
      </h3>
      <div class="card-options">
        <router-link to="/security/exposure">
          {{ t('exposure.viewAll') }}
        </router-link>
      </div>
    </div>
    <div class="card-body d-flex flex-wrap gap-3">
      <router-link
        v-for="sev in EXPOSURE_SEVERITIES.filter((s) => summary[s] > 0)"
        :key="sev"
        to="/security/exposure"
        class="text-decoration-none"
        :data-test="`dash-${sev}`"
      >
        <span
          class="badge fs-4"
          :class="severityBadgeClass(sev)"
        >{{ summary[sev] }}</span>
        <span class="ms-1 text-secondary">{{ t(`exposure.severity.${sev}`) }}</span>
      </router-link>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAutoRefresh } from '../../composables/useAutoRefresh'
import { useExposureSummary } from '../../composables/useExposureSummary'
import { EXPOSURE_SEVERITIES, severityBadgeClass } from '../../utils/exposure'

const { t } = useI18n()
const { summary, total, load } = useExposureSummary()

useAutoRefresh(load, { intervalSec: 60, enabled: ref(true) })
onMounted(() => void load())
</script>
