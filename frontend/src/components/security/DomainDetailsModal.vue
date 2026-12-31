<template>
  <div
    v-if="show"
    ref="modalRef"
    class="traffic-modal-backdrop"
    role="dialog"
    aria-modal="true"
    @click.self="$emit('close')"
  >
    <div class="traffic-modal card shadow-lg">
      <div class="card-header d-flex align-items-center justify-content-between">
        <div class="min-w-0 text-break">
          <h3 class="card-title mb-0">
            {{ t('security.domainDetailsTitlePrefix') }} <span class="font-monospace">{{ domain }}</span>
          </h3>
          <div class="text-secondary small">
            {{ t('security.detailedLogsWindowLabel', { period }) }}
          </div>
        </div>
        <button
          type="button"
          class="btn btn-sm flex-shrink-0 ms-2"
          @click="$emit('close')"
        >
          {{ t('common.close') }}
        </button>
      </div>

      <div class="card-body traffic-modal-body">
        <div
          v-if="error"
          class="alert alert-danger"
        >
          {{ error }}
        </div>

        <LoadingSkeleton
          v-if="loading && !hasData"
          variant="kpi"
        />

        <template v-else>
          <div class="row row-cards mb-3">
            <div class="col-6 col-lg-3">
              <button
                type="button"
                class="kpi-btn clickable-row border rounded p-2 text-center w-100"
                :class="{ active: filters.status === '' }"
                @click="$emit('update-filter', { key: 'status', value: '' })"
              >
                <div class="text-secondary small">
                  Hits
                </div>
                <div class="h3 mb-0">
                  {{ details.hits || 0 }}
                </div>
              </button>
            </div>
            <div class="col-6 col-lg-3">
              <div class="border rounded p-2 text-center">
                <div class="text-secondary small">
                  Bytes
                </div>
                <div class="h3 mb-0">
                  {{ formatBytes(details.bytes || 0) }}
                </div>
              </div>
            </div>
            <div class="col-6 col-lg-3">
              <button
                type="button"
                class="kpi-btn clickable-row border rounded p-2 text-center w-100"
                :class="{ active: filters.status === '4xx' }"
                :title="t('security.filter4xxTooltip')"
                @click="$emit('update-filter', { key: 'status', value: filters.status === '4xx' ? '' : '4xx' })"
              >
                <div class="text-secondary small">
                  4xx
                </div>
                <div class="h3 mb-0 text-warning">
                  {{ details.status_4xx || 0 }}
                </div>
              </button>
            </div>
            <div class="col-6 col-lg-3">
              <button
                type="button"
                class="kpi-btn clickable-row border rounded p-2 text-center w-100"
                :class="{ active: filters.status === '5xx' }"
                :title="t('security.filter5xxTooltip')"
                @click="$emit('update-filter', { key: 'status', value: filters.status === '5xx' ? '' : '5xx' })"
              >
                <div class="text-secondary small">
                  5xx
                </div>
                <div class="h3 mb-0 text-danger">
                  {{ details.status_5xx || 0 }}
                </div>
              </button>
            </div>
          </div>

          <div class="row row-cards mb-3">
            <div class="col-lg-6">
              <div class="card h-100">
                <div class="card-header">
                  <h4 class="card-title mb-0">
                    {{ t('security.topPathsTitle') }}
                  </h4>
                </div>
                <div class="card-body p-0">
                  <EmptyState
                    v-if="!(details.top_paths || []).length"
                    :title="t('security.noPathTitle')"
                  />
                  <div
                    v-for="p in details.top_paths"
                    v-else
                    :key="p.path"
                    role="button"
                    tabindex="0"
                    class="row-btn clickable-row d-flex justify-content-between align-items-center border-bottom px-3 py-2"
                    :class="{ active: filters.path === p.path }"
                    :title="t('security.filterOnValueTooltip', { value: p.path })"
                    @click="$emit('update-filter', { key: 'path', value: filters.path === p.path ? '' : p.path })"
                    @keydown.enter="$emit('update-filter', { key: 'path', value: filters.path === p.path ? '' : p.path })"
                    @keydown.space.prevent="$emit('update-filter', { key: 'path', value: filters.path === p.path ? '' : p.path })"
                  >
                    <span class="d-md-none font-monospace small me-2 user-select-all min-w-0 text-break">{{ p.path }}</span>
                    <span
                      class="d-none d-md-inline font-monospace small text-truncate me-2 user-select-all"
                      style="max-width: 75%;"
                    >{{ p.path }}</span>
                    <span class="badge bg-azure-lt text-azure">{{ p.hits }}</span>
                  </div>
                </div>
              </div>
            </div>
            <div class="col-lg-6">
              <div class="card h-100">
                <div class="card-header">
                  <h4 class="card-title mb-0">
                    {{ t('security.topClientIpsTitle') }}
                  </h4>
                </div>
                <div class="card-body p-0">
                  <EmptyState
                    v-if="!(details.top_clients || []).length"
                    :title="t('security.noIpTitle')"
                  />
                  <div
                    v-for="c in details.top_clients"
                    v-else
                    :key="c.ip"
                    role="button"
                    tabindex="0"
                    class="row-btn clickable-row d-flex justify-content-between align-items-center gap-2 border-bottom px-3 py-2"
                    :class="{ active: filters.ip === c.ip }"
                    :title="t('security.filterOnValueTooltip', { value: c.ip })"
                    @click="$emit('update-filter', { key: 'ip', value: filters.ip === c.ip ? '' : c.ip })"
                    @keydown.enter="$emit('update-filter', { key: 'ip', value: filters.ip === c.ip ? '' : c.ip })"
                    @keydown.space.prevent="$emit('update-filter', { key: 'ip', value: filters.ip === c.ip ? '' : c.ip })"
                  >
                    <span class="font-monospace small user-select-all min-w-0 text-break">
                      {{ c.ip }}
                      <span
                        v-if="c.blocked"
                        class="badge bg-danger-lt text-danger ms-1"
                      >{{ t('security.blockedBadge') }}</span>
                    </span>
                    <span class="d-flex align-items-center gap-1 flex-shrink-0">
                      <span class="badge bg-purple-lt text-purple">{{ c.hits }}</span>
                      <button
                        type="button"
                        class="btn btn-icon btn-sm btn-ghost-secondary"
                        :title="t('security.copyIpTooltip')"
                        :aria-label="t('security.copyIpTooltip')"
                        @click.stop="copyIP(c.ip)"
                      >
                        <IconCheck
                          v-if="copiedIP === c.ip"
                          :size="14"
                          class="icon text-success"
                        />
                        <IconCopy
                          v-else
                          :size="14"
                          class="icon"
                        />
                      </button>
                      <button
                        v-if="!c.blocked"
                        type="button"
                        class="btn btn-icon btn-sm"
                        :class="blockState?.[c.ip] === 'error' ? 'btn-ghost-danger' : 'btn-ghost-secondary'"
                        :disabled="blockState?.[c.ip] === 'loading' || !c.host_id"
                        :title="blockIpLabel(c)"
                        :aria-label="blockIpLabel(c)"
                        @click.stop="$emit('block-ip', { ip: c.ip, hostId: c.host_id })"
                      >
                        <span
                          v-if="blockState?.[c.ip] === 'loading'"
                          class="spinner-border spinner-border-sm"
                        />
                        <IconBan
                          v-else
                          :size="14"
                          class="icon"
                        />
                      </button>
                    </span>
                  </div>
                </div>
              </div>
            </div>
          </div>

          <div class="card">
            <div class="card-header d-flex align-items-center justify-content-between flex-wrap gap-2">
              <h4 class="card-title mb-0">
                {{ t('security.recentLogsTitle') }}
              </h4>
              <div class="d-flex align-items-center gap-2 flex-wrap">
                <select
                  class="form-select form-select-sm w-auto"
                  :value="filters.status"
                  @change="$emit('update-filter', { key: 'status', value: ($event.target as HTMLSelectElement).value })"
                >
                  <option value="">
                    {{ t('security.allStatusesOption') }}
                  </option>
                  <option value="2xx">
                    2xx
                  </option>
                  <option value="3xx">
                    3xx
                  </option>
                  <option value="4xx">
                    4xx
                  </option>
                  <option value="5xx">
                    5xx
                  </option>
                  <option value="blocked">
                    {{ t('security.blockedShortLabel') }}
                  </option>
                  <option value="suspicious">
                    {{ t('security.suspiciousShortLabel') }}
                  </option>
                </select>
                <select
                  class="form-select form-select-sm w-auto"
                  :value="filters.method"
                  @change="$emit('update-filter', { key: 'method', value: ($event.target as HTMLSelectElement).value })"
                >
                  <option value="">
                    {{ t('security.allMethodsOption') }}
                  </option>
                  <option
                    v-for="m in METHODS"
                    :key="m"
                    :value="m"
                  >
                    {{ m }}
                  </option>
                </select>
                <button
                  v-if="hasActiveFilters"
                  type="button"
                  class="btn btn-sm"
                  @click="$emit('clear-filters')"
                >
                  {{ t('security.resetButton') }}
                </button>
              </div>
            </div>

            <div
              v-if="hasActiveFilters"
              class="px-3 pt-2 d-flex align-items-center gap-2 flex-wrap"
            >
              <span class="text-secondary small">{{ t('security.activeFiltersLabel') }}</span>
              <span
                v-if="filters.path"
                class="badge bg-azure-lt text-azure d-inline-flex align-items-center gap-1"
              >
                {{ filters.path }}
                <button
                  type="button"
                  class="btn-close ms-1"
                  style="font-size: 0.55rem;"
                  :aria-label="t('security.removePathFilterAriaLabel')"
                  @click="$emit('update-filter', { key: 'path', value: '' })"
                />
              </span>
              <span
                v-if="filters.ip"
                class="badge bg-purple-lt text-purple d-inline-flex align-items-center gap-1"
              >
                {{ filters.ip }}
                <button
                  type="button"
                  class="btn-close ms-1"
                  style="font-size: 0.55rem;"
                  :aria-label="t('security.removeIpFilterAriaLabel')"
                  @click="$emit('update-filter', { key: 'ip', value: '' })"
                />
              </span>
            </div>

            <div
              class="table-responsive scroll-table domain-logs"
            >
              <SortSelect
                class="d-md-none px-3 py-2 border-bottom"
                :sort-key="sortKey"
                :direction="sortDir"
                :options="sortOptions"
                @update:sort-key="$emit('toggle-sort', $event as DomainDetailsSortKey)"
                @update:direction="$emit('toggle-sort', sortKey)"
              />
              <table
                class="table table-sm table-vcenter mb-0 table-mobile-md"
                role="table"
              >
                <thead>
                  <tr>
                    <th>
                      <SortableHeader
                        :label="t('security.timeColumn')"
                        :active="sortKey === 'time'"
                        :direction="sortDir"
                        @toggle="$emit('toggle-sort', 'time')"
                      />
                    </th>
                    <th>{{ t('security.ipColumn') }}</th>
                    <th>{{ t('security.methodColumn') }}</th>
                    <th>{{ t('security.pathColumn') }}</th>
                    <th>
                      <SortableHeader
                        :label="t('common.status')"
                        :active="sortKey === 'status'"
                        :direction="sortDir"
                        @toggle="$emit('toggle-sort', 'status')"
                      />
                    </th>
                    <th>
                      <SortableHeader
                        :label="t('common.bytes')"
                        :active="sortKey === 'bytes'"
                        :direction="sortDir"
                        @toggle="$emit('toggle-sort', 'bytes')"
                      />
                    </th>
                    <th>UA</th>
                  </tr>
                </thead>
                <tbody role="rowgroup">
                  <tr v-if="!(details.requests || []).length">
                    <td colspan="7">
                      <EmptyState :title="t('security.noRequestsAvailableTitle')" />
                    </td>
                  </tr>
                  <tr
                    v-for="(r, idx) in details.requests || []"
                    :key="`${r.timestamp}-${idx}`"
                    role="row"
                  >
                    <td
                      class="small"
                      role="cell"
                    >
                      {{ formatDate(r.timestamp) }}
                    </td>
                    <td
                      class="font-monospace small"
                      role="cell"
                    >
                      <span class="d-flex align-items-center gap-1 flex-grow-1 min-w-0">
                        <span class="user-select-all min-w-0 text-break me-auto me-md-0">{{ r.ip }}</span>
                        <button
                          type="button"
                          class="btn btn-icon btn-sm btn-ghost-secondary"
                          :title="t('security.copyIpTooltip')"
                          :aria-label="t('security.copyIpTooltip')"
                          @click="copyIP(r.ip)"
                        >
                          <IconCheck
                            v-if="copiedIP === r.ip"
                            :size="14"
                            class="icon text-success"
                          />
                          <IconCopy
                            v-else
                            :size="14"
                            class="icon"
                          />
                        </button>
                        <button
                          v-if="!r.blocked"
                          type="button"
                          class="btn btn-icon btn-sm"
                          :class="blockState?.[r.ip] === 'error' ? 'btn-ghost-danger' : 'btn-ghost-secondary'"
                          :disabled="blockState?.[r.ip] === 'loading' || !r.host_id"
                          :title="blockIpLabel(r)"
                          :aria-label="blockIpLabel(r)"
                          @click="$emit('block-ip', { ip: r.ip, hostId: r.host_id })"
                        >
                          <span
                            v-if="blockState?.[r.ip] === 'loading'"
                            class="spinner-border spinner-border-sm"
                          />
                          <IconBan
                            v-else
                            :size="14"
                            class="icon"
                          />
                        </button>
                      </span>
                    </td>
                    <td role="cell">
                      <span class="badge bg-blue-lt text-blue">{{ r.method }}</span>
                    </td>
                    <td
                      class="font-monospace small domain-path"
                      :title="r.path"
                      role="cell"
                    >
                      <div class="d-md-none text-break">
                        {{ r.path }}
                      </div>
                      <div
                        class="d-none d-md-block text-truncate"
                        style="max-width: 18rem;"
                      >
                        {{ r.path }}
                      </div>
                    </td>
                    <td
                      role="cell"
                    >
                      <span
                        class="badge"
                        :class="httpStatusClass(r.status)"
                      >{{ r.status }}</span>
                      <span
                        v-if="r.blocked"
                        class="badge bg-danger-lt text-danger ms-1"
                        :title="t('security.blockedBadge')"
                      >B</span>
                      <span
                        v-if="r.suspicious"
                        class="badge bg-warning-lt text-warning ms-1"
                        :title="t('security.suspiciousBadgeTooltip')"
                      >S</span>
                    </td>
                    <td
                      class="small d-none d-md-table-cell"
                      role="cell"
                    >
                      {{ formatBytes(r.bytes || 0) }}
                    </td>
                    <td
                      class="small text-truncate domain-ua d-none d-md-table-cell"
                      style="max-width: 20rem;"
                      :title="r.user_agent || '-'"
                      role="cell"
                    >
                      {{ r.user_agent || '-' }}
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
            <div
              v-if="totalPages > 1"
              class="card-footer d-flex align-items-center justify-content-between"
            >
              <div class="text-secondary small">
                {{ t('security.pageOfTotalResultsLabel', { page, totalPages, total: details.total || 0 }) }}
              </div>
              <PaginationNav
                :current-page="page"
                :total-pages="totalPages"
                @select="$emit('update:page', $event)"
              />
            </div>
          </div>
        </template>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconBan, IconCheck, IconCopy } from '@tabler/icons-vue'
