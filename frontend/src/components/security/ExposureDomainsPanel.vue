<template>
  <div>
    <div
      v-if="error"
      class="alert alert-danger"
    >
      {{ error }}
    </div>

    <LoadingSkeleton
      v-if="loading && !exposure"
      variant="kpi"
    />

    <template v-else-if="exposure">
      <div class="row row-cards mb-3">
        <div class="col-6 col-sm-3">
          <div class="card card-sm">
            <div class="card-body">
              <div class="text-muted small">
                {{ t('security.ipAddressLabel') }}
              </div>
              <div class="h3 mb-0 font-monospace">
                {{ exposure.ip_address || '—' }}
              </div>
            </div>
          </div>
        </div>
        <div class="col-6 col-sm-3">
          <div class="card card-sm">
            <div class="card-body">
              <div class="text-muted small">
                {{ t('security.requestsPeriodLabel', { period: periodLabel }) }}
              </div>
              <div class="h3 mb-0">
                {{ formatNumber(exposure.total_requests) }}
              </div>
            </div>
          </div>
        </div>
        <div class="col-6 col-sm-3">
          <div class="card card-sm">
            <div class="card-body">
              <div class="text-muted small">
                {{ t('security.suspiciousShortLabel') }}
              </div>
              <div
                class="h3 mb-0"
                :class="exposure.total_suspicious_requests > 0 ? 'text-warning' : ''"
              >
                {{ formatNumber(exposure.total_suspicious_requests) }}
              </div>
            </div>
          </div>
        </div>
        <div class="col-6 col-sm-3">
          <div class="card card-sm">
            <div class="card-body">
              <div class="text-muted small">
                {{ t('security.blockedShortLabel') }}
              </div>
              <div
                class="h3 mb-0"
                :class="exposure.total_blocked_requests > 0 ? 'text-danger' : ''"
              >
                {{ formatNumber(exposure.total_blocked_requests) }}
              </div>
            </div>
          </div>
        </div>
      </div>

      <EmptyState
        v-if="exposure.domains.length === 0"
        :title="t('security.noNpmDomainsTitle', { subject: subjectLabel })"
      />

      <div
        v-else
        class="table-responsive"
      >
        <table class="table table-vcenter table-striped card-table">
          <thead>
            <tr>
              <th>
                <SortableHeader
                  :label="t('security.domainColumn')"
                  :active="sortKey === 'domain'"
                  :direction="sortDir"
                  @toggle="toggleSort('domain')"
                />
              </th>
              <th>
                <SortableHeader
                  :label="t('security.npmConnectionColumn')"
                  :active="sortKey === 'connection'"
                  :direction="sortDir"
                  @toggle="toggleSort('connection')"
                />
              </th>
              <th>
                <SortableHeader
                  :label="t('security.targetColumn')"
                  :active="sortKey === 'port'"
                  :direction="sortDir"
                  @toggle="toggleSort('port')"
                />
              </th>
              <th>{{ t('security.availabilityColumn') }}</th>
              <th class="text-end">
                <SortableHeader
                  :label="t('security.requestsColumn')"
                  :active="sortKey === 'requests'"
                  :direction="sortDir"
                  @toggle="toggleSort('requests')"
                />
              </th>
              <th class="text-end">
                <SortableHeader
                  :label="t('security.volumeColumn')"
                  :active="sortKey === 'volume'"
                  :direction="sortDir"
                  @toggle="toggleSort('volume')"
                />
              </th>
              <th class="text-end">
                <SortableHeader
                  :label="t('security.errors4xx5xxColumn')"
                  :active="sortKey === 'errors'"
                  :direction="sortDir"
                  @toggle="toggleSort('errors')"
                />
              </th>
              <th class="text-end">
                <SortableHeader
                  :label="t('security.suspiciousShortLabel')"
                  :active="sortKey === 'suspicious'"
                  :direction="sortDir"
                  @toggle="toggleSort('suspicious')"
                />
              </th>
              <th class="text-end">
                <SortableHeader
                  :label="t('security.blockedShortLabel')"
                  :active="sortKey === 'blocked'"
                  :direction="sortDir"
                  @toggle="toggleSort('blocked')"
                />
              </th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="row in sortedDomainRows"
              :key="`${row.d.proxy_host_id}:${row.d.domain_name}`"
            >
              <td>
                <button
                  type="button"
                  class="btn btn-link btn-sm p-0 font-monospace small fw-medium text-decoration-none"
                  :title="t('security.viewDomainDetailTooltip')"
                  @click="openDomain(row.d.domain_name)"
                >
                  {{ row.d.domain_name }}
                </button>
              </td>
              <td>{{ row.d.connection_name }}</td>
              <td>
                <span class="badge bg-secondary-lt text-secondary me-1">:{{ row.d.forward_port }}</span>
                <span
                  v-if="row.d.ssl_enabled"
                  class="badge bg-success-lt text-success me-1"
                >SSL</span>
                <span
                  v-if="!row.d.npm_enabled"
                  class="badge bg-danger-lt text-danger"
                >{{ t('security.disabledBadge') }}</span>
              </td>
              <td>
                <router-link
                  v-if="row.probe || row.cert"
                  :to="`/monitoring/host/${row.d.proxy_host_id}`"
                  class="d-inline-flex flex-column gap-1 text-decoration-none"
                  :title="t('security.viewMonitoringDetailTooltip')"
                >
                  <span class="d-flex align-items-center gap-1">
                    <span
                      v-if="row.probe"
                      :class="['badge', probeBadge(row.probe)]"
                    >{{ probeStatusLabel(row.probe) }}</span>
                    <span
                      v-if="row.cert"
                      :class="['badge', daysBadge(row.cert.days_remaining)]"
                    >SSL {{ daysLabel(row.cert.days_remaining) }}</span>
                  </span>
                  <div
                    v-if="row.probe && probeHistory[row.probe.id]?.length"
                    class="d-flex align-items-end gap-1"
                    style="height: 20px; min-width: 110px;"
                  >
                    <div
                      v-for="tick in probeHistory[row.probe.id]"
                      :key="tick.id"
                      class="flex-fill rounded-1"
                      :class="tick.success ? 'bg-success' : 'bg-danger'"
                      style="height: 100%; min-width: 2px;"
                      :title="`${formatDateTime(tick.checked_at)} — ${tick.success ? t('monitoring.tickOkLabel') : t('monitoring.tickKoLabel')}`"
                    />
                  </div>
                </router-link>
                <span
                  v-else
                  class="text-secondary small"
                >—</span>
              </td>
              <td class="text-end">
                {{ formatNumber(row.d.requests) }}
              </td>
              <td class="text-end">
                {{ formatBytes(row.d.bytes) }}
              </td>
              <td class="text-end text-muted">
                {{ formatNumber(row.d.errors_4xx) }} / {{ formatNumber(row.d.errors_5xx) }}
              </td>
              <td class="text-end">
                <span :class="row.d.suspicious_requests > 0 ? 'text-warning fw-medium' : 'text-muted'">
                  {{ formatNumber(row.d.suspicious_requests) }}
                </span>
              </td>
              <td class="text-end">
                <span :class="row.d.blocked_requests > 0 ? 'text-danger fw-medium' : 'text-muted'">
                  {{ formatNumber(row.d.blocked_requests) }}
                </span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>

    <DomainDetailsModal
      v-if="domainModal.show.value"
      :show="domainModal.show.value"
      :domain="domainModal.domain.value"
      :loading="domainModal.loading.value"
      :error="domainModal.error.value"
      :details="domainModal.details.value"
      :period="domainModal.period.value"
      :filters="domainModal.filters"
      :sort-key="domainModal.sortKey.value"
      :sort-dir="domainModal.sortDir.value"
      :page="domainModal.page.value"
      :total-pages="domainModal.totalPages.value"
      :has-active-filters="domainModal.hasActiveFilters.value"
      :block-state="domainModal.blockState"
      @close="domainModal.close"
      @update-filter="domainModal.setFilter($event.key, $event.value)"
      @clear-filters="domainModal.clearFilters"
      @toggle-sort="domainModal.toggleSort"
      @update:page="domainModal.setPage"
      @block-ip="domainModal.blockIP($event.ip, $event.hostId)"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent } from 'vue'
