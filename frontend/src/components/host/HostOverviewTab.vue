<template>
  <!-- Compact vital-metrics strip -->
  <div
    v-if="effectiveMetrics || primaryDiskPct != null"
    class="card card-sm mb-3"
    :class="{ 'opacity-50': offline }"
  >
    <div class="card-body py-2">
      <div class="row g-3 align-items-center">
        <div class="col-6 col-md-3">
          <div class="d-flex justify-content-between align-items-baseline mb-1">
            <span class="subheader mb-0">CPU</span>
            <span
              class="fw-semibold"
              :class="getMetricColorClass(cpuPct, 'text')"
            >
              {{ cpuPct != null ? `${cpuPct.toFixed(1)}%` : '—' }}
            </span>
          </div>
          <div class="progress progress-sm">
            <div
              class="progress-bar"
              :class="getMetricColorClass(cpuPct, 'bg')"
              :style="{ width: `${Math.min(Math.max(cpuPct ?? 0, 0), 100)}%` }"
            />
          </div>
        </div>
        <div class="col-6 col-md-3">
          <div class="d-flex justify-content-between align-items-baseline mb-1">
            <span class="subheader mb-0">RAM</span>
            <span
              class="fw-semibold"
              :class="getMetricColorClass(ramPct, 'text')"
            >
              {{ ramPct != null ? `${ramPct.toFixed(1)}%` : '—' }}
            </span>
          </div>
          <div class="progress progress-sm">
            <div
              class="progress-bar"
              :class="getMetricColorClass(ramPct, 'bg')"
              :style="{ width: `${Math.min(Math.max(ramPct ?? 0, 0), 100)}%` }"
            />
          </div>
        </div>
        <div class="col-6 col-md-3">
          <div class="d-flex justify-content-between align-items-baseline mb-1">
            <span class="subheader mb-0">{{ t('host.diskLabel') }}</span>
            <span
              class="fw-semibold"
              :class="getMetricColorClass(primaryDiskPct, 'text')"
            >
              {{ primaryDiskPct != null ? `${primaryDiskPct.toFixed(1)}%` : '—' }}
            </span>
          </div>
          <div class="progress progress-sm">
            <div
              class="progress-bar"
              :class="getMetricColorClass(primaryDiskPct, 'bg')"
              :style="{ width: `${Math.min(Math.max(primaryDiskPct ?? 0, 0), 100)}%` }"
            />
          </div>
        </div>
        <div class="col-6 col-md-3">
          <div class="d-flex justify-content-between align-items-baseline">
            <span class="subheader mb-0">{{ t('common.uptime') }}</span>
            <a
              href="#"
              class="small text-decoration-none"
              @click.prevent="$emit('go-tab', 'metrics')"
            >{{ t('host.seeLabel') }}</a>
          </div>
          <div class="fw-semibold text-primary">
            {{ !offline && effectiveMetrics?.uptime ? formatUptime(effectiveMetrics.uptime) : '—' }}
          </div>
        </div>
      </div>
    </div>
  </div>

  <!-- Operational KPIs -->
  <div class="row row-cards mb-3">
    <div
      v-if="showApt"
      class="col-6 col-lg-3"
    >
      <div class="card card-sm h-100">
        <div class="card-body">
          <div class="subheader">
            APT
          </div>
          <div
            class="h2 mb-0 mt-1"
            :class="(aptStatus?.security_updates || 0) > 0 ? 'text-danger' : (aptStatus?.pending_packages || 0) > 0 ? 'text-warning' : 'text-success'"
          >
            {{ aptStatus?.pending_packages || 0 }}
          </div>
          <div class="text-secondary small">
            {{ aptStatus?.security_updates || 0 }} {{ t('host.securityUpdatesSuffix') }}
            <span
              v-if="repositoryProblems(aptStatus).length"
              class="badge bg-warning-lt text-warning ms-1"
            >{{ t('apt.repositories.incomplete') }}</span>
            <a
              href="#"
              class="ms-1 text-decoration-none"
              :class="cardLink"
              @click.prevent="$emit('go-tab', 'apt')"
            >{{ t('host.seeLabel') }}</a>
          </div>
        </div>
      </div>
    </div>
    <div
      v-if="showDocker"
      class="col-6 col-lg-3"
    >
      <div class="card card-sm h-100">
        <div class="card-body">
          <div class="subheader">
            {{ t('host.dockerContainersLabel') }}
          </div>
          <div class="h2 mb-0 mt-1">
            {{ dockerRunningCount }} / {{ containersCount }}
          </div>
          <div class="text-secondary small">
            {{ t('host.runningLabel') }}
            <a
              href="#"
              class="ms-1 text-decoration-none"
              :class="cardLink"
              @click.prevent="$emit('go-tab', 'docker')"
            >{{ t('host.seeLabel') }}</a>
          </div>
        </div>
      </div>
    </div>
    <div class="col-6 col-lg-3">
      <div class="card card-sm h-100">
        <div class="card-body">
          <div class="subheader">
            {{ t('host.scheduledTasksTabLabel') }}
          </div>
          <div class="h2 mb-0 mt-1">
            {{ tasksCount }}
          </div>
          <div class="text-secondary small">
            <a
              href="#"
              class="text-decoration-none"
              :class="cardLink"
              @click.prevent="$emit('go-tab', 'planifiees')"
            >{{ t('host.seeLabel') }}</a>
          </div>
        </div>
      </div>
    </div>
    <div class="col-6 col-lg-3">
      <div class="card card-sm h-100">
        <div class="card-body">
          <div class="subheader">
            {{ t('host.recentCommandsLabel') }}
          </div>
          <div class="h2 mb-0 mt-1">
            {{ commandsCount }}
          </div>
          <div class="text-secondary small">
            <a
              href="#"
              class="text-decoration-none"
              :class="cardLink"
              @click.prevent="$emit('go-commands')"
            >{{ t('host.seeLabel') }}</a>
          </div>
        </div>
      </div>
    </div>
  </div>

  <!-- Active Alerts card -->
  <div class="card mb-3">
    <div class="card-header d-flex align-items-center justify-content-between">
      <h3 class="card-title mb-0">
        <IconAlertTriangle
          :size="24"
          class="icon me-1"
        />
        {{ t('host.activeAlertsTitle') }}
      </h3>
      <router-link
        to="/alerts?tab=incidents"
        class="btn btn-sm flex-shrink-0"
      >
        {{ t('host.allAlertsLabel') }}
      </router-link>
    </div>
    <div
      v-if="incidentsLoading && !incidents.length"
      class="card-body"
    >
      <LoadingSkeleton variant="list" />
    </div>
    <div
      v-else-if="!incidents.length"
      class="card-body"
    >
      <EmptyState :title="t('host.noActiveAlerts')" />
    </div>
    <div
      v-else
      class="list-group list-group-flush"
    >
      <router-link
        v-for="item in incidents"
        :key="item.id"
        :to="alertsLink"
        class="list-group-item list-group-item-action d-flex align-items-center gap-2"
      >
        <span
          class="badge"
          :class="item.severity === 'crit' ? 'bg-danger-lt text-danger' : 'bg-warning-lt text-warning'"
        >{{ item.severity }}</span>
        <span class="flex-grow-1">{{ item.rule_name || item.metric }}</span>
        <RelativeTime :date="item.triggered_at || ''" />
      </router-link>
    </div>
  </div>