import SortableHeader from '../common/SortableHeader.vue'
import SortSelect from '../../shared/ui/SortSelect.vue'
import PaginationNav from '../PaginationNav.vue'
import EmptyState from '../EmptyState.vue'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import { useModalChrome } from '../../composables/useModalChrome'
import type { DomainDetailsFilterKey, DomainDetailsSortKey } from '../../composables/useDomainDetails'
import { httpStatusClass } from '../../utils/statusClasses'
import { formatDateTimeSeconds, formatBytes as formatBytesShared } from '../../utils/formatters'

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- display-layer shim for the ad-hoc GetDomainDetails aggregate (no Go model)
type AnyRecord = Record<string, any>

const props = withDefaults(defineProps<{
  show: boolean
  domain: string
  loading: boolean
  error?: string
  details?: AnyRecord
  period: string
  filters: { status: string; method: string; path: string; ip: string }
  sortKey: DomainDetailsSortKey
  sortDir: 'asc' | 'desc'
  page: number
  totalPages: number
  hasActiveFilters: boolean
  blockState?: Record<string, 'loading' | 'error'>
}>(), {
  error: '',
  details: () => ({}),
  blockState: () => ({}),
})

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'update-filter', payload: { key: DomainDetailsFilterKey; value: string }): void
  (e: 'clear-filters'): void
  (e: 'toggle-sort', key: DomainDetailsSortKey): void
  (e: 'update:page', page: number): void
  (e: 'block-ip', payload: { ip: string; hostId: string }): void
}>()

