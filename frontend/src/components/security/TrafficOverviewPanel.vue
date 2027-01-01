<template>
  <div>
    <div v-if="showInitialLoading">
      <LoadingSkeleton
        variant="card"
        :lines="2"
        class="mb-4"
      />

      <LoadingSkeleton
        variant="kpi"
        :lines="4"
      />

      <div class="row row-cards mb-4">
        <div class="col-xl-7">
          <LoadingSkeleton variant="chart" />
        </div>
        <div class="col-xl-5">
          <LoadingSkeleton variant="donut" />
        </div>
      </div>

      <div class="row row-cards mb-4">
        <div class="col-xl-7">
          <LoadingSkeleton
            variant="table"
            :lines="7"
          />
        </div>
        <div class="col-xl-5">
          <LoadingSkeleton
            variant="table"
            :lines="7"
          />
        </div>
      </div>

      <div class="row row-cards mb-4">
        <div class="col-xl-8">
          <LoadingSkeleton
            variant="card"
            :lines="4"
          />
        </div>
        <div class="col-xl-4">
          <LoadingSkeleton
            variant="table"
            :lines="8"
          />
        </div>
      </div>

      <div class="row row-cards mb-4">
        <div class="col-xl-6">
          <LoadingSkeleton
            variant="card"
            :lines="4"
          />
        </div>
        <div class="col-xl-6">
          <LoadingSkeleton
            variant="table"
            :lines="8"
          />
        </div>
      </div>

      <LoadingSkeleton
        variant="table"
        :lines="8"
      />
    </div>

    <div v-else>
      <PageRefreshBar
        v-model="autoRefresh"
        :label="t('security.trafficPageTitle')"
        :interval-sec="REFRESH_INTERVAL_MS / 1000"
        :last-updated-at="lastUpdatedAt"
      >
        <div class="d-flex align-items-center gap-2 flex-wrap">
          <TimeRangePicker
            v-model="timeRange"
            :presets="periodOptions"
            :loading="loading"
            @change="onRangeChange"
          />
          <span
            v-if="loading"
            class="spinner-border spinner-border-sm text-muted"
          />
        </div>
      </PageRefreshBar>

      <TrafficThreatsFilterBar
        v-model:source="source"
        v-model:host-id="hostId"
        v-model:search-term="searchTerm"
        :loading="loading"
        :source-has-no-data="sourceHasNoData"
        @refresh="loadAll(true)"
        @search="handleSearch"
      />

      <div
        v-if="nothingFound"
        class="card"
      >
        <EmptyState
          :title="t('security.noTrafficPeriodTitle')"
          :subtitle="t('security.changePeriodHint')"
        />
      </div>
      <template v-else>
        <TrafficKpiCards
          :traffic="traffic"
          :threats="threats"
          :compare="compare"
        />

        <div class="row row-cards mb-4">
          <div class="col-xl-7">
            <div class="card h-100">
              <div class="card-header d-flex justify-content-between align-items-center">
                <h3 class="card-title mb-0">
                  {{ t('security.trafficRequestsPerBucketTitle') }}
                </h3>
                <span class="small text-secondary">{{ t('security.humanVsBotLabel') }}</span>
              </div>
              <div
                class="card-body chart-lg position-relative"
              >
                <TrafficRequestsChart
                  :timeseries="timeseries"
                  :period="period"
                  :chart-ready="chartReady"
                  :loading="loading"
                />
              </div>
            </div>
          </div>
          <div class="col-xl-5">
            <div class="card h-100">
              <div class="card-header">
                <h3 class="card-title mb-0">
                  {{ t('security.httpDistributionTitle') }}
                </h3>
              </div>
              <div
                class="card-body chart-lg position-relative"
              >
                <TrafficStatusChart
                  :status-distribution="statusDistribution"
                  :chart-ready="chartReady"
                  :loading="loading"
                />
              </div>
            </div>
          </div>
        </div>

        <div class="row row-cards mb-4">
          <div class="col-xl-7">
            <div class="card h-100">
              <div class="card-header">
                <h3 class="card-title mb-0">
                  {{ t('security.topEndpointsTitle') }}
                </h3>
              </div>
              <div class="table-responsive">
                <table
                  class="table table-hover table-vcenter card-table table-mobile-md"
                  role="table"
                >
                  <thead>
                    <tr>
                      <th>{{ t('security.methodColumn') }}</th>
                      <th>{{ t('security.pathColumn') }}</th>
                      <th class="text-end">
                        {{ t('security.reqAbbrColumn') }}
                      </th>
                      <th class="text-end">
                        Status
                      </th>
                    </tr>
                  </thead>
                  <tbody role="rowgroup">
                    <tr v-if="!topEndpoints.length">
                      <td colspan="4">
                        <EmptyState :title="t('security.noEndpointDataTitle')" />
                      </td>
                    </tr>
                    <tr
                      v-for="(row, idx) in topEndpoints.slice(0, 12)"
                      :key="`${row.method}-${row.path}-${idx}`"
                      class="flex-row flex-wrap"
                      role="row"
                    >
                      <td
                        class="col-3 col-md-auto"
                        role="cell"
                      >
                        <span class="badge bg-blue-lt text-blue">{{ row.method }}</span>
                      </td>
                      <td
                        class="font-monospace small col-9 col-md-auto"
                        :title="row.path"
                        role="cell"
                      >
                        <div class="d-md-none text-break">
                          {{ row.path }}
                        </div>
                        <div
                          class="d-none d-md-block text-break"
                        >
                          {{ row.path }}
                        </div>
                      </td>
                      <td
                        class="text-md-end col-6 col-md-auto"
                        :data-label="t('security.reqAbbrColumn')"
                        role="cell"
                      >
                        {{ numberFormat(row.hits || 0) }}
                      </td>
                      <td
                        class="text-md-end col-6 col-md-auto text-end text-md-start"
                        role="cell"
                      >
                        <span
                          class="badge"
                          :class="statusClass(row.status)"
                        >{{ row.status }}</span>
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </div>
          </div>

          <div class="col-xl-5">
            <div class="card h-100">
              <div class="card-header">
                <h3 class="card-title mb-0">
                  {{ t('security.topSuspiciousIpsTitle') }}
                </h3>
              </div>
              <div class="card-body p-0">
                <EmptyState
                  v-if="!topThreatIPs.length"
                  :title="t('security.noSuspiciousIpShortTitle')"
                />
                <button
                  v-for="ip in topThreatIPs.slice(0, 10)"
                  v-else
                  :key="ip.ip"
                  type="button"
                  class="list-group-item list-group-item-action d-flex justify-content-between align-items-center"
                  @click="openIP(ip.ip)"
                >
                  <div>
                    <div class="font-monospace small">
                      {{ ip.ip }}
                    </div>
                    <div class="small text-secondary">
                      {{ ip.level || 'LOW' }} · {{ t('security.pathsCountInline', { n: ip.unique_paths || 0 }) }}
                    </div>
                  </div>
                  <span class="badge bg-danger-lt text-danger">{{ numberFormat(ip.hits || 0) }}</span>
                </button>
              </div>
            </div>
          </div>
        </div>

        <CountryMapRow
          class="mb-4"
          :country-distribution="countryDistribution"
          :map-title="t('security.worldMapClientIpsTitle')"
          :table-title="t('security.mostActiveCountriesTitle')"
        />

        <div class="row row-cards mb-4">
          <div class="col-xl-6">
            <div class="card h-100">
              <div class="card-header">
                <h3 class="card-title mb-0">
                  {{ t('security.trafficByDomainTitle') }}
                </h3>
              </div>
              <div class="card-body">
                <EmptyState
                  v-if="!topProxyHosts.length"
                  :title="t('security.noDomainDataTitle')"
                />
                <div v-else>
                  <div
                    v-for="h in topProxyHosts.slice(0, 8)"
                    :key="h.vhost || h.host_id || h.host_name"
                    class="mb-2 rounded p-1"
                    :class="{ 'cursor-pointer': h.vhost }"
                    :tabindex="h.vhost ? 0 : undefined"
                    :role="h.vhost ? 'button' : undefined"
                    @click="h.vhost && openDomain(h.vhost)"
                    @keydown.enter="h.vhost && openDomain(h.vhost)"
                    @keydown.space.prevent="h.vhost && openDomain(h.vhost)"
                  >
                    <div class="d-flex justify-content-between small mb-1">
                      <span class="font-monospace">{{ h.vhost || h.host_name || t('security.unknownDomainLabel') }}</span>
                      <span>{{ numberFormat(h.hits || 0) }}</span>
                    </div>
                    <div
                      class="progress progress-sm"
                    >
                      <div
                        class="progress-bar bg-blue"
                        :style="{ width: hostWidth(h.hits) + '%' }"
                      />
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>

          <div class="col-xl-6">
            <div class="card h-100">
              <div class="card-header d-flex align-items-center justify-content-between">
                <h3 class="card-title mb-0">
                  {{ t('security.topTargetDomainsTitle') }}
                </h3>
              </div>
              <div class="table-responsive">
                <table
                  class="table table-hover table-vcenter card-table table-mobile-md"
                  role="table"
                >
                  <thead>
                    <tr>
                      <th>{{ t('security.domainColumn') }}</th>
                      <th class="text-end">
                        Hits
                      </th>
                      <th class="text-end">
                        4xx
                      </th>
                      <th class="text-end">
                        5xx
                      </th>
                    </tr>
                  </thead>
                  <tbody role="rowgroup">
                    <tr v-if="!topDomains.length">
                      <td colspan="4">
                        <EmptyState :title="t('security.noTrafficDataTitle')" />
                      </td>
                    </tr>
                    <tr
                      v-for="item in topDomains.slice(0, 10)"
                      :key="item.domain"
                      class="flex-row flex-wrap"
                      :class="{ 'cursor-pointer': item.domain }"
                      :tabindex="item.domain ? 0 : undefined"
                      :role="item.domain ? 'button' : undefined"
                      @click="item.domain && openDomain(item.domain)"
                      @keydown.enter="item.domain && openDomain(item.domain)"
                      @keydown.space.prevent="item.domain && openDomain(item.domain)"
                    >
                      <td
                        class="font-monospace small col-12 col-md-auto"
                        role="cell"
                      >
                        {{ item.domain || t('security.unknownDomainLabel') }}
                      </td>
                      <td
                        class="text-md-end col-4 col-md-auto"
                        data-label="Hits"
                        role="cell"
                      >
                        {{ numberFormat(item.hits || 0) }}
                      </td>
                      <td
                        class="text-md-end text-warning col-4 col-md-auto"
                        data-label="4xx"
                        role="cell"
                      >
                        {{ numberFormat(item.errors_4xx || 0) }}
                      </td>
                      <td
                        class="text-md-end text-danger col-4 col-md-auto"
                        data-label="5xx"
                        role="cell"
                      >
                        {{ numberFormat(item.errors_5xx || 0) }}
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </div>
          </div>
        </div>

        <div class="card">
          <div class="card-header d-flex align-items-center justify-content-between">
            <h3 class="card-title mb-0">
              {{ t('security.realtimeFeedTitle') }}
            </h3>
            <span class="small text-secondary">{{ t('security.autoRefreshStatusLabel', { status: autoRefresh ? 'ON' : 'OFF' }) }}</span>
          </div>
          <div class="table-responsive">
            <table
              class="table table-sm table-vcenter card-table table-mobile-md"
              role="table"
            >
              <thead>
                <tr>
                  <th>{{ t('security.timeColumn') }}</th>
                  <th>{{ t('security.ipColumn') }}</th>
                  <th>{{ t('security.targetDomainColumn') }}</th>
                  <th>{{ t('security.methodColumn') }}</th>
                  <th>{{ t('security.pathColumn') }}</th>
                  <th>{{ t('common.status') }}</th>
                  <th>{{ t('common.bytes') }}</th>
                </tr>
              </thead>
              <tbody role="rowgroup">
                <tr v-if="!liveRequests.length">
                  <td colspan="7">
                    <EmptyState :title="t('security.noRecentRequestTitle')" />
                  </td>
                </tr>
                <tr
                  v-for="(r, idx) in liveRequests.slice(0, 16)"
                  :key="`${r.timestamp}-${idx}`"
                  class="flex-row flex-wrap"
                  role="row"
                >
                  <td
                    class="small flex-fill"
                    role="cell"
                  >
                    {{ formatDate(r.timestamp) }}
                  </td>
                  <td
                    class="font-monospace small flex-fill order-first"
                    role="cell"
                  >
                    <button
                      type="button"
                      class="btn btn-link btn-sm p-0 font-monospace text-decoration-none"
                      @click="openIP(r.ip)"
                    >
                      {{ r.ip }}
                    </button>
                  </td>
                  <td
                    class="small flex-fill"
                    role="cell"
                  >
                    <router-link
                      v-if="r.host_id"
                      :to="`/hosts/${r.host_id}`"
                      class="text-decoration-none"
                    >
                      {{ r.domain || r.host || r.host_name || r.host_id }}
                    </router-link>
                    <span v-else>{{ r.domain || r.host || r.host_name || '-' }}</span>
                  </td>
                  <td
                    class="col-3 col-md-auto"
                    role="cell"
                  >
                    <span class="badge bg-blue-lt text-blue">{{ r.method }}</span>
                  </td>
                  <td
                    class="font-monospace small col-9 col-md-auto"
                    :title="r.path"
                    role="cell"
                  >
                    <div class="d-md-none text-break">
                      {{ r.path }}
                    </div>
                    <div
                      class="d-none d-md-block text-break"
                    >
                      {{ r.path }}
                    </div>
                  </td>
                  <td
                    class="flex-fill order-first text-end text-md-start"
                    role="cell"
                  >
                    <span
                      class="badge"
                      :class="statusClass(r.status)"
                    >{{ r.status }}</span>
                  </td>
                  <td
                    class="small d-none d-md-table-cell"
                    role="cell"
                  >
                    {{ formatBytes(r.bytes || 0) }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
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

      <IPTimelineModal
        v-if="showIPModal"
        :show="showIPModal"
        :ip="selectedIP"
        :timeline="ipTimeline"
        :loading="ipTimelineLoading"
        read-only
        @close="closeIPModal"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { defineAsyncComponent } from 'vue'
import { useI18n } from 'vue-i18n'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import PageRefreshBar from '../PageRefreshBar.vue'
import EmptyState from '../EmptyState.vue'
import TrafficThreatsFilterBar from './TrafficThreatsFilterBar.vue'
import TrafficKpiCards from './TrafficKpiCards.vue'
import CountryMapRow from './CountryMapRow.vue'
import TrafficRequestsChart from './TrafficRequestsChart.vue'
import TrafficStatusChart from './TrafficStatusChart.vue'
import { useTraffic } from '../../composables/useTraffic'
import TimeRangePicker from '../common/TimeRangePicker.vue'

// Loaded on first open: the drawers are large and rarely needed.
const DomainDetailsModal = defineAsyncComponent(() => import('./DomainDetailsModal.vue'))
const IPTimelineModal = defineAsyncComponent(() => import('./IPTimelineModal.vue'))

const { t } = useI18n()

const {
  periodOptions,
  REFRESH_INTERVAL_MS,
  period,
  source,
  hostId,
  timeRange,
  autoRefresh,
  loading,
  compare,
  timeseries,
  liveRequests,
  lastUpdatedAt,
  domainModal,
  showIPModal,
  selectedIP,
  ipTimelineLoading,
  ipTimeline,
  searchTerm,
  chartReady,
  traffic,
  threats,
  topDomains,
  topProxyHosts,
  topEndpoints,
  topThreatIPs,
  countryDistribution,
  statusDistribution,
  showInitialLoading,
  sourceHasNoData,
  nothingFound,
  numberFormat,
  formatBytes,
  formatDate,
  statusClass,
  hostWidth,
  onRangeChange,
  loadAll,
  openDomain,
  openIP,
  closeIPModal,
  handleSearch,
} = useTraffic()
</script>
