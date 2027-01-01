<template>
  <div class="card">
    <div class="card-header">
      <div>
        <h3 class="card-title">
          {{ t('monitoring.sla.title') }}
        </h3>
        <div class="card-subtitle">
          {{ t('monitoring.sla.subtitle') }}
        </div>
      </div>
    </div>
    <div
      v-if="error"
      class="card-body"
    >
      <div class="alert alert-danger mb-0">
        {{ error }}
      </div>
    </div>
    <div
      v-else-if="loading && !report"
      class="card-body"
    >
      <LoadingSkeleton
        variant="table"
        :lines="3"
      />
    </div>
    <div
      v-else-if="!report?.probes.length"
      class="card-body text-secondary"
    >
      {{ t('monitoring.sla.empty') }}
    </div>
    <div
      v-else
      class="table-responsive"
    >
      <PhoneListHeader :label="t('monitoring.serviceCount', { count: report.probes.length }, report.probes.length)">
        <SortSelect
          v-model:sort-key="sortKey"
          v-model:direction="sortDir"
          class="btn-sm"
          :options="sortOptions"
        />
      </PhoneListHeader>
      <table
        class="table table-vcenter table-striped card-table table-mobile-md"
        role="table"
      >
        <thead>
          <tr>
            <th>
              <SortableHeader
                :label="t('monitoring.sla.colService')"
                :active="sortKey === 'name'"
                :direction="sortDir"
                @toggle="toggleSort('name')"
              />
            </th>
            <th class="text-end">
              <SortableHeader
                :label="t('monitoring.sla.colTarget')"
                :active="sortKey === 'slo_target'"
                :direction="sortDir"
                @toggle="toggleSort('slo_target')"
              />
            </th>
            <th
              v-for="days in report.window_days"
              :key="days"
              class="text-end"
            >
              <SortableHeader
                :label="t('monitoring.sla.colWindow', { days })"
                :active="sortKey === `window:${days}`"
                :direction="sortDir"
                @toggle="toggleSort(`window:${days}`)"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('monitoring.sla.colBudget')"
                :active="sortKey === 'budget'"
                :direction="sortDir"
                @toggle="toggleSort('budget')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('monitoring.sla.colCoverage')"
                :active="sortKey === 'data_since'"
                :direction="sortDir"
                @toggle="toggleSort('data_since')"
              />
            </th>
          </tr>
        </thead>
        <tbody role="rowgroup">
          <tr
            v-for="probe in sortedProbes"
            :key="probe.probe_id"
            class="flex-row"
            :data-probe="probe.probe_id"
            role="row"
          >
            <td
              class="flex-fill overflow-hidden"
              role="cell"
            >
              <router-link :to="probe.npm_proxy_host_id ? monitoringHostLink(probe.npm_proxy_host_id, probe.npm_domain) : `/monitoring/probes/${probe.probe_id}`">
                {{ probe.name }}
              </router-link>
              <span
                v-if="!probe.enabled"
                class="badge bg-secondary-lt text-secondary ms-2"
              >{{ t('monitoring.pausedLabel') }}</span>
              <div class="d-md-none small text-secondary">
                {{ t('monitoring.sla.colTarget') }} {{ formatPercent(probe.slo_target, 3) }} %
              </div>
              <div class="d-md-none d-flex flex-wrap column-gap-3 small">
                <span
                  v-for="w in probe.windows"
                  :key="w.days"
                >
                  <span class="text-secondary me-1">{{ t('monitoring.sla.colWindow', { days: w.days }) }}</span>
                  <span
                    v-if="w.uptime_percent != null"
                    class="badge"
                    :class="slaStatusClass(w.status)"
                  >{{ formatPercent(w.uptime_percent, 3) }} %</span>
                  <span
                    v-else
                    class="text-secondary"
                  >{{ t('monitoring.sla.noData') }}</span>
                  <span
                    v-if="w.uptime_percent != null && w.covered_days < w.days"
                    class="text-secondary ms-1"
                  >({{ t('monitoring.sla.coverage', { covered: w.covered_days, days: w.days }) }})</span>
                </span>
              </div>
              <MonitoringSlaBudget
                v-if="budgetWindow(probe)?.budget_remaining_percent != null"
                class="d-md-none mt-1"
                :window="budgetWindow(probe)!"
              />
            </td>
            <td
              class="text-md-end text-nowrap d-none d-md-table-cell"
              role="cell"
              :data-label="t('monitoring.sla.colTarget')"
            >
              {{ formatPercent(probe.slo_target, 3) }} %
            </td>
            <td
              v-for="w in probe.windows"
              :key="w.days"
              class="text-md-end text-nowrap d-none d-md-table-cell"
              role="cell"
              :data-label="t('monitoring.sla.colWindow', { days: w.days })"
            >
              <span
                v-if="w.uptime_percent != null"
                class="badge"
                :class="slaStatusClass(w.status)"
                :title="t(`monitoring.sla.${slaStatusKey(w.status)}`)"
              >{{ formatPercent(w.uptime_percent, 3) }} %</span>
              <span
                v-else
                class="text-secondary"
              >{{ t('monitoring.sla.noData') }}</span>
              <div
                v-if="w.uptime_percent != null && w.covered_days < w.days"
                class="small text-secondary"
                :title="t('monitoring.sla.coverageTitle', { covered: w.covered_days, days: w.days })"
              >
                {{ t('monitoring.sla.coverage', { covered: w.covered_days, days: w.days }) }}
              </div>
            </td>
            <td
              class="col-md-2 d-none d-md-table-cell"
              role="cell"
            >
              <MonitoringSlaBudget
                v-if="budgetWindow(probe)?.budget_remaining_percent != null"
                :window="budgetWindow(probe)!"
              />
              <span
                v-else
                class="text-secondary"
              >{{ t('monitoring.sla.noData') }}</span>
            </td>
            <td
              class="text-nowrap small text-secondary d-none d-md-table-cell"
              role="cell"
            >
              {{ probe.data_since ? t('monitoring.sla.dataSince', { date: formatDay(probe.data_since) }) : t('monitoring.sla.noDataYet') }}
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div class="card-footer small text-secondary">
      {{ t('monitoring.sla.retentionNote') }}
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import api, { getApiErrorMessage } from '../../api'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import SortableHeader from '../common/SortableHeader.vue'
import SortSelect from '../../shared/ui/SortSelect.vue'
import PhoneListHeader from '../../shared/ui/PhoneListHeader.vue'
import MonitoringSlaBudget from './MonitoringSlaBudget.vue'
import type { ProbeSLA, SLAReport, SLAWindow } from '../../types/uptime'
import { formatPercent, slaStatusClass, slaStatusKey } from '../../utils/sla'
import { compareValues } from '../../utils/sort'
import { localeTag } from '../../i18n'
import { monitoringHostLink } from '../../utils/monitoringRows'

