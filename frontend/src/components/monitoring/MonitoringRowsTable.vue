<template>
  <div class="card">
    <PhoneListHeader :label="t('monitoring.trackerCount', { count: filteredCount }, filteredCount)" />
    <div class="table-responsive scroll-table">
      <table
        class="table table-vcenter card-table table-mobile-md"
        role="table"
      >
        <thead class="sticky-md-top">
          <tr>
            <th>
              <SortableHeader
                :label="t('monitoring.nameTargetColumn')"
                :active="sort.col === 'name'"
                :direction="sort.dir"
                @toggle="emit('toggleSort', 'name')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('monitoring.statusColumn')"
                :active="sort.col === 'status'"
                :direction="sort.dir"
                @toggle="emit('toggleSort', 'status')"
              />
            </th>
            <th>{{ t('monitoring.availabilityColumn') }}</th>
            <th>
              <SortableHeader
                :label="t('monitoring.uptime24hColumn')"
                :active="sort.col === 'uptime'"
                :direction="sort.dir"
                @toggle="emit('toggleSort', 'uptime')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('monitoring.sslColumn')"
                :active="sort.col === 'ssl_days'"
                :direction="sort.dir"
                @toggle="emit('toggleSort', 'ssl_days')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('monitoring.lastCheckedColumn')"
                :active="sort.col === 'last_checked'"
                :direction="sort.dir"
                @toggle="emit('toggleSort', 'last_checked')"
              />
            </th>
            <th />
          </tr>
        </thead>
        <tbody role="rowgroup">
          <tr
            v-for="row in rows"
            :key="row.id"
            class="flex-row"
            :class="{ 'opacity-60': row.probe && !row.probe.enabled }"
            role="row"
          >
            <td
              class="flex-fill overflow-hidden"
              role="cell"
            >
              <div>
                <router-link
                  :to="monitoringRowLink(row)"
                  class="fw-semibold text-decoration-none text-break"
                >
                  {{ row.name }}
                </router-link>
              </div>
              <div
                v-if="row.probe"
                class="text-secondary small text-break"
              >
                <code>{{ row.probe.target }}</code>
              </div>
              <div
                v-else-if="row.cert"
                class="text-secondary small text-break"
              >
                <code>{{ row.cert.host }}:{{ row.cert.port }}</code>
              </div>
              <span
                v-if="row.npmProxyHostId"
                class="badge bg-azure-lt text-azure mt-1"
              >NPM</span>
              <div
                class="d-md-none d-flex flex-wrap align-items-center column-gap-2 small text-secondary"
                data-test="phone-figures"
              >
                <span>
                  <template v-if="row.probe">
                    <span :class="['badge', probeBadge(row.probe)]">{{ probeStatusLabel(row.probe) }}</span>
                    <span
                      v-if="!row.probe.enabled"
                      class="badge bg-secondary-lt text-secondary ms-1"
                    >{{ t('monitoring.probeDisabledBadge') }}</span>
                  </template>
                  <!-- Without a probe, the certificate is the state of the row. -->
                  <span
                    v-else-if="row.cert"
                    :class="['badge', daysBadge(row.cert.days_remaining)]"
                    data-test="cert-state"
                  >{{ daysLabel(row.cert.days_remaining) }}</span>
                </span>
                <template v-if="row.probe">
                  <span
                    v-if="row.probe.last_latency_ms != null"
                    :title="t('monitoring.latencyColumn')"
                  >{{ row.probe.last_latency_ms }} ms</span>
                  <span v-if="probeStats[row.probe.id]">{{ t('monitoring.uptime24hShort') }} {{ probeStats[row.probe.id].uptime_percent.toFixed(1) }}%</span>
                  <span v-if="row.cert">{{ t('monitoring.sslColumn') }} {{ daysLabel(row.cert.days_remaining) }}</span>
                </template>
              </div>
              <!-- A card keeps the last check out of sight: say since when it is down. -->
              <div
                v-if="row.probe?.last_status === 'down' && row.probe.enabled && downSince[row.probe.id]"
                class="small text-danger d-md-none"
                data-test="down-since"
              >
                {{ t('monitoring.downSince', { date: formatDateTime(downSince[row.probe.id]) }) }}
              </div>
            </td>
            <td
              class="d-none d-md-table-cell"
              role="cell"
            >
              <template v-if="row.probe">
                <span :class="['badge', probeBadge(row.probe)]">
                  {{ probeStatusLabel(row.probe) }}
                </span>
                <span
                  v-if="!row.probe.enabled"
                  class="badge bg-secondary-lt text-secondary ms-1"
                >{{ t('monitoring.probeDisabledBadge') }}</span>
              </template>
              <span
                v-else
                class="text-secondary small"
              >—</span>
            </td>
            <td
              class="d-none d-md-table-cell"
              role="cell"
            >
              <div
                v-if="row.probe && probeHistory[row.probe.id]?.length"
                class="tracking"
              >
                <div
                  v-for="tick in probeHistory[row.probe.id]"
                  :key="tick.id"
                  class="tracking-block"
                  :class="tick.success ? 'bg-success' : 'bg-danger'"
                  :title="`${formatDateTime(tick.checked_at)} — ${tick.success ? t('monitoring.tickOkLabel') : t('monitoring.tickKoLabel')}`"
                />
              </div>
              <span
                v-else
                class="text-secondary small"
              >—</span>
            </td>
            <td
              class="d-none d-md-table-cell"
              :data-label="t('monitoring.uptime24hColumn')"
              role="cell"
            >
              <template v-if="row.probe && probeStats[row.probe.id]">
                <span :class="['badge', uptimeBadgeClass(probeStats[row.probe.id].uptime_percent)]">
                  {{ probeStats[row.probe.id].uptime_percent.toFixed(1) }}%
                </span>
              </template>
              <span
                v-else
                class="text-secondary small"
              >—</span>
            </td>
            <td
              class="d-none d-md-table-cell"
              data-label="SSL"
              role="cell"
            >
              <span
                v-if="row.cert"
                :class="['badge', daysBadge(row.cert.days_remaining)]"
              >
                {{ daysLabel(row.cert.days_remaining) }}
              </span>
              <span
                v-else
                class="text-secondary small"
              >—</span>
            </td>
            <td
              class="text-secondary small d-none d-md-table-cell"
              :data-label="t('monitoring.lastCheckedColumn')"
              role="cell"
            >
              <RelativeTime
                v-if="row.probe?.last_checked_at || row.cert?.last_checked_at"
                :date="(row.probe?.last_checked_at || row.cert?.last_checked_at) as string"
              />
              <span
                v-else
                class="text-secondary"
              >{{ t('monitoring.neverLabel') }}</span>
            </td>
            <td
              :class="isAdmin ? '' : 'd-none d-md-table-cell'"
              role="cell"
            >
              <RowActions
                v-if="isAdmin"
                class="gap-md-0"
                :actions="rowActions(row)"
                :name="row.name"
              />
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
        {{ t('monitoring.paginationRangeLabel', { start: (page - 1) * pageSize + 1, end: Math.min(page * pageSize, filteredCount), total: filteredCount }) }}
      </div>
      <PaginationNav
        :current-page="page"
        :total-pages="totalPages"
        @select="emit('selectPage', $event)"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { IconPencil, IconTrash } from '@tabler/icons-vue'
