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
            :class="{ 'opacity-60': isAllPaused(row) }"
            role="row"
          >
            <td
              class="flex-fill overflow-hidden"
              role="cell"
            >
              <div>
                <router-link
                  :to="monitoringRowLink(row)"
                  class="fw-semibold text-decoration-none text-break d-inline-block py-1 py-md-0"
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
              <div
                v-if="row.npmProxyHostId"
                class="d-flex flex-wrap gap-1 mt-1"
              >
                <span class="badge bg-azure-lt text-azure">NPM</span>
                <span
                  v-for="domain in row.domains.slice(1)"
                  :key="domain"
                  class="badge bg-secondary-lt text-secondary mw-100 text-truncate"
                  :title="domain"
                >{{ domain }}</span>
              </div>
              <div
                class="d-md-none d-flex flex-wrap align-items-center column-gap-2 small text-secondary"
                data-test="phone-figures"
              >
                <span>
                  <template v-if="row.probe">
                    <span :class="['badge', probeBadge(row.probe)]">{{ probeStatusLabel(row.probe) }}</span>
                  </template>
                  <!-- Without a probe, the certificate is the state of the row. -->
                  <span
                    v-else-if="row.cert"
                    :class="['badge', certBadge(row.cert)]"
                    data-test="cert-state"
                  >{{ certLabel(row.cert) }}</span>
                </span>
                <template v-if="row.probe">
                  <span
                    v-if="row.probe.enabled && row.probe.last_latency_ms != null"
                    :title="t('monitoring.latencyColumn')"
                  >{{ row.probe.last_latency_ms }} ms</span>
                  <span v-if="row.probe.enabled && probeStats[row.probe.id]">{{ t('monitoring.uptime24hShort') }} {{ probeStats[row.probe.id].uptime_percent.toFixed(1) }}%</span>
                  <span v-if="row.cert">{{ t('monitoring.sslColumn') }} {{ certLabel(row.cert) }}</span>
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
                v-if="row.probe?.enabled && probeHistory[row.probe.id]?.length"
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
              <template v-if="row.probe?.enabled && probeStats[row.probe.id]">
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
                :class="['badge', certBadge(row.cert)]"
              >
                {{ certLabel(row.cert) }}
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
                v-if="lastCheckedAt(row)"
                :date="lastCheckedAt(row)!"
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
                collapse
                :actions="rowActions(row)"
                :name="row.name"
              />
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <!-- The availability figures come below: a phone asks before loading more. -->
    <ListFooter
      v-bind="footer"
      manual
      @select="emit('selectPage', $event)"
      @more="emit('more')"
    />
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { IconRefresh, IconPencil, IconTrash } from '@tabler/icons-vue'
import RelativeTime from '../RelativeTime.vue'
import ListFooter from '../../shared/ui/ListFooter.vue'
import SortableHeader from '../common/SortableHeader.vue'
import PhoneListHeader from '../../shared/ui/PhoneListHeader.vue'
import RowActions, { type RowAction } from '../../shared/ui/RowActions.vue'
import { formatDateTime } from '../../utils/formatters'
import { monitoringRowLink, type MonitoringRow } from '../../utils/monitoringRows'
import type { ListFooterState } from '../../composables/usePagination'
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
  footer: ListFooterState
  filteredCount: number
  probeBadge: (p: UptimeProbe) => string
  probeStatusLabel: (p: UptimeProbe) => string
  uptimeBadgeClass: (pct: number) => string
  certLabel: (c: SSLCertificate) => string
  certBadge: (c: SSLCertificate) => string
}>(), {
  downSince: () => ({}),
})

const emit = defineEmits<{
  (e: 'toggleSort', col: SortCol): void
  (e: 'selectPage', page: number): void
  (e: 'more'): void
  (e: 'check', row: MonitoringRow): void
  (e: 'editProbe', probe: UptimeProbe): void
  (e: 'deleteProbe', probe: UptimeProbe): void
  (e: 'editCert', cert: SSLCertificate): void
  (e: 'deleteCert', cert: SSLCertificate): void
}>()

const { t } = useI18n()

/** Everything the row has is switched off. */
function isAllPaused({ probe, cert }: MonitoringRow): boolean {
  return !probe?.enabled && !cert?.enabled
}

// The check of what is still watched comes first: a switched-off one keeps an old date.
function lastCheckedAt({ probe, cert }: MonitoringRow): string | undefined {
  const active = (probe?.enabled && probe.last_checked_at) || (cert?.enabled && cert.last_checked_at)
  return active || probe?.last_checked_at || cert?.last_checked_at || undefined
}

function rowActions(row: MonitoringRow): RowAction[] {
  const { probes, certs } = row
  const actions: RowAction[] = [{
    key: 'check',
    label: t('monitoring.verifyButton'),
    icon: IconRefresh,
    primary: true,
    disabled: probes.some((p) => p.id === props.checkingProbeId) || certs.some((c) => c.id === props.checkingCertId),
    run: () => emit('check', row),
  }]
  // With several domains, each action says which one it is about.
  const named = (label: string, several: boolean, domain?: string) => (several && domain ? `${label} · ${domain}` : label)
  for (const probe of probes) {
    const several = probes.length > 1
    actions.push(
      { key: `edit-probe-${probe.id}`, label: named(t('monitoring.editProbeTooltip'), several, probe.npm_domain), icon: IconPencil, run: () => emit('editProbe', probe) },
      { key: `delete-probe-${probe.id}`, label: named(t('monitoring.deleteProbeTooltip'), several, probe.npm_domain), icon: IconTrash, tone: 'danger', run: () => emit('deleteProbe', probe) },
    )
  }
  for (const cert of certs) {
    const several = certs.length > 1
    actions.push(
      { key: `edit-cert-${cert.id}`, label: named(t('monitoring.editCertTooltip'), several, cert.npm_domain), icon: IconPencil, run: () => emit('editCert', cert) },
      { key: `delete-cert-${cert.id}`, label: named(t('monitoring.deleteCertTooltip'), several, cert.npm_domain), icon: IconTrash, tone: 'danger', run: () => emit('deleteCert', cert) },
    )
  }
  return actions
}
</script>