const { t } = useI18n()

const modalRef = ref<HTMLElement | null>(null)
useModalChrome(modalRef, () => props.show, { onClose: () => emit('close') })

const sortOptions = computed(() => [
  { key: 'time', label: t('security.timeColumn') },
  { key: 'status', label: t('common.status') },
  { key: 'bytes', label: t('common.bytes') },
])

const METHODS = ['GET', 'POST', 'PUT', 'DELETE', 'HEAD', 'OPTIONS', 'PATCH']

const copiedIP = ref('')

function copyIP(ip: string): void {
  navigator.clipboard.writeText(ip).catch(() => {})
  copiedIP.value = ip
  setTimeout(() => {
    if (copiedIP.value === ip) copiedIP.value = ''
  }, 1500)
}

// Keeps the previous page's KPIs/table visible (instead of flashing back to
// the full-page spinner) while a filter/sort/page change re-fetches — only
// the very first load, before anything has come back yet, shows the spinner.
const hasData = computed(() => typeof props.details?.hits !== 'undefined')

function formatBytes(bytes: number): string {
  return formatBytesShared(Number(bytes) || 0)
}

function formatDate(v: string): string {
  return formatDateTimeSeconds(v)
}


// Title and accessible name of an IP's block button: why it is disabled, a
// retry hint after a failed attempt, or the action itself.
function blockIpLabel(row: { ip: string; host_id?: string }): string {
  if (!row.host_id) return t('security.hostNotFoundTooltip')
  if (props.blockState?.[row.ip] === 'error') return t('security.errorRetryTooltip')
  return t('security.blockIpTooltip', { ip: row.ip })
}
</script>

