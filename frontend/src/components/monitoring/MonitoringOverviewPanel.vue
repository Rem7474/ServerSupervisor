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
      v-if="loading && !pagedRows.length"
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
      v-else-if="!pagedRows.length"
      :title="hasActiveFilters ? t('monitoring.noResultsTitle') : t('monitoring.noProbesTitle')"
      :subtitle="hasActiveFilters ? t('monitoring.noResultsSubtitle') : t('monitoring.noProbesSubtitle')"
      :cta-label="!hasActiveFilters && can('monitoring.manage') ? t('monitoring.newTrackerButton') : ''"
      @cta="openCreateProbe"
    />

    <MonitoringRowsTable
      v-else
      :rows="pagedRows"
      :sort="rowSort"
      :probe-stats="probeStats"
      :probe-history="probeHistory"
      :checking-probe-id="checkingProbeId"
      :checking-cert-id="checkingCertId"
      :down-since="downSince"
      :is-admin="can('monitoring.manage')"
      :footer="rowFooter"
      :filtered-count="filteredCount"
      :probe-badge="probeBadge"
      :probe-status-label="probeStatusLabel"
      :uptime-badge-class="uptimeBadgeClass"
      :cert-label="certLabel"
      :cert-badge="certBadge"
      @toggle-sort="toggleRowSort"
      @select-page="setRowPage"
      @more="nextRowPage"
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

const { t } = useI18n()

const {
  loading,
  error,
  downCount,
  expiringCount,
  totalMonitored,
  filteredCount,
  search,
  typeFilter,
  statusFilter,
  rowSort,
  toggleRowSort,
  pagedRows,
  rowFooter,
  setRowPage,
  nextRowPage,
  checkingProbeId,
  checkingCertId,
  checkRowNow,
  probeStats,
  probeHistory,
  probeBadge,
  probeStatusLabel,
  uptimeBadgeClass,
  certLabel,
  certBadge,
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
  // A search would narrow the list below the figure that opens it.
  search.value = ''
  typeFilter.value = clear ? 'all' : type
  statusFilter.value = clear ? 'all' : 'issues'
}

const hasActiveFilters = computed(() =>
  Boolean(search.value.trim()) || typeFilter.value !== 'all' || statusFilter.value !== 'all')

// Only openCreateProbe is called from outside (MonitoringView's single
// "Nouveau suivi" button) — the cert-only entry point was removed when the
// two header buttons were merged into one (the modal's own toggle covers
// it), don't re-expose openCreateCert here without a real caller again.
defineExpose({ openCreateProbe })
</script>
