<template>
  <div>
    <PageHeader
      class="mb-3 mb-md-4"
      :title="t('npm.proxyHostsTitle')"
      :crumbs="[{ label: t('nav.sections.control.items.dashboard'), to: '/' }, { label: t('npm.nginxProxyManagerLabel') }]"
    >
      <template #actions>
        <PageRefreshBar
          v-model="autoRefresh"
          compact
          :interval-sec="NPM_REFRESH_SEC"
          :last-updated-at="lastUpdatedAt"
        />
      </template>
    </PageHeader>

    <div
      v-if="expiringCerts.length"
      class="alert mb-3"
      :class="expiringCerts.some((c) => c.ssl_days_remaining <= 7) ? 'alert-danger' : 'alert-warning'"
    >
      <div class="fw-medium mb-1">
        <IconLock
          :size="16"
          class="icon me-1"
        />
        {{ t('npm.certificatesExpiringLabel', { count: expiringCerts.length }, expiringCerts.length) }}
      </div>
      <div class="d-flex flex-wrap gap-2">
        <router-link
          v-for="c in expiringCerts"
          :key="c.id"
          :to="`/monitoring/ssl/${c.ssl_certificate_id}`"
          class="badge text-decoration-none"
          :class="sslBadge(c.ssl_days_remaining)"
        >
          {{ c.domain_names[0] }} — {{ c.ssl_days_remaining }}{{ t('npm.daySuffix') }}
        </router-link>
      </div>
    </div>

    <DataToolbar
      v-if="hosts.length"
      searchable
      :search="search"
      :search-placeholder="t('npm.searchPlaceholder')"
      @update:search="search = $event"
    >
      <template #phone>
        <SortSelect
          v-model:sort-key="sortKey"
          v-model:direction="sortDir"
          class="d-md-none btn-sm"
          icon-only
          :options="sortOptions"
        />
      </template>
    </DataToolbar>

    <div class="card">
      <div class="card-header d-flex align-items-center justify-content-between">
        <h3 class="card-title mb-0">
          {{ t('npm.allProxyHostsTitle') }}
        </h3>
      </div>

      <div
        v-if="loading && !hosts.length"
        class="card-body"
      >
        <LoadingSkeleton variant="table" />
      </div>

      <div
        v-else-if="loadError"
        class="card-body"
      >
        <div class="alert alert-danger mb-0">
          {{ loadError }}
        </div>
      </div>

      <div
        v-else-if="hosts.length === 0"
        class="card-body"
      >
        <EmptyState
          :title="t('npm.noProxyHostFoundTitle')"
          :subtitle="can('settings.manage') ? t('npm.configureNpmConnectionHint') : ''"
          :cta-label="can('settings.manage') ? t('npm.settingsIntegrationsLink') : ''"
          cta-to="/settings?tab=integrations"
        />
      </div>

      <div
        v-else-if="sortedHosts.length === 0"
        class="card-body text-muted"
      >
        {{ t('npm.noSearchResult') }}
      </div>

      <div
        v-else
        class="table-responsive scroll-table"
      >
        <div
          v-if="isPhone && sortedHosts.some(needsAttention)"
          class="alert alert-warning rounded-0 m-0 py-2 small"
        >
          {{ t('npm.blindSpotExplanation') }}
        </div>
        <table
          class="table table-vcenter card-table table-mobile-md"
          role="table"
        >
          <thead class="sticky-md-top">
            <tr>
              <th>
                <SortableHeader
                  :label="t('npm.connectionColumn')"
                  :active="sortKey === 'connection_name'"
                  :direction="sortDir"
                  @toggle="toggleSort('connection_name')"
                />
              </th>
              <th>
                <SortableHeader
                  :label="t('npm.domainColumn')"
                  :active="sortKey === 'domain'"
                  :direction="sortDir"
                  @toggle="toggleSort('domain')"
                />
              </th>
              <th>
                <SortableHeader
                  :label="t('npm.forwardColumn')"
                  :active="sortKey === 'forward'"
                  :direction="sortDir"
                  @toggle="toggleSort('forward')"
                />
              </th>
              <th
                class="text-center"
                :title="t('npm.toggleNpmHeaderTooltip')"
              >
                <SortableHeader
                  :label="t('npm.npmActiveColumn')"
                  :active="sortKey === 'npm_enabled'"
                  :direction="sortDir"
                  @toggle="toggleSort('npm_enabled')"
                />
              </th>
              <th
                class="text-center"
                :title="t('npm.monitoringHeaderTooltip')"
              >
                <div class="d-flex justify-content-center gap-3">
                  <SortableHeader
                    :label="t('common.uptime')"
                    :active="sortKey === 'uptime_status'"
                    :direction="sortDir"
                    @toggle="toggleSort('uptime_status')"
                  />
                  <SortableHeader
                    label="SSL"
                    :active="sortKey === 'ssl_days_remaining'"
                    :direction="sortDir"
                    @toggle="toggleSort('ssl_days_remaining')"
                  />
                </div>
              </th>
            </tr>
          </thead>
          <tbody role="rowgroup">
            <tr
              v-for="h in pagedHosts"
              :key="h.id"
              class="flex-row"
              :class="{ 'opacity-60': !h.npm_enabled, 'table-warning': !isPhone && needsAttention(h) }"
              role="row"
            >
              <td
                class="text-muted small d-none d-md-table-cell"
                role="cell"
              >
                {{ h.connection_name }}
              </td>
              <td
                class="flex-fill overflow-hidden"
                role="cell"
              >
                <div class="d-flex align-items-start gap-2">
                  <div class="d-flex align-items-center gap-1 me-auto overflow-hidden">
                    <IconAlertTriangle
                      v-if="needsAttention(h) && !isPhone"
                      :size="14"
                      class="text-warning flex-shrink-0"
                      :title="t('npm.blindSpotTooltip')"
                    />
                    <router-link
                      v-if="h.uptime_probe_id || h.ssl_certificate_id"
                      :to="`/monitoring/host/${h.id}`"
                      class="fw-medium text-decoration-none py-1 py-md-0"
                      :class="{ 'text-break': isPhone }"
                      :title="t('npm.viewMonitoringTooltip')"
                    >
                      {{ h.domain_names[0] }}
                    </router-link>
                    <span
                      v-else
                      class="fw-medium"
                      :class="{ 'text-break': isPhone }"
                    >{{ h.domain_names[0] }}</span>
                  </div>
                </div>
                <div
                  v-if="isPhone"
                  class="small text-secondary text-break"
                >
                  {{ h.connection_name }} · {{ h.forward_host }}:{{ h.forward_port }}
                </div>
                <div
                  v-if="isPhone || h.domain_names.length > 1"
                  class="d-flex flex-wrap gap-1 mt-1"
                >
                  <template v-if="isPhone">
                    <span
                      v-if="!h.npm_enabled"
                      class="badge bg-secondary-lt text-secondary"
                    >{{ t('npm.disabledBadge') }}</span>
                    <NPMMonitoringBadges :host="h" />
                  </template>
                  <span
                    v-if="isPhone && needsAttention(h)"
                    class="badge bg-warning-lt text-warning"
                  >{{ t('npm.blindSpotBadge') }}</span>
                  <span
                    v-for="d in h.domain_names.slice(1)"
                    :key="d"
                    class="badge bg-secondary-lt text-secondary"
                  >{{ d }}</span>
                </div>
              </td>
              <td
                class="text-muted small d-none d-md-table-cell"
                role="cell"
              >
                {{ h.forward_host }}:{{ h.forward_port }}
              </td>

              <!-- Active in NPM — direct call to the NPM API -->
              <td
                class="text-md-center d-none d-md-table-cell"
                role="cell"
              >
                <label class="form-check form-switch mb-0 d-inline-flex justify-content-center align-items-center">
                  <input
                    class="form-check-input"
                    type="checkbox"
                    :checked="h.npm_enabled"
                    :disabled="!can('npm.manage') || togglingNPM[h.id]"
                    :title="t('npm.toggleNpmInputTooltip')"
                    @change="toggleNPM(h, ($event.target as HTMLInputElement).checked)"
                  >
                </label>
              </td>

              <td
                class="text-md-center d-none d-md-table-cell"
                role="cell"
              >
                <NPMMonitoringToggles
                  v-if="!isPhone"
                  :host="h"
                  :busy="toggling[h.id]"
                  @toggle="(field, value) => toggle(h, field, value)"
                />
              </td>
              <td
                v-if="isPhone && can('npm.manage')"
                role="cell"
              >
                <RowActions
                  :actions="phoneActions(h)"
                  :name="h.domain_names[0] ?? ''"
                />
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <ListFooter
        v-if="!loadError"
        v-bind="footer"
        @select="setPage"
        @more="nextPage"
      />

      <div
        v-if="actionError"
        class="card-footer"
      >
        <span class="small text-danger">{{ actionError }}</span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconActivity, IconAlertTriangle, IconCertificate, IconLock, IconPower } from '@tabler/icons-vue'