import { useI18n } from 'vue-i18n'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import EmptyState from '../EmptyState.vue'
import { useDomainDetails } from '../../composables/useDomainDetails'
import { useUptimeProbes } from '../../composables/useUptimeProbes'
import { useSslCertificates } from '../../composables/useSslCertificates'
import type { HostExposure, HostExposedDomain } from '../../types/host'
import type { UptimeProbe } from '../../types/uptime'
import type { SSLCertificate } from '../../types/ssl'
import SortableHeader from '../common/SortableHeader.vue'
import { useTableSort } from '../../composables/useTableSort'
import { formatBytes, formatDateTime, formatNumber } from '../../utils/formatters'

// Loaded on first open: the drawers are large and rarely needed.
const DomainDetailsModal = defineAsyncComponent(() => import('./DomainDetailsModal.vue'))

const props = defineProps<{
  exposure: HostExposure | null
  loading: boolean
  error?: string
  period: string
  periodLabel: string
  // "this host" / "this guest" — the only sentence left that still needs to
  // name the subject, now that its IP has its own KPI card instead of being
  // buried in prose (see HostExposureTab.vue and GuestExposureCard.vue, the
  // two callers of this shared panel).
  subjectLabel: string
}>()

const { t } = useI18n()
const domainModal = useDomainDetails()

