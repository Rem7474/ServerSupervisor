<template>
  <div>
    <PageRefreshBar
      v-model="autoRefresh"
      :label="t('security.threatsPageTitle')"
      :interval-sec="BOT_REFRESH_SEC"
      :last-updated-at="lastUpdatedAt"
    >
      <div>
        <TimeRangePicker
          v-model="timeRange"
          :presets="periodOptions"
          :loading="loading"
          @change="onRangeChange"
        />
      </div>
    </PageRefreshBar>

    <TrafficThreatsFilterBar
      v-model:source="source"
      v-model:host-id="hostId"
      v-model:search-term="searchTerm"
      :loading="loading"
      @refresh="loadThreats"
      @search="handleSearch"
    />

    <!-- Loading skeleton -->
    <template v-if="showInitialLoading">
      <LoadingSkeleton
        variant="kpi"
        :lines="4"
        class="mb-4"
      />
      <div class="row row-cards">
        <div class="col-lg-7">
          <div class="card h-100">
            <div class="card-body">
              <LoadingSkeleton
                variant="table"
                :lines="6"
              />
            </div>
          </div>
        </div>
        <div class="col-lg-5">
          <div class="card h-100">
            <div class="card-body">
              <LoadingSkeleton
                variant="table"
                :lines="6"
              />
            </div>
          </div>
        </div>
      </div>
      <div class="row row-cards mt-4">
        <div class="col-xl-8">
          <LoadingSkeleton variant="chart" />
        </div>
        <div class="col-xl-4">
          <LoadingSkeleton
            variant="table"
            :lines="6"
          />
        </div>
      </div>
      <div class="row row-cards mt-4">
        <div class="col-lg-6">
          <div class="card h-100">
            <div class="card-body">
              <LoadingSkeleton
                variant="table"
                :lines="5"
              />
            </div>
          </div>
        </div>
        <div class="col-lg-6">
          <div class="card h-100">
            <div class="card-body">
              <LoadingSkeleton
                variant="table"
                :lines="5"
              />
            </div>
          </div>
        </div>
      </div>
      <div class="row row-cards mt-4">
        <div class="col-12">
          <div class="card">
            <div class="card-body">
              <LoadingSkeleton
                variant="table"
                :lines="5"
              />
            </div>
          </div>
        </div>
      </div>
    </template>

    <div
      v-else-if="nothingFound"
      class="card"
    >
      <EmptyState
        :title="t('security.noThreatPeriodTitle')"
        :subtitle="t('security.changePeriodHint')"
      />
    </div>

    <!-- Real content -->
    <template v-else>
      <div class="d-flex flex-column">
        <div class="row row-cards mb-4 order-2 order-md-1">
          <div class="col-6 col-sm-3">
            <div class="card card-sm h-100">
              <div class="card-body text-center">
                <div class="text-secondary small mb-1">
                  {{ t('security.suspiciousRequestsLabel') }}
                </div>
                <div
                  class="h2 mb-0"
                  :class="{ 'text-warning': threats.suspicious_requests > 0 }"
                >
                  {{ formatNumber(threats.suspicious_requests || 0) }}
                </div>
              </div>
            </div>
          </div>
          <div class="col-6 col-sm-3">
            <div class="card card-sm h-100">
              <div class="card-body text-center">
                <div class="text-secondary small mb-1">
                  {{ t('security.suspiciousIpsLabel') }}
                </div>
                <div
                  class="h2 mb-0"
                  :class="{ 'text-warning': threats.suspicious_ips > 0 }"
                >
                  {{ formatNumber(threats.suspicious_ips || 0) }}
                </div>
              </div>
            </div>
          </div>
          <div class="col-6 col-sm-3">
            <div class="card card-sm h-100">
              <div class="card-body text-center">
                <div class="text-secondary small mb-1">
                  {{ t('security.targetedDomainsLabel') }}
                </div>
                <div
                  class="h2 mb-0"
                  :class="{ 'text-warning': threats.targeted_hosts > 0 }"
                >
                  {{ formatNumber(threats.targeted_hosts || 0) }}
                </div>
              </div>
            </div>
          </div>
          <div class="col-6 col-sm-3">
            <div class="card card-sm h-100">
              <div class="card-body text-center">
                <div class="text-secondary small mb-1">
                  {{ t('security.blockedIpsTitle') }}
                </div>
                <div
                  class="h2 mb-0"
                  :class="{ 'text-success': threats.blocked_ips > 0 }"
                >
                  {{ formatNumber(threats.blocked_ips || 0) }}
                </div>
              </div>
            </div>
          </div>
        </div>

        <ThreatsTodoCard
          class="order-1 order-md-2"
          :ips="topIPs"
          @open-timeline="openTimeline"
        />
      </div>

      <div class="row row-cards">
        <div class="col-lg-7">
          <div class="card h-100">
            <div class="card-header">
              <h3 class="card-title mb-0">
                {{ t('security.suspiciousIpsLabel') }}
              </h3>
            </div>
            <PhoneListHeader
              v-if="topIPs.length"
              :label="t('security.ipCount', { count: topIPs.length }, topIPs.length)"
            >
              <SortSelect
                v-model:sort-key="ipSortKey"
                v-model:direction="ipSortDir"
                class="btn-sm"
                :options="ipSortOptions"
              />
            </PhoneListHeader>
            <div class="table-responsive scroll-table">
              <table
                class="table table-vcenter card-table table-mobile-md"
                role="table"
              >
                <thead class="sticky-md-top">
                  <tr>
                    <th>{{ t('security.ipColumn') }}</th>
                    <th class="text-end">
                      <SortableHeader
                        :label="t('common.hits')"
                        :active="ipSortKey === 'hits'"
                        :direction="ipSortDir"
                        @toggle="toggleIPSort('hits')"
                      />
                    </th>
                    <th class="text-end">
                      <SortableHeader
                        :label="t('security.pathsColumn')"
                        :active="ipSortKey === 'unique_paths'"
                        :direction="ipSortDir"
                        @toggle="toggleIPSort('unique_paths')"
                      />
                    </th>
                    <th class="text-end">
                      <SortableHeader
                        :label="t('security.domainsColumn')"
                        :active="ipSortKey === 'host_count'"
                        :direction="ipSortDir"
                        @toggle="toggleIPSort('host_count')"
                      />
                    </th>
                    <th>{{ t('security.levelColumn') }}</th>
                    <th>{{ t('security.blockingLabel') }}</th>
                    <th />
                  </tr>
                </thead>
                <tbody role="rowgroup">
                  <tr v-if="!topIPs.length">
                    <td colspan="7">
                      <EmptyState :title="t('security.noSuspiciousIpTitle')" />
                    </td>
                  </tr>
                  <tr
                    v-for="ip in pagedTopIPs"
                    :key="ip.ip"
                    class="flex-row"
                  >
                    <td
                      class="font-monospace small flex-fill overflow-hidden"
                      role="cell"
                    >
                      <div class="d-flex align-items-center gap-2">
                        <span
                          class="me-auto"
                          :class="{ 'text-break': isPhone }"
                        >{{ ip.ip }}</span>
                        <span
                          class="d-md-none flex-shrink-0 font-sans-serif badge"
                          :class="levelClass(ip.level)"
                        >{{ ip.level || 'LOW' }}</span>
                      </div>
                      <div class="d-md-none font-sans-serif text-secondary">
                        {{ t('common.hits') }} {{ formatNumber(ip.hits || 0) }} · {{ t('security.pathsColumn') }} {{ formatNumber(ip.unique_paths || 0) }} · {{ t('security.domainsColumn') }} {{ formatNumber(ip.host_count || 0) }}
                      </div>
                      <div
                        v-if="ip.blocked || ip.blocked_type || ip.blocked_source"
                        class="d-md-none font-sans-serif"
                      >
                        <span
                          class="badge"
                          :class="decisionBadgeClass(ip.blocked_type, ip.blocked_until)"
                        >{{ decisionLabel(ip.blocked_type) }}</span>
                      </div>
                    </td>
                    <td
                      class="text-md-end d-none d-md-table-cell"
                      role="cell"
                    >
                      {{ formatNumber(ip.hits || 0) }}
                    </td>
                    <td
                      class="text-md-end d-none d-md-table-cell"
                      role="cell"
                    >
                      {{ formatNumber(ip.unique_paths || 0) }}
                    </td>
                    <td
                      class="text-md-end d-none d-md-table-cell"
                      role="cell"
                    >
                      {{ formatNumber(ip.host_count || 0) }}
                    </td>
                    <td
                      class="d-none d-md-table-cell"
                      role="cell"
                    >
                      <span
                        class="badge"
                        :class="levelClass(ip.level)"
                      >{{ ip.level || 'LOW' }}</span>
                    </td>
                    <td
                      class="d-none d-md-table-cell"
                      role="cell"
                    >
                      <template v-if="ip.blocked || ip.blocked_type || ip.blocked_source">
                        <span
                          class="badge"
                          :class="decisionBadgeClass(ip.blocked_type, ip.blocked_until)"
                          :title="formatBlockedUntil(ip.blocked_until)"
                        >
                          {{ decisionLabel(ip.blocked_type) }}
                        </span>
                      </template>
                      <span
                        v-else
                        class="text-secondary small"
                      >
                        —
                      </span>
                    </td>
                    <td
                      class="text-md-end"
                      role="cell"
                    >
                      <RowActions
                        v-if="isPhone"
                        :actions="[timelineAction(ip.ip)]"
                        :name="ip.ip"
                      />
                      <div
                        v-else
                        class="btn-list justify-content-md-end flex-wrap flex-md-nowrap"
                      >
                        <button
                          type="button"
                          class="btn btn-sm btn-outline-primary"
                          @click="openTimeline(ip.ip)"
                        >
                          {{ t('security.timelineButton') }}
                        </button>
                      </div>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
            <div
              v-if="ipTotalPages > 1"
              class="card-footer d-flex align-items-center justify-content-between"
            >
              <div class="text-secondary small">
                {{ t('security.pageOfTotalIpsLabel', { page: ipPage, totalPages: ipTotalPages, total: topIPs.length }) }}
              </div>
              <PaginationNav
                :current-page="ipPage"
                :total-pages="ipTotalPages"
                @select="setIPPage"
              />
            </div>
          </div>
        </div>

        <div class="col-lg-5">
          <div class="card h-100">
            <div class="card-header">
              <h3 class="card-title mb-0">
                {{ t('security.topScannedPathsTitle') }}
              </h3>
            </div>
            <div class="card-body p-0">
              <EmptyState
                v-if="!topPaths.length"
                :title="t('security.noSuspiciousPathTitle')"
              />
              <div
                v-for="p in pagedTopPaths"
                v-else
                :key="`${p.path}-${p.category}`"
                class="d-flex justify-content-between align-items-start gap-2 border-bottom px-3 py-2"
                data-test="top-path-row"
              >
                <div
                  class="min-w-0 text-break"
                  data-test="top-path-label"
                >
                  <div class="font-monospace small">
                    {{ p.path }}
                  </div>
                  <div class="small text-secondary">
                    {{ p.category || t('common.statusUnknown') }}
                  </div>
                </div>
                <span class="badge bg-warning-lt text-warning flex-shrink-0">{{ formatNumber(p.hits || 0) }}</span>
              </div>
            </div>
            <div
              v-if="pathsTotalPages > 1"
              class="card-footer d-flex align-items-center justify-content-between"
            >
              <div class="text-secondary small">
                {{ t('security.pageOfTotalPathsLabel', { page: pathsPage, totalPages: pathsTotalPages, total: topPaths.length }) }}
              </div>
              <PaginationNav
                :current-page="pathsPage"
                :total-pages="pathsTotalPages"
                @select="setPathsPage"
              />
            </div>
          </div>
        </div>
      </div>

      <CountryMapRow
        class="mt-4"
        :country-distribution="countryDistribution"
        :map-title="t('security.worldThreatMapTitle')"
        :table-title="t('security.suspiciousIpCountriesTitle')"
        :limit="1000"
      />

      <div class="row row-cards mt-4">
        <div class="col-lg-6">
          <div class="card h-100">
            <div class="card-header">
              <h3 class="card-title mb-0">
                {{ t('security.mostTargetedDomainsTitle') }}
              </h3>
            </div>
            <div class="table-responsive scroll-table">
              <table class="table table-hover table-vcenter card-table">
                <thead class="sticky-md-top">
                  <tr>
                    <th>{{ t('security.targetDomainColumn') }}</th>
                    <th class="text-end">
                      <SortableHeader
                        :label="t('common.hits')"
                        :active="hostSortKey === 'hits'"
                        :direction="hostSortDir"
                        @toggle="toggleHostSort('hits')"
                      />
                    </th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-if="!mostTargetedHosts.length">
                    <td colspan="2">
                      <EmptyState :title="t('security.noTargetedDomainTitle')" />
                    </td>
                  </tr>
                  <tr
                    v-for="h in sortedMostTargetedHosts"
                    :key="h.host_id"
                    :class="{ 'cursor-pointer': h.host_id }"
                    :tabindex="h.host_id ? 0 : undefined"
                    :role="h.host_id ? 'button' : undefined"
                    @click="h.host_id && openDomain(h.host_id)"
                    @keydown.enter="h.host_id && openDomain(h.host_id)"
                    @keydown.space.prevent="h.host_id && openDomain(h.host_id)"
                  >
                    <td
                      class="font-monospace small"
                      :class="{ 'text-break': isPhone }"
                    >
                      {{ h.host_name || h.host_id || '—' }}
                    </td>
                    <td class="text-md-end">
                      {{ formatNumber(h.hits || 0) }}
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </div>
        <div class="col-lg-6">
          <div class="card h-100">
            <div class="card-header">
              <h3 class="card-title mb-0">
                {{ t('security.ipDomainsCoordinatedScanTitle') }}
              </h3>
            </div>
            <PhoneListHeader
              v-if="ipHostMatrix.length"
              :label="t('security.ipCount', { count: ipHostMatrix.length }, ipHostMatrix.length)"
            >
              <SortSelect
                v-model:sort-key="matrixSortKey"
                v-model:direction="matrixSortDir"
                class="btn-sm"
                :options="matrixSortOptions"
              />
            </PhoneListHeader>
            <div class="table-responsive scroll-table">
              <table
                class="table table-vcenter card-table table-mobile-md"
                role="table"
              >
                <thead class="sticky-md-top">
                  <tr>
                    <th>{{ t('security.ipColumn') }}</th>
                    <th class="text-end">
                      <SortableHeader
                        :label="t('security.domainsColumn')"
                        :active="matrixSortKey === 'host_count'"
                        :direction="matrixSortDir"
                        @toggle="toggleMatrixSort('host_count')"
                      />
                    </th>
                    <th class="text-end">
                      <SortableHeader
                        :label="t('common.hits')"
                        :active="matrixSortKey === 'hits'"
                        :direction="matrixSortDir"
                        @toggle="toggleMatrixSort('hits')"
                      />
                    </th>
                    <th />
                  </tr>
                </thead>
                <tbody role="rowgroup">
                  <tr v-if="!ipHostMatrix.length">
                    <td colspan="4">
                      <EmptyState :title="t('security.noCoordinatedScanTitle')" />
                    </td>
                  </tr>
                  <tr
                    v-for="m in sortedIpHostMatrix"
                    :key="m.ip"
                    class="flex-row"
                  >
                    <td
                      class="font-monospace small flex-fill overflow-hidden"
                      role="cell"
                    >
                      <div :class="{ 'text-break': isPhone }">
                        {{ m.ip }}
                      </div>
                      <div class="d-md-none font-sans-serif text-secondary">
                        {{ t('security.domainsColumn') }} {{ formatNumber(m.host_count || 0) }} · {{ t('common.hits') }} {{ formatNumber(m.hits || 0) }}
                      </div>
                    </td>
                    <td
                      class="text-md-end d-none d-md-table-cell"
                      role="cell"
                    >
                      {{ formatNumber(m.host_count || 0) }}
                    </td>
                    <td
                      class="text-md-end d-none d-md-table-cell"
                      role="cell"
                    >
                      {{ formatNumber(m.hits || 0) }}
                    </td>
                    <td
                      class="text-md-end"
                      role="cell"
                    >
                      <RowActions
                        v-if="isPhone"
                        :actions="[timelineAction(m.ip)]"
                        :name="m.ip"
                      />
                      <div
                        v-else
                        class="btn-list justify-content-md-end flex-wrap flex-md-nowrap"
                      >
                        <button
                          type="button"
                          class="btn btn-sm btn-outline-primary"
                          @click="openTimeline(m.ip)"
                        >
                          {{ t('security.timelineButton') }}
                        </button>
                      </div>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </div>
      </div>

      <div
        v-if="crowdSecIPs.length"
        class="row row-cards mt-4"
      >
        <div class="col-12">
          <div class="card">
            <div class="card-header d-flex align-items-center justify-content-between gap-2 flex-wrap">
              <h3 class="card-title mb-0">
                {{ t('security.crowdsecBlockedIpsTitle') }}
              </h3>
              <span class="badge bg-success-lt text-success fs-4">
                {{ t('security.activeDecisionsCountBadge', { n: formatNumber(crowdSecTotal) }) }}
              </span>
            </div>
            <PhoneListHeader :label="t('security.decisionCount', { count: crowdSecIPs.length }, crowdSecIPs.length)">
              <SortSelect
                v-model:sort-key="crowdSecSortKey"
                v-model:direction="crowdSecSortDir"
                class="btn-sm"
                :options="crowdSecSortOptions"
              />
            </PhoneListHeader>
            <div class="table-responsive scroll-table">
              <table
                class="table table-vcenter card-table table-mobile-md"
                role="table"
              >
                <thead class="sticky-md-top">
                  <tr>
                    <th>
                      <SortableHeader
                        :label="t('security.ipColumn')"
                        :active="crowdSecSortKey === 'ip'"
                        :direction="crowdSecSortDir"
                        @toggle="toggleCrowdSecSort('ip')"
                      />
                    </th>
                    <th>{{ t('security.decisionColumn') }}</th>
                    <th>{{ t('security.scenarioColumn') }}</th>
                    <th>{{ t('security.originColumn') }}</th>
                    <th>
                      <SortableHeader
                        :label="t('security.countryColumn')"
                        :active="crowdSecSortKey === 'country'"
                        :direction="crowdSecSortDir"
                        @toggle="toggleCrowdSecSort('country')"
                      />
                    </th>
                    <th>{{ t('security.asOperatorColumn') }}</th>
                    <th>
                      <SortableHeader
                        :label="t('security.expirationColumn')"
                        :active="crowdSecSortKey === 'blocked_until'"
                        :direction="crowdSecSortDir"
                        @toggle="toggleCrowdSecSort('blocked_until')"
                      />
                    </th>
                    <th />
                  </tr>
                </thead>
                <tbody role="rowgroup">
                  <tr
                    v-for="entry in sortedCrowdSecIPs"
                    :key="entry.ip"
                    class="flex-row"
                  >
                    <td
                      class="font-monospace small flex-fill overflow-hidden"
                      role="cell"
                    >
                      <div class="d-flex align-items-center gap-2">
                        <span
                          class="me-auto"
                          :class="{ 'text-break': isPhone }"
                        >{{ entry.ip }}</span>
                        <span
                          class="d-md-none flex-shrink-0 font-sans-serif badge"
                          :class="decisionBadgeClass(entry.type, entry.blocked_until)"
                        >{{ decisionLabel(entry.type) }}</span>
                      </div>
                      <div class="d-md-none font-sans-serif text-secondary text-break">
                        {{ [entry.reason, entry.country].filter(Boolean).join(' · ') }}
                      </div>
                      <div class="d-md-none font-sans-serif text-secondary">
                        {{ t('security.expirationColumn') }} {{ formatBlockedUntil(entry.blocked_until) }}
                      </div>
                    </td>
                    <td
                      class="d-none d-md-table-cell"
                      role="cell"
                    >
                      <span
                        class="badge"
                        :class="decisionBadgeClass(entry.type, entry.blocked_until)"
                      >{{ decisionLabel(entry.type) }}</span>
                    </td>
                    <td
                      class="small text-secondary d-none d-md-table-cell"
                      role="cell"
                    >
                      {{ entry.reason || '—' }}
                    </td>
                    <td
                      class="d-none d-md-table-cell"
                      role="cell"
                    >
                      <span
                        class="badge"
                        :class="entry.origin === 'CAPI' ? 'bg-azure-lt text-azure' : 'bg-purple-lt text-purple'"
                      >{{ entry.origin || '—' }}</span>
                    </td>
                    <td
                      class="small d-none d-md-table-cell"
                      role="cell"
                    >
                      {{ entry.country || '—' }}
                    </td>
                    <td
                      class="small text-secondary d-none d-md-table-cell"
                      :title="entry.as_name"
                      role="cell"
                    >
                      {{ entry.as_name ? truncate(entry.as_name, 28) : '—' }}
                    </td>
                    <td
                      class="small d-none d-md-table-cell"
                      role="cell"
                    >
                      {{ formatBlockedUntil(entry.blocked_until) }}
                    </td>
                    <td
                      class="text-md-end"
                      role="cell"
                    >
                      <RowActions
                        v-if="isPhone"
                        :actions="crowdSecActions(entry.ip)"
                        :name="entry.ip"
                      />
                      <div
                        v-else
                        class="d-flex gap-1 justify-content-md-end flex-wrap flex-md-nowrap"
                      >
                        <button
                          type="button"
                          class="btn btn-icon btn-sm"
                          :class="rowState[entry.ip] === 'error' ? 'btn-ghost-danger' : 'btn-ghost-success'"
                          :disabled="rowState[entry.ip] === 'loading'"
                          :title="rowState[entry.ip] === 'error' ? t('security.errorRetryTooltip') : t('security.unblockButton')"
                          :aria-label="t('security.unblockThisIpAriaLabel')"
                          @click="unblockCrowdSecEntry(entry.ip)"
                        >
                          <span
                            v-if="rowState[entry.ip] === 'loading'"
                            class="spinner-border spinner-border-sm"
                          />
                          <IconLockOpen
                            v-else
                            :size="14"
                            class="icon"
                          />
                        </button>
                        <button
                          type="button"
                          class="btn btn-sm btn-outline-primary"
                          @click="openTimeline(entry.ip)"
                        >
                          {{ t('security.timelineButton') }}
                        </button>
                      </div>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
            <div
              v-if="crowdSecTotal > crowdSecIPs.length"
              class="card-footer text-secondary small"
            >
              {{ t('security.firstEntriesDisplayedLabel', { shown: crowdSecIPs.length, total: formatNumber(crowdSecTotal) }) }}
            </div>
          </div>
        </div>
      </div>
    </template><!-- end v-else real content -->

    <IPTimelineModal
      v-if="showTimeline"
      :show="showTimeline"
      :ip="selectedIP"
      :timeline="timeline"
      :loading="timelineLoading"
      :blocked="isSelectedIPBlocked"
      :ban-loading="banState === 'loading'"
      :ban-error="banState === 'error'"
      :host-id="effectiveHostId"
      @close="closeTimeline"
      @ban="handleBanFromModal"
    />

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
import { computed, ref, watch, defineAsyncComponent } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconLockOpen, IconTimeline } from '@tabler/icons-vue'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import PageRefreshBar from '../PageRefreshBar.vue'
import EmptyState from '../EmptyState.vue'
import TrafficThreatsFilterBar from './TrafficThreatsFilterBar.vue'
import CountryMapRow from './CountryMapRow.vue'
import ThreatsTodoCard from './ThreatsTodoCard.vue'
import SortableHeader from '../common/SortableHeader.vue'
import SortSelect from '../../shared/ui/SortSelect.vue'
import PhoneListHeader from '../../shared/ui/PhoneListHeader.vue'
import RowActions, { type RowAction } from '../../shared/ui/RowActions.vue'
import { useMediaQuery } from '../../composables/useMediaQuery'
import PaginationNav from '../PaginationNav.vue'
import TimeRangePicker from '../common/TimeRangePicker.vue'
import { useBot } from '../../composables/useBot'
import { useQueryParam } from '../../shared/lib/useQueryParam'
import { usePagination } from '../../composables/usePagination'
import { compareValues } from '../../utils/sort'
import { formatNumber } from '../../utils/formatters'

