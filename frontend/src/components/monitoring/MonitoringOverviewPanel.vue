<template>
  <div>
    <PageRefreshBar
      v-model="autoRefresh"
      :interval-sec="REFRESH_SEC"
      :last-updated-at="lastUpdatedAt"
    />

    <MonitoringKpiStrip
      :down-count="downCount"
      :expiring-count="expiringCount"
      :total-monitored="totalMonitored"
      :active="statusFilter === 'issues' ? typeFilter : null"
      @filter="applyKpiFilter"
    />

    <div
      v-if="error"
      class="alert alert-danger mb-3"
    >
      {{ error }}
    </div>

    <DataToolbar
      searchable
      :search="search"
      :search-placeholder="t('monitoring.searchHostPlaceholder')"
      :active-filters="[typeFilter, statusFilter].filter((value) => value !== 'all').length"
      @update:search="search = $event"
    >
      <template #phone>
        <SortSelect
          class="d-md-none btn-sm"
          icon-only
          :options="sortOptions"
          :sort-key="rowSort.col"
          :direction="rowSort.dir"
          @update:sort-key="toggleRowSort($event!)"
          @update:direction="toggleRowSort(rowSort.col)"
        />
      </template>
      <template #right>
        <div
          class="btn-group btn-group-sm"
          role="group"
          :aria-label="t('monitoring.filterTypeAriaLabel')"
        >
          <button
            type="button"
            class="btn"
            :class="typeFilter === 'all' ? 'btn-primary' : ''"
            @click="typeFilter = 'all'"
          >
            {{ t('monitoring.filterAll') }}
          </button>
          <button
            type="button"
            class="btn"
            :class="typeFilter === 'probe' ? 'btn-primary' : ''"
            @click="typeFilter = 'probe'"
          >
            {{ t('monitoring.filterProbes') }}
          </button>
          <button
            type="button"
            class="btn"
            :class="typeFilter === 'ssl' ? 'btn-primary' : ''"
            @click="typeFilter = 'ssl'"
          >
            {{ t('monitoring.filterSsl') }}
          </button>
        </div>
        <div
          class="btn-group btn-group-sm"
          role="group"
          :aria-label="t('monitoring.filterStatusAriaLabel')"
        >
          <button
            type="button"
            class="btn"
            :class="statusFilter === 'all' ? 'btn-primary' : ''"
            @click="statusFilter = 'all'"
          >
            {{ t('monitoring.filterAll') }}
          </button>
          <button
            type="button"
            class="btn"
            :class="statusFilter === 'issues' ? 'btn-primary' : ''"
            @click="statusFilter = 'issues'"
          >
            {{ t('monitoring.filterIssues') }}
          </button>
        </div>
      </template>
    </DataToolbar>

    <div
      v-if="loading && !visibleRows.length"
      class="row row-cards"
    >
      <div class="col-12">
        <LoadingSkeleton
          variant="table"
          :lines="5"
        />
      </div>
    </div>

    <EmptyState
      v-else-if="!visibleRows.length"
      :title="hasActiveFilters ? t('monitoring.noResultsTitle') : t('monitoring.noProbesTitle')"
      :subtitle="hasActiveFilters ? t('monitoring.noResultsSubtitle') : t('monitoring.noProbesSubtitle')"
      :cta-label="!hasActiveFilters && can('monitoring.manage') ? t('monitoring.newTrackerButton') : ''"
      @cta="openCreateProbe"
    />

    <MonitoringRowsTable
      v-else
      :rows="visibleRows"
      :sort="rowSort"
      :probe-stats="probeStats"
      :probe-history="probeHistory"
      :checking-probe-id="checkingProbeId"
      :checking-cert-id="checkingCertId"
      :down-since="downSince"
      :is-admin="can('monitoring.manage')"
      :page="rowPage"
      :total-pages="rowTotalPages"
      :page-size="PAGE_SIZE"
      :filtered-count="hasQuickFilters ? visibleRows.length : filteredCount"
      :probe-badge="probeBadge"
      :probe-status-label="probeStatusLabel"
      :uptime-badge-class="uptimeBadgeClass"
      :days-label="daysLabel"
      :days-badge="daysBadge"
      @toggle-sort="toggleRowSort"
      @select-page="setRowPage"
      @check="checkRowNow"
      @edit-probe="openEditProbe"
      @delete-probe="confirmDeleteProbe"
      @edit-cert="openEditCert"
      @delete-cert="confirmDeleteCert"
    />

    <MonitoringTrackerModal
      v-model:probe-form="probeForm"
      v-model:cert-form="certForm"
      :probe-modal-open="probeModalOpen"
      :cert-modal-open="certModalOpen"
      :saving-probe="savingProbe"
      :saving-cert="savingCert"
      :probe-form-error="probeFormError"
      :cert-form-error="certFormError"
      :is-probe-modal-open="() => probeModalOpen"
      :is-cert-modal-open="() => certModalOpen"
      :save-probe="saveProbe"
      :save-cert="saveCert"
      :close-probe-modal="closeProbeModal"
      :close-cert-modal="closeCertModal"
    />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import EmptyState from '../EmptyState.vue'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import PageRefreshBar from '../PageRefreshBar.vue'
