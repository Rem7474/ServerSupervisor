<template>
  <div class="row row-cards mb-3">
    <!-- 1. Hosts total (interactive online/offline filters) -->
    <div class="col-6 col-lg-3">
      <div class="card card-sm h-100">
        <div class="card-body">
          <div class="subheader">
            {{ t('dashboard.hostsLabel') }}
          </div>
          <div class="h1 mb-0">
            {{ hosts.length }}
          </div>
          <div class="d-flex flex-wrap align-items-center gap-2 small mt-1">
            <button
              type="button"
              class="btn btn-link btn-sm p-0 text-decoration-none kpi-filter-btn"
              :class="activeStatusFilter === 'online' ? 'text-success fw-semibold' : 'text-success'"
              :aria-pressed="activeStatusFilter === 'online'"
              @click="toggleStatusFilter('online')"
            >
              {{ t('dashboard.onlineCount', { count: onlineCount }) }}
            </button>
            <button
              v-if="offlineCount > 0"
              type="button"
              class="btn btn-link btn-sm p-0 text-decoration-none kpi-filter-btn"
              :class="activeStatusFilter === 'offline' ? 'text-danger fw-semibold' : 'text-danger'"
              :aria-pressed="activeStatusFilter === 'offline'"
              @click="toggleStatusFilter('offline')"
            >
              {{ t('dashboard.offlineCount', { count: offlineCount }) }}
            </button>
          </div>
        </div>
      </div>
    </div>

    <!-- 2. Updates (APT + Docker + CVEs) -->
    <div class="col-6 col-lg-3">
      <router-link
        to="/apt"
        class="card card-sm card-link h-100 text-reset text-decoration-none"
      >
        <div class="card-body">
          <div class="subheader">
            {{ t('dashboard.updatesLabel') }}
          </div>
          <div
            class="h1 mb-0"
            :class="outdatedVersions > 0 ? 'text-warning' : 'text-success'"
          >
            {{ outdatedVersions }}
          </div>
          <div class="text-secondary small mt-1">
            <span
              v-if="aptPending > 0"
              class="me-2"
            >{{ t('dashboard.aptPendingPackages', aptPending) }}</span>
            <span v-if="outdatedDockerImages > 0">{{ t('dashboard.outdatedDockerImages', outdatedDockerImages) }}</span>
            <span v-if="outdatedVersions === 0">{{ t('dashboard.allUpToDate') }}</span>
          </div>
          <div
            v-if="cveSummary && ((cveSummary.critical_count || 0) > 0 || (cveSummary.hosts_with_critical || 0) > 0 || (cveSummary.high_count || 0) > 0 || (cveSummary.hosts_with_high || 0) > 0)"
            class="small mt-1 text-secondary d-flex flex-wrap align-items-center gap-1"
          >
            <span
              v-if="(cveSummary.critical_count || 0) > 0 || (cveSummary.hosts_with_critical || 0) > 0"
              class="badge bg-danger-lt text-danger"
            >CRIT {{ cveSummary.critical_count || 0 }}</span>
            <span v-if="(cveSummary.hosts_with_critical || 0) > 0">{{ t('dashboard.hostCount', cveSummary.hosts_with_critical || 0) }}</span>
            <span v-if="(cveSummary.high_count || 0) > 0 || (cveSummary.hosts_with_high || 0) > 0">
              <span v-if="(cveSummary.critical_count || 0) > 0 || (cveSummary.hosts_with_critical || 0) > 0">·</span>
              <span class="badge bg-warning-lt text-warning">HIGH {{ cveSummary.high_count || 0 }}</span>
            </span>
          </div>
        </div>
      </router-link>
    </div>

    <!-- 3. Proxmox storage (when Proxmox configured) OR Fleet availability ratio -->
    <div
      v-if="hasProxmox"
      class="col-12 col-sm-6 col-lg-3"
    >
      <div class="card card-sm h-100">
        <div class="card-body">
          <div class="subheader">
            {{ t('dashboard.proxmoxStorageLabel') }}
          </div>
          <div
            class="h1 mb-0"
            :class="hasStorage ? getMetricColorClass(proxmoxStoragePct, 'text') : 'text-secondary'"
          >
            {{ hasStorage ? `${proxmoxStoragePct.toFixed(0)}%` : '—' }}
          </div>
          <div
            v-if="hasStorage"
            class="text-secondary small mt-1"
          >
            {{ formatBytes(proxmoxSummary?.storage_used ?? 0) }} / {{ formatBytes(proxmoxSummary?.storage_total ?? 0) }}
          </div>
        </div>
      </div>
    </div>
    <div
      v-else
      class="col-12 col-sm-6 col-lg-3"
    >
      <div class="card card-sm h-100">
        <div class="card-body">
          <div class="subheader">
            {{ t('dashboard.availabilityLabel') }}
          </div>
          <div
            class="h1 mb-0"
            :class="availabilityColorClass"
          >
            {{ hosts.length > 0 ? `${onlineRatioPct}%` : '—' }}
          </div>
          <div class="text-secondary small mt-1">
            <template v-if="hosts.length > 0">
              {{ onlineCount }} / {{ hosts.length }} {{ t('dashboard.onlineRatioSuffix') }}
            </template>
            <template v-else>
              {{ t('dashboard.noHostsShort') }}
            </template>
          </div>
        </div>
      </div>
    </div>

    <!-- 4. Active alerts / attention points (the list above says the same on a phone) -->
    <div class="col-6 col-lg-3 d-none d-sm-block">
      <div class="card card-sm h-100">
        <div class="card-body">
          <div class="subheader">
            {{ t('dashboard.alertsKpiLabel') }}
          </div>
          <div
            class="h1 mb-0"
            :class="attentionCount === 0 ? 'text-success' : hasCriticalAttention ? 'text-danger' : 'text-warning'"
          >
            {{ attentionCount }}
          </div>
          <div class="text-secondary small mt-1">
            <template v-if="attentionCount === 0">
              {{ t('dashboard.noAlertsShort') }}
            </template>
            <template v-else>
              {{ t('dashboard.attentionCount', attentionCount) }}
            </template>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import { formatBytes } from '../../utils/formatters'