// Loaded on first open: the drawers are large and rarely needed.
const IPTimelineModal = defineAsyncComponent(() => import('./IPTimelineModal.vue'))
const DomainDetailsModal = defineAsyncComponent(() => import('./DomainDetailsModal.vue'))

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- display-layer shim for aggregate web-logs data (no Go model)
type AnyRecord = Record<string, any>

const { t } = useI18n()
const isPhone = useMediaQuery('(max-width: 767.98px)')

const {
  periodOptions,
  timeRange,
  source,
  hostId,
  loading,
  showInitialLoading,
  autoRefresh,
  lastUpdatedAt,
  BOT_REFRESH_SEC,
  showTimeline,
  timelineLoading,
  banState,
  selectedIP,
  timeline,
  domainModal,
  searchTerm,
  threats,
  topPaths,
  mostTargetedHosts,
  ipHostMatrix,
  countryDistribution,
  rowState,
  crowdSecIPs,
  crowdSecTotal,
  topIPs,
  isSelectedIPBlocked,
  effectiveHostId,
  levelClass,
  decisionLabel,
  decisionBadgeClass,
  truncate,
  formatBlockedUntil,
  loadThreats,
  onRangeChange,
  openTimeline,
  closeTimeline,
  openDomain,
  handleSearch,
  handleBanFromModal,
  unblockCrowdSecEntry,
} = useBot()