const { t } = useI18n()

const report = ref<SLAReport | null>(null)
const loading = ref(false)
const error = ref('')
const sortKey = ref<string>('name')
const sortDir = ref<'asc' | 'desc'>('asc')

const sortOptions = computed(() => [
  { key: 'name', label: t('monitoring.sla.colService') },
  { key: 'slo_target', label: t('monitoring.sla.colTarget') },
  ...(report.value?.window_days ?? []).map((days) => ({ key: `window:${days}`, label: t('monitoring.sla.colWindow', { days }) })),
  { key: 'budget', label: t('monitoring.sla.colBudget') },
])

function toggleSort(key: string): void {
  if (sortKey.value === key) {
    sortDir.value = sortDir.value === 'asc' ? 'desc' : 'asc'
  } else {
    sortKey.value = key
    sortDir.value = 'asc'
  }
}

const sortedProbes = computed<ProbeSLA[]>(() => {
  const probes = report.value?.probes || []
  const key = sortKey.value
  const dir = sortDir.value
  return [...probes].sort((a, b) => {
    if (key.startsWith('window:')) {
      const days = Number(key.slice(7))
      const aw = a.windows.find((w) => w.days === days)?.uptime_percent ?? null
      const bw = b.windows.find((w) => w.days === days)?.uptime_percent ?? null
      return compareValues(aw, bw, dir)
    }
    if (key === 'budget') {
      return compareValues(
        budgetWindow(a)?.budget_remaining_percent ?? null,
        budgetWindow(b)?.budget_remaining_percent ?? null,
        dir
      )
    }
    if (key === 'slo_target') {
      return compareValues(a.slo_target, b.slo_target, dir)
    }
    if (key === 'data_since') {
      return compareValues(a.data_since || null, b.data_since || null, dir)
    }
    return compareValues(a.name, b.name, dir)
  })
})

/** The error budget column reads the 30-day window, the usual SLA period. */
const BUDGET_WINDOW_DAYS = 30

function budgetWindow(probe: ProbeSLA): SLAWindow | undefined {
  return probe.windows.find((w) => w.days === BUDGET_WINDOW_DAYS)
}

/** data_since is a UTC day: format it as such, not shifted to local time. */
function formatDay(iso: string): string {
  return new Intl.DateTimeFormat(localeTag(), { dateStyle: 'medium', timeZone: 'UTC' }).format(new Date(iso))
}

async function load(): Promise<void> {
  loading.value = true
  try {
    const { data } = await api.getUptimeSLA()
    report.value = data
    error.value = ''
  } catch (e: unknown) {
    error.value = getApiErrorMessage(e, t('monitoring.sla.loadError'))
  } finally {
    loading.value = false
  }
}

onMounted(() => { void load() })

defineExpose({ reload: load })
</script>