import { getMetricColorClass } from '../../utils/metricColor'
import { useDashboardStore } from '../../stores/dashboard'

interface CVESummary {
  critical_count?: number
  hosts_with_critical?: number
  high_count?: number
  hosts_with_high?: number
}

const props = withDefaults(defineProps<{
  cveSummary?: CVESummary | null
  cveTimestampText?: string
  activeStatusFilter?: string
  attentionCount?: number
  hasCriticalAttention?: boolean
}>(), {
  cveSummary: null,
  cveTimestampText: '',
  activeStatusFilter: 'all',
  attentionCount: 0,
  hasCriticalAttention: false,
})

const emit = defineEmits<{
  'filter-status': [status: 'all' | 'online' | 'offline']
}>()

const { t } = useI18n()

const dashboardStore = useDashboardStore()
const {
  hosts,
  aptPending,
  proxmoxSummary,
  hasProxmox,
  onlineCount,
  offlineCount,
  outdatedDockerImages,
  outdatedVersions,
  proxmoxStoragePct,
} = storeToRefs(dashboardStore)

const onlineRatioPct = computed(() => {
  if (!hosts.value.length) return 0
  return Math.round((onlineCount.value / hosts.value.length) * 100)
})

const hasStorage = computed(() => (proxmoxSummary.value?.storage_total ?? 0) > 0)

const availabilityColorClass = computed(() => {
  if (!hosts.value.length) return 'text-secondary'
  if (offlineCount.value === 0) return 'text-success'
  if (onlineRatioPct.value >= 50) return 'text-warning'
  return 'text-danger'
})

function toggleStatusFilter(status: 'online' | 'offline'): void {
  emit('filter-status', props.activeStatusFilter === status ? 'all' : status)
}
</script>

<style scoped>
.kpi-filter-btn {
  font-size: inherit;
  line-height: inherit;
}

.kpi-filter-btn:hover {
  text-decoration: underline !important;
}
</style>