function timelineAction(ip: string): RowAction {
  return { key: 'timeline', label: t('security.timelineButton'), icon: IconTimeline, run: () => { void openTimeline(ip) } }
}
function crowdSecActions(ip: string): RowAction[] {
  const state = rowState.value[ip]
  return [
    timelineAction(ip),
    {
      key: 'unblock',
      label: state === 'error' ? t('security.errorRetryTooltip') : t('security.unblockButton'),
      icon: IconLockOpen,
      tone: state === 'error' ? 'danger' : 'success',
      disabled: state === 'loading',
      loading: state === 'loading',
      run: () => { void unblockCrowdSecEntry(ip) },
    },
  ]
}

// /security/threats?ip=… opens that address, as linked from the security overview.
const linkedIP = useQueryParam<string>('ip', '')
watch(linkedIP, (ip) => { if (ip) void openTimeline(ip) }, { immediate: true })
watch(showTimeline, (open) => { if (!open && linkedIP.value) linkedIP.value = '' })

// Client-side sort/pagination over each table's already-loaded data — every
// list here (topIPs, mostTargetedHosts, ipHostMatrix, crowdSecIPs) is server-
// capped (25/30/… rows) rather than genuinely paginated server-side, so this
// only reorders/chunks what's already in memory. crowdSecIPs specifically
// stays sort-only (no PaginationNav): its own "showing the first N out of M"
// footnote already says the rest isn't loaded, and a pager here would
// wrongly imply you could page through to it.
const nothingFound = computed(() =>
  !!lastUpdatedAt.value && !threats.value.suspicious_requests && !threats.value.blocked_ips
  && ![topIPs, topPaths, mostTargetedHosts, ipHostMatrix, crowdSecIPs].some((list) => list.value.length))