function openDomain(domain: string): void {
  if (!domain) return
  domainModal.open(domain, { period: props.period })
}

// Each exposed domain is one NPM proxy host — if that same proxy host's
// monitoring toggle also created an uptime probe and/or SSL cert
// (npm_proxy_host_id, see useMonitoringOverview.ts for the identical merge
// key), surface its live status here instead of leaving the exposure tab
// blind to whether the domain it's reporting traffic for is actually up.
// Domains with no monitoring configured just show "—" — this never creates
// anything, only reads what already exists.
// withStats: false — this panel shows a status badge and a heartbeat bar, and
// never reads probeStats. Leaving it on made every mount fan out one extra
// request per probe in the whole fleet (~50 on a mid-size install) for a value
// nothing here renders.
const { probes, probeBadge, probeStatusLabel, probeHistory } = useUptimeProbes({ withStats: false })
const { certs, daysLabel, daysBadge } = useSslCertificates()

const probeByProxyHost = computed(() => {
  const map = new Map<string, UptimeProbe>()
  for (const p of probes.value) {
    if (p.npm_proxy_host_id) map.set(p.npm_proxy_host_id, p)
  }
  return map
})
const certByProxyHost = computed(() => {
  const map = new Map<string, SSLCertificate>()
  for (const c of certs.value) {
    if (c.npm_proxy_host_id) map.set(c.npm_proxy_host_id, c)
  }
  return map
})

interface DomainRow {
  d: HostExposedDomain
  probe?: UptimeProbe
  cert?: SSLCertificate
}

const domainRows = computed<DomainRow[]>(() =>
  (props.exposure?.domains ?? []).map((d) => ({
    d,
    probe: probeByProxyHost.value.get(d.proxy_host_id),
    cert: certByProxyHost.value.get(d.proxy_host_id),
  }))
)

const { sortKey, sortDir, toggleSort, sortedItems: sortedDomainRows } = useTableSort(
  () => domainRows.value,
  'requests',
  {
    domain: (r) => r.d.domain_name,
    connection: (r) => r.d.connection_name ?? '',
    port: (r) => r.d.forward_port ?? 0,
    requests: (r) => r.d.requests ?? 0,
    volume: (r) => r.d.bytes ?? 0,
    errors: (r) => (r.d.errors_4xx ?? 0) + (r.d.errors_5xx ?? 0),
    suspicious: (r) => r.d.suspicious_requests ?? 0,
    blocked: (r) => r.d.blocked_requests ?? 0,
  },
  'desc',
)
</script>
