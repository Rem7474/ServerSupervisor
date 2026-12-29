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
      <SortSelect
        v-model:sort-key="sortKey"
        v-model:direction="sortDir"
        class="d-md-none px-3 py-2 border-bottom"
        :options="sortOptions"
      />
      <table
        class="table table-vcenter table-striped card-table table-cards"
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
            :data-probe="probe.probe_id"
            role="row"
          >
            <td
              class="tc-title"
              role="cell"
            >
              <router-link :to="`/monitoring/probes/${probe.probe_id}`">
                {{ probe.name }}
              </router-link>
              <span
                v-if="!probe.enabled"
                class="badge bg-secondary-lt text-secondary ms-2"
              >{{ t('monitoring.sla.disabledBadge') }}</span>
            </td>
            <td
              class="text-end text-nowrap tc-status"
              role="cell"
              :data-label="t('monitoring.sla.colTarget')"
            >
              {{ formatPercent(probe.slo_target, 3) }} %
            </td>
            <td
              v-for="w in probe.windows"
              :key="w.days"
              class="text-end text-nowrap sla-window"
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
              style="min-width: 10rem"
              class="tc-full"
              role="cell"
            >
              <template v-if="budgetWindow(probe)?.budget_remaining_percent != null">
                <div
                  class="d-flex justify-content-between gap-2 small flex-grow-1"
                  :title="t('monitoring.sla.budgetTitle', { minutes: formatPercent(budgetWindow(probe)?.allowed_downtime_minutes, 1) })"
                >
                  <span>{{ t('monitoring.sla.budgetLeft', { pct: formatPercent(budgetWindow(probe)?.budget_remaining_percent, 0) }) }}</span>
                  <span
                    class="badge"
                    :class="slaStatusClass(budgetWindow(probe)?.status ?? '')"
                  >{{ t(`monitoring.sla.${slaStatusKey(budgetWindow(probe)?.status ?? '')}`) }}</span>
                </div>
                <div
                  class="progress progress-sm mt-1 w-100"
                  role="progressbar"
                  :aria-label="t('monitoring.sla.colBudget')"
                  :aria-valuenow="Math.round(budgetWindow(probe)?.budget_remaining_percent ?? 0)"
                  aria-valuemin="0"
                  aria-valuemax="100"
                >
                  <div
                    class="progress-bar"
                    :class="budgetBarClass(budgetWindow(probe)?.status ?? '')"
                    :style="{ width: `${budgetWindow(probe)?.budget_remaining_percent ?? 0}%` }"
                  />
                </div>
              </template>
              <span
                v-else
                class="text-secondary"
              >{{ t('monitoring.sla.noData') }}</span>
            </td>
            <td
              class="text-nowrap small text-secondary"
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
import type { ProbeSLA, SLAReport, SLAWindow } from '../../types/uptime'
import { formatPercent, slaStatusClass, slaStatusKey } from '../../utils/sla'
import { compareValues } from '../../utils/sort'
import { localeTag } from '../../i18n'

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

function budgetBarClass(status: string): string {
  if (status === 'breached') return 'bg-danger'
  if (status === 'at_risk') return 'bg-warning'
  return 'bg-success'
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

<style scoped>
/* The three windows share one line of the card. */
@media (max-width: 767.98px) {
  .table.table-cards > tbody > tr > td.sla-window {
    flex: 1 1 0;
    flex-direction: column;
    align-items: flex-start;
  }
}
</style>