const ipSortKey = ref<'hits' | 'unique_paths' | 'host_count'>('hits')
const ipSortDir = ref<'asc' | 'desc'>('desc')
function toggleIPSort(key: typeof ipSortKey.value): void {
  if (ipSortKey.value === key) {
    ipSortDir.value = ipSortDir.value === 'asc' ? 'desc' : 'asc'
  } else {
    ipSortKey.value = key
    ipSortDir.value = 'desc'
  }
}
const sortedTopIPs = computed(() =>
  [...topIPs.value].sort((a: AnyRecord, b: AnyRecord) => compareValues(a[ipSortKey.value], b[ipSortKey.value], ipSortDir.value))
)
const { currentPage: ipPage, totalPages: ipTotalPages, pagedItems: pagedTopIPs, setPage: setIPPage } =
  usePagination({ items: sortedTopIPs, pageSize: 10 })

const topPathsArray = computed<AnyRecord[]>(() => [...topPaths.value])
const { currentPage: pathsPage, totalPages: pathsTotalPages, pagedItems: pagedTopPaths, setPage: setPathsPage } =
  usePagination({ items: topPathsArray, pageSize: 10 })

const hostSortKey = ref<'hits'>('hits')
const hostSortDir = ref<'asc' | 'desc'>('desc')
function toggleHostSort(key: typeof hostSortKey.value): void {
  hostSortDir.value = hostSortKey.value === key && hostSortDir.value === 'desc' ? 'asc' : 'desc'
  hostSortKey.value = key
}
const sortedMostTargetedHosts = computed(() =>
  [...mostTargetedHosts.value].sort((a: AnyRecord, b: AnyRecord) => compareValues(a[hostSortKey.value], b[hostSortKey.value], hostSortDir.value))
)