</template>

<script setup lang="ts">
import { repositoryProblems } from '../../utils/aptRepositories'
import { computed } from 'vue'
import { IconAlertTriangle } from '@tabler/icons-vue'
import { useI18n } from 'vue-i18n'
import { useMediaQuery } from '../../composables/useMediaQuery'
import RelativeTime from '../RelativeTime.vue'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import EmptyState from '../EmptyState.vue'
import { getMetricColorClass } from '../../utils/metricColor'
import { formatUptime } from '../../utils/formatters'
import type { DiskMetric } from '../../composables/useDiskMetrics'
import type { HostRecord } from '../../types/hostDetail'

const props = withDefaults(defineProps<{
  aptStatus: HostRecord | null
  dockerRunningCount: number
  containersCount: number
  tasksCount: number
  commandsCount: number
  incidents: HostRecord[]
  incidentsLoading: boolean
  alertsLink: { path: string; query: Record<string, string> }
  effectiveMetrics?: HostRecord | null
  diskMetrics?: DiskMetric[] | null
  // The host does not answer: the figures are the last known ones.
  offline?: boolean
  showApt?: boolean
  showDocker?: boolean
}>(), {
  effectiveMetrics: null,
  diskMetrics: null,
  offline: false,
  showApt: true,
  showDocker: true,
})

defineEmits<{
  'go-tab': [tab: string]
  'go-commands': []
}>()

const { t } = useI18n()

// Under 992 px the whole card opens its tab, not the small word alone.
const isCompact = useMediaQuery('(max-width: 991.98px)')
const cardLink = computed(() => ({ 'stretched-link': isCompact.value }))

const cpuPct = computed<number | null>(() => {
  const val = props.effectiveMetrics?.cpu_usage_percent
  return typeof val === 'number' && Number.isFinite(val) ? val : null
})

const ramPct = computed<number | null>(() => {
  const val = props.effectiveMetrics?.memory_percent
  return typeof val === 'number' && Number.isFinite(val) ? val : null
})

const primaryDiskPct = computed<number | null>(() => {
  const list = props.diskMetrics
  if (!list || list.length === 0) return null
  const root = list.find((d) => d.mount_point === '/')
  if (root && typeof root.used_percent === 'number' && Number.isFinite(root.used_percent)) {
    return root.used_percent
  }
  const valid = list.filter((d) => typeof d.used_percent === 'number' && Number.isFinite(d.used_percent))
  if (!valid.length) return null
  return Math.max(...valid.map((d) => d.used_percent))
})
</script>