import PageHeader from '../shared/ui/PageHeader.vue'
import DataToolbar from '../components/common/DataToolbar.vue'
import SortableHeader from '../components/common/SortableHeader.vue'
import SortSelect from '../shared/ui/SortSelect.vue'
import NPMMonitoringBadges from '../components/npm/NPMMonitoringBadges.vue'
import NPMMonitoringToggles from '../components/npm/NPMMonitoringToggles.vue'
import RowActions, { type RowAction } from '../shared/ui/RowActions.vue'
import type { NPMProxyHostEnriched } from '../types/npm'
import { useMediaQuery } from '../composables/useMediaQuery'
import PageRefreshBar from '../components/PageRefreshBar.vue'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import EmptyState from '../components/EmptyState.vue'
import { useNPM, activeSslDays } from '../composables/useNPM'
import ListFooter from '../shared/ui/ListFooter.vue'
import { usePagination } from '../composables/usePagination'
import { sslDaysClass } from '../utils/statusClasses'
import { CERT_WARNING_DAYS } from '../utils/monitoringRows'
import { can } from '../shared/auth'

const { t } = useI18n()
const isPhone = useMediaQuery('(max-width: 767.98px)')

const {
  hosts,
  sortedHosts,
  search,
  sortKey,
  sortDir,
  loading,
  loadError,
  actionError,
  toggling,
  togglingNPM,
  autoRefresh,
  lastUpdatedAt,
  NPM_REFRESH_SEC,
  toggleNPM,
  toggle,
  toggleSort,
  needsAttention,
} = useNPM()