const matrixSortKey = ref<'host_count' | 'hits'>('hits')
const matrixSortDir = ref<'asc' | 'desc'>('desc')
function toggleMatrixSort(key: typeof matrixSortKey.value): void {
  if (matrixSortKey.value === key) {
    matrixSortDir.value = matrixSortDir.value === 'asc' ? 'desc' : 'asc'
  } else {
    matrixSortKey.value = key
    matrixSortDir.value = 'desc'
  }
}
const sortedIpHostMatrix = computed(() =>
  [...ipHostMatrix.value].sort((a: AnyRecord, b: AnyRecord) => compareValues(a[matrixSortKey.value], b[matrixSortKey.value], matrixSortDir.value))
)

const crowdSecSortKey = ref<'ip' | 'country' | 'blocked_until'>('blocked_until')
const crowdSecSortDir = ref<'asc' | 'desc'>('desc')
function toggleCrowdSecSort(key: typeof crowdSecSortKey.value): void {
  if (crowdSecSortKey.value === key) {
    crowdSecSortDir.value = crowdSecSortDir.value === 'asc' ? 'desc' : 'asc'
  } else {
    crowdSecSortKey.value = key
    crowdSecSortDir.value = 'asc'
  }
}
const sortedCrowdSecIPs = computed(() =>
  [...crowdSecIPs.value].sort((a: AnyRecord, b: AnyRecord) => compareValues(a[crowdSecSortKey.value], b[crowdSecSortKey.value], crowdSecSortDir.value))
)

const ipSortOptions = computed(() => [
  { key: 'hits' as const, label: t('common.hits') },
  { key: 'unique_paths' as const, label: t('security.pathsColumn') },
  { key: 'host_count' as const, label: t('security.domainsColumn') },
])
const matrixSortOptions = computed(() => [
  { key: 'hits' as const, label: t('common.hits') },
  { key: 'host_count' as const, label: t('security.domainsColumn') },
])
const crowdSecSortOptions = computed(() => [
  { key: 'blocked_until' as const, label: t('security.expirationColumn') },
  { key: 'ip' as const, label: t('security.ipColumn') },
  { key: 'country' as const, label: t('security.countryColumn') },
])
</script>