import RelativeTime from '../RelativeTime.vue'
import PaginationNav from '../PaginationNav.vue'
import SortableHeader from '../common/SortableHeader.vue'
import PhoneListHeader from '../../shared/ui/PhoneListHeader.vue'
import RowActions, { type RowAction } from '../../shared/ui/RowActions.vue'
import { formatDateTime } from '../../utils/formatters'
import { monitoringRowLink, type MonitoringRow } from '../../utils/monitoringRows'
import type { SSLCertificate } from '../../types/ssl'
import type { UptimeProbe } from '../../types/uptime'

type SortCol = 'name' | 'status' | 'uptime' | 'ssl_days' | 'last_checked'

const props = withDefaults(defineProps<{
  rows: MonitoringRow[]
  sort: { col: string; dir: 'asc' | 'desc' }
  probeStats: Record<string, { uptime_percent: number }>
  probeHistory: Record<string, { id: string | number; checked_at: string; success: boolean }[]>
  checkingProbeId: string | null
  checkingCertId: string | null
  // Start of the ongoing outage of each probe that is down.
  downSince?: Record<string, string>
  isAdmin: boolean
  page: number
  totalPages: number
  pageSize: number
  filteredCount: number
  probeBadge: (p: UptimeProbe) => string
  probeStatusLabel: (p: UptimeProbe) => string
  uptimeBadgeClass: (pct: number) => string
  daysLabel: (d: number | null | undefined) => string
  daysBadge: (d: number | null | undefined) => string
}>(), {
  downSince: () => ({}),
})

const emit = defineEmits<{
  (e: 'toggleSort', col: SortCol): void
  (e: 'selectPage', page: number): void
  (e: 'check', row: MonitoringRow): void
  (e: 'editProbe', probe: UptimeProbe): void
  (e: 'deleteProbe', probe: UptimeProbe): void
  (e: 'editCert', cert: SSLCertificate): void
  (e: 'deleteCert', cert: SSLCertificate): void
}>()

const { t } = useI18n()

// "Check now" is a button with its text only, on every screen.
const NoIcon = () => null

function rowActions(row: MonitoringRow): RowAction[] {
  const { probe, cert } = row
  // From 768 px a margin keeps the probe and certificate buttons in their own groups.
  const actions: RowAction[] = [{
    key: 'check',
    label: t('monitoring.verifyButton'),
    text: t('monitoring.verifyButton'),
    icon: NoIcon,
    button: 'me-2',
    primary: true,
    disabled: props.checkingProbeId === probe?.id || props.checkingCertId === cert?.id,
    run: () => emit('check', row),
  }]
  if (probe) {
    actions.push(
      { key: 'edit-probe', label: t('monitoring.editProbeTooltip'), icon: IconPencil, run: () => emit('editProbe', probe) },
      { key: 'delete-probe', label: t('monitoring.deleteProbeTooltip'), icon: IconTrash, tone: 'danger', button: cert ? 'btn-ghost-danger me-2' : undefined, run: () => emit('deleteProbe', probe) },
    )
  }
  if (cert) {
    actions.push(
      { key: 'edit-cert', label: t('monitoring.editCertTooltip'), icon: IconPencil, run: () => emit('editCert', cert) },
      { key: 'delete-cert', label: t('monitoring.deleteCertTooltip'), icon: IconTrash, tone: 'danger', run: () => emit('deleteCert', cert) },
    )
  }
  return actions
}
</script>