const { pagedItems: pagedHosts, footer, setPage, nextPage } = usePagination({
  items: sortedHosts,
  pageSize: 25,
  allFromTablet: true,
  resetOn: [search, sortKey, sortDir],
})

// On a phone the three switches of a proxy host are entries of its menu.
function phoneActions(h: NPMProxyHostEnriched): RowAction[] {
  const busy = toggling.value[h.id] || !h.npm_enabled
  const hint = h.npm_enabled ? undefined : t('npm.disabledInNpmHint')
  return [
    {
      key: 'uptime',
      label: t(h.uptime_monitoring_enabled ? 'npm.stopUptimeAction' : 'npm.watchUptimeAction'),
      icon: IconActivity,
      disabled: busy,
      hint,
      run: () => { void toggle(h, 'uptime_monitoring_enabled', !h.uptime_monitoring_enabled) },
    },
    {
      key: 'ssl',
      label: t(h.ssl_monitoring_enabled ? 'npm.stopSslAction' : 'npm.watchSslAction'),
      icon: IconCertificate,
      disabled: busy || !h.ssl_enabled,
      hint: h.ssl_enabled ? hint : t('npm.noSslUsedTooltip'),
      run: () => { void toggle(h, 'ssl_monitoring_enabled', !h.ssl_monitoring_enabled) },
    },
    {
      key: 'npm',
      label: t(h.npm_enabled ? 'npm.disableInNpmAction' : 'npm.enableInNpmAction'),
      icon: IconPower,
      tone: h.npm_enabled ? 'danger' : undefined,
      disabled: togglingNPM.value[h.id],
      run: () => { void toggleNPM(h, !h.npm_enabled) },
    },
  ]
}

const sortOptions = computed(() => [
  { key: 'domain' as const, label: t('npm.domainColumn') },
  { key: 'connection_name' as const, label: t('npm.connectionColumn') },
  { key: 'uptime_status' as const, label: t('common.uptime') },
  { key: 'ssl_days_remaining' as const, label: 'SSL' },
])

// Surfaces certificates about to expire in a banner instead of requiring a
// full table scan — sorted most-urgent first. Hosts disabled in NPM are
// skipped: their certificate is not served, so its expiry is not actionable.
const expiringCerts = computed(() =>
  hosts.value
    .filter((h): h is typeof h & { ssl_days_remaining: number } =>
      h.npm_enabled && !!h.ssl_certificate_id && (activeSslDays(h) ?? Infinity) <= CERT_WARNING_DAYS)
    .sort((a, b) => a.ssl_days_remaining - b.ssl_days_remaining)
)

const sslBadge = (days: number): string => sslDaysClass(days)
</script>