import DataToolbar from '../common/DataToolbar.vue'
import SortSelect from '../../shared/ui/SortSelect.vue'
import MonitoringKpiStrip from './MonitoringKpiStrip.vue'
import MonitoringRowsTable from './MonitoringRowsTable.vue'
import MonitoringTrackerModal from './MonitoringTrackerModal.vue'
import { useMonitoringOverview } from '../../composables/useMonitoringOverview'
import { can } from '../../shared/auth'
import { useDownSince } from '../../modules/monitoring/public'
import { useQueryParam } from '../../shared/lib/useQueryParam'

const { t } = useI18n()

const {
  PAGE_SIZE,
  loading,
  error,
  downCount,
  expiringCount,
  totalMonitored,
  filteredCount,
  search,
  rowSort,
  toggleRowSort,
  pagedRows,
  rowPage,
  rowTotalPages,
  setRowPage,
  checkingProbeId,
  checkingCertId,
  checkRowNow,
  probeStats,
  probeHistory,
  probeBadge,
  probeStatusLabel,
  uptimeBadgeClass,
  daysLabel,
  daysBadge,
  autoRefresh,
  lastUpdatedAt,
  REFRESH_SEC,
  probeModalOpen,
  savingProbe,
  probeFormError,
  probeForm,
  openCreateProbe,
  openEditProbe,
  closeProbeModal,
  saveProbe,
  confirmDeleteProbe,
  certModalOpen,
  savingCert,
  certFormError,
  certForm,
  openEditCert,
  closeCertModal,
  saveCert,
  confirmDeleteCert,
} = useMonitoringOverview()

const typeFilter = useQueryParam<'all' | 'probe' | 'ssl'>('type', 'all', ['all', 'probe', 'ssl'])
const statusFilter = useQueryParam<'all' | 'issues'>('status', 'all', ['all', 'issues'])

const downSince = useDownSince()

const sortOptions = computed(() => [
  { key: 'name' as const, label: t('monitoring.nameTargetColumn') },
  { key: 'status' as const, label: t('monitoring.statusColumn') },
  { key: 'uptime' as const, label: t('monitoring.uptime24hColumn') },
  { key: 'ssl_days' as const, label: t('monitoring.sslColumn') },
  { key: 'last_checked' as const, label: t('monitoring.lastCheckedColumn') },
])

/** A figure of the strip filters the list to what it counts; the total, or the active one again, shows all. */
function applyKpiFilter(type: 'probe' | 'ssl' | null): void {
  const clear = !type || (statusFilter.value === 'issues' && typeFilter.value === type)
  typeFilter.value = clear ? 'all' : type
  statusFilter.value = clear ? 'all' : 'issues'
}

const hasQuickFilters = computed(() => typeFilter.value !== 'all' || statusFilter.value !== 'all')
const hasActiveFilters = computed(() => Boolean(search.value.trim()) || hasQuickFilters.value)

const visibleRows = computed(() => pagedRows.value.filter((row) => {
  if (typeFilter.value === 'probe' && !row.probe) return false
  if (typeFilter.value === 'ssl' && !row.cert) return false
  if (statusFilter.value === 'issues') {
    const probeIssue = Boolean(row.probe?.enabled && row.probe.last_status === 'down')
    const certIssue = Boolean(
      row.cert?.enabled && (
        Boolean(row.cert.last_error) ||
        (row.cert.days_remaining != null && row.cert.days_remaining < 30)
      ),
    )
    if (!probeIssue && !certIssue) return false
  }
  return true
}))

// Only openCreateProbe is called from outside (MonitoringView's single
// "Nouveau suivi" button) — the cert-only entry point was removed when the
// two header buttons were merged into one (the modal's own toggle covers
// it), don't re-expose openCreateCert here without a real caller again.
defineExpose({ openCreateProbe })
</script>