<style scoped>
.traffic-modal-backdrop {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.35);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: var(--z-index-modal-overlay);
  padding: 1rem;
}

.traffic-modal {
  width: min(1200px, 96vw);
  max-height: 92vh;
  overflow: auto;
}

.kpi-btn,
.row-btn {
  background: transparent;
  transition: border-color 0.15s ease, background-color 0.15s ease;
}

/* Hover fill comes from the shared .clickable-row utility (style.css) —
   same color used for every clickable row/card across Threats/Traffic, so
   this modal's filter affordances read the same way. .active stays a
   distinct, persistent "currently filtered on this" indicator (border +
   tint), not a hover state. */
.kpi-btn.active,
.row-btn.active {
  border-color: var(--tblr-primary) !important;
  background: rgba(var(--tblr-primary-rgb), 0.08);
}

.row-btn {
  border-left: none !important;
  border-right: none !important;
  border-top: none !important;
  border-radius: 0;
  text-align: left;
}

@media (max-width: 992px) {
  .traffic-modal-backdrop {
    padding: 0;
  }

  .traffic-modal {
    width: 100vw;
    max-height: 100dvh;
    height: 100dvh;
    border-radius: 0;
  }

  .traffic-modal-body {
    padding: 0.75rem;
  }

  .domain-path,
  .domain-ua {
    max-width: 12rem !important;
  }
}

/* The log list is its own scroll box on a desktop only: on a phone the dialog scrolls. */
@media (min-width: 768px) {
  .domain-logs {
    max-height: 360px;
  }
}
</style>
