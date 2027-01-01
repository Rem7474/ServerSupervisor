<template>
  <PhoneListHeader
    v-if="guests.length"
    :label="t(kind === 'vm' ? 'proxmox.vmCount' : 'proxmox.lxcCount', { count: guests.length }, guests.length)"
  >
    <SortSelect
      v-model:sort-key="sortKey"
      v-model:direction="sortDir"
      class="btn-sm"
      :options="sortOptions"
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
              :label="idLabel"
              :active="sortKey === 'vmid'"
              :direction="sortDir"
              @toggle="toggleSort('vmid')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('proxmox.nameColumn')"
              :active="sortKey === 'name'"
              :direction="sortDir"
              @toggle="toggleSort('name')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('proxmox.statusColumn')"
              :active="sortKey === 'status'"
              :direction="sortDir"
              @toggle="toggleSort('status')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('proxmox.ipColumn')"
              :active="sortKey === 'ip'"
              :direction="sortDir"
              @toggle="toggleSort('ip')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('proxmox.domainsColumn')"
              :active="sortKey === 'domains'"
              :direction="sortDir"
              @toggle="toggleSort('domains')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('proxmox.cpuColumn')"
              :active="sortKey === 'cpu_used'"
              :direction="sortDir"
              @toggle="toggleSort('cpu_used')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('proxmox.ramColumn')"
              :active="sortKey === 'mem_used'"
              :direction="sortDir"
              @toggle="toggleSort('mem_used')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('proxmox.diskColumn')"
              :active="sortKey === 'disk_used'"
              :direction="sortDir"
              @toggle="toggleSort('disk_used')"
            />
          </th>
          <th v-if="showActionsCol" />
        </tr>
      </thead>
      <tbody role="rowgroup">
        <tr v-if="sortedGuests.length === 0">
          <td :colspan="colspan">
            <EmptyState :title="emptyText" />
          </td>
        </tr>
        <tr
          v-for="g in sortedGuests"
          :key="g.id"
          class="flex-row"
          role="row"
        >
          <td
            class="text-muted d-none d-md-table-cell"
            role="cell"
          >
            {{ g.vmid }}
          </td>
          <td
            class="fw-medium flex-fill overflow-hidden"
            role="cell"
          >
            <div class="d-flex align-items-center gap-2">
              <router-link
                :to="`/proxmox/guests/${g.id}?nodeId=${nodeId}`"
                class="text-decoration-none me-auto"
                :class="{ 'text-truncate': isPhone }"
              >
                {{ g.name || '—' }}
              </router-link>
              <span
                class="d-md-none flex-shrink-0"
                :class="getEntityStateClass(g.status)"
              >{{ getEntityStateLabel(g.status) }}</span>
            </div>
            <div class="d-md-none small fw-normal text-secondary text-truncate">
              {{ [kind === 'vm' ? 'VM' : 'LXC', g.vmid, guestPrimaryIp(g)].filter(Boolean).join(' · ') }}
            </div>
            <div class="d-md-none small fw-normal d-flex flex-wrap column-gap-3">
              <span>
                <span class="text-secondary">{{ t('proxmox.cpuColumn') }}</span>
                <span
                  class="ms-1"
                  :class="getMetricColorClass(g.cpu_usage * 100)"
                >{{ (g.cpu_usage * 100).toFixed(1) }}%</span>
              </span>
              <span v-if="ramPct(g) != null">
                <span class="text-secondary">{{ t('proxmox.ramColumn') }}</span>
                <span
                  class="ms-1"
                  :class="getMetricColorClass(ramPct(g))"
                >{{ ramPct(g)!.toFixed(1) }}%</span>
              </span>
            </div>
          </td>
          <td
            class="d-none d-md-table-cell"
            role="cell"
          >
            <span :class="getEntityStateClass(g.status)">{{ getEntityStateLabel(g.status) }}</span>
          </td>
          <td
            class="d-none d-md-table-cell"
            role="cell"
          >
            <span
              v-if="guestNetworksLoading"
              class="text-muted small"
            >…</span>
            <span
              v-else-if="guestPrimaryIp(g)"
              class="small"
            >{{ guestPrimaryIp(g) }}</span>
            <span
              v-else
              class="text-muted"
            >—</span>
          </td>
          <td
            class="d-none d-md-table-cell"
            role="cell"
          >
            <span
              v-if="guestExposureLoading"
              class="text-muted small"
            >…</span>
            <router-link
              v-else-if="guestDomains(g).length"
              :to="`/proxmox/guests/${g.id}?nodeId=${nodeId}`"
              class="text-decoration-none"
              :title="guestDomains(g).join(', ')"
            >
              <span
                v-for="name in guestDomains(g).slice(0, 2)"
                :key="name"
                class="badge bg-azure-lt text-azure me-1 font-monospace text-break text-wrap"
              >{{ name }}</span>
              <span
                v-if="guestDomains(g).length > 2"
                class="badge bg-secondary-lt text-secondary"
              >+{{ guestDomains(g).length - 2 }}</span>
            </router-link>
            <span
              v-else
              class="text-muted"
            >—</span>
          </td>
          <td
            class="d-none d-md-table-cell"
            role="cell"
          >
            <span :class="getMetricColorClass(g.cpu_usage * 100)">{{ (g.cpu_usage * 100).toFixed(1) }}%</span>
          </td>
          <td
            class="d-none d-md-table-cell"
            role="cell"
          >
            <span
              v-if="ramPct(g) != null"
              :class="getMetricColorClass(ramPct(g))"
            >{{ ramPct(g)!.toFixed(1) }}%</span>
            <span
              v-else
              class="text-muted"
            >—</span>
          </td>
          <td
            class="d-none d-md-table-cell"
            role="cell"
          >
            <span
              v-if="diskPct(g) != null"
              :class="getMetricColorClass(diskPct(g))"
            >{{ diskPct(g)!.toFixed(1) }}%</span>
            <span
              v-else
              class="text-muted"
            >—</span>
          </td>
          <td
            v-if="showActionsCol"
            role="cell"
          >
            <RowActions
              v-if="isPhone"
              :actions="phoneActions(g)"
              :name="g.name || `#${g.vmid}`"
            />
            <div
              v-else
              class="d-flex align-items-center gap-1 flex-wrap"
            >
              <template v-if="can('proxmox.guests')">
                <button
                  v-if="g.status === 'stopped'"
                  type="button"
                  class="btn btn-sm btn-icon btn-ghost-success"
                  :title="t('proxmox.startTooltip')"
                  :aria-label="t('proxmox.startTooltip')"
                  :disabled="actionLoadingFor(g) !== null"
                  @click="emit('guest-action', g, 'start')"
                >
                  <span
                    v-if="actionLoadingFor(g) === 'start'"
                    class="spinner-border spinner-border-sm"
                  />
                  <IconPlayerPlay
                    v-else
                    :size="16"
                  />
                </button>
                <template v-else>
                  <button
                    type="button"
                    class="btn btn-sm btn-icon btn-ghost-warning"
                    :title="t('proxmox.restartTooltip')"
                    :aria-label="t('proxmox.restartTooltip')"
                    :disabled="actionLoadingFor(g) !== null"
                    @click="emit('guest-action', g, 'reboot')"
                  >
                    <span
                      v-if="actionLoadingFor(g) === 'reboot'"
                      class="spinner-border spinner-border-sm"
                    />
                    <IconRefresh
                      v-else
                      :size="16"
                    />
                  </button>
                  <button
                    type="button"
                    class="btn btn-sm btn-icon btn-ghost-danger"
                    :title="t('proxmox.stopTooltip')"
                    :aria-label="t('proxmox.stopTooltip')"
                    :disabled="actionLoadingFor(g) !== null"
                    @click="emit('guest-action', g, 'shutdown')"
                  >
                    <span
                      v-if="actionLoadingFor(g) === 'shutdown'"
                      class="spinner-border spinner-border-sm"
                    />
                    <IconPlayerStop
                      v-else
                      :size="16"
                    />
                  </button>
                </template>
              </template>
              <button
                v-if="showMigrate && peerNodes.length > 0"
                type="button"
                class="btn btn-sm btn-ghost-secondary"
                :title="t('proxmox.migrateTooltip')"
                @click="emit('migrate', g)"
              >
                {{ t('proxmox.migrateButton') }}
              </button>
            </div>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconArrowsExchange, IconPlayerPlay, IconPlayerStop, IconRefresh } from '@tabler/icons-vue'
import SortableHeader from '../common/SortableHeader.vue'
import SortSelect from '../../shared/ui/SortSelect.vue'
import PhoneListHeader from '../../shared/ui/PhoneListHeader.vue'
import RowActions, { type RowAction } from '../../shared/ui/RowActions.vue'
import { useMediaQuery } from '../../composables/useMediaQuery'
import EmptyState from '../EmptyState.vue'
import type { GuestPowerAction } from '../../composables/useProxmoxGuestActions'
import type { ProxmoxGuest, ProxmoxNode } from '../../types/proxmox'
import { compareValues } from '../../utils/sort'
import { getEntityStateClass, getEntityStateLabel } from '../../utils/statusClasses'
import { getMetricColorClass } from '../../utils/metricColor'
import { can } from '../../shared/auth'

type Guest = ProxmoxGuest

const props = defineProps<{
  kind: 'vm' | 'lxc'
  guests: Guest[]
  guestNetworks: Record<string, any[]>
  guestNetworksLoading?: boolean
  guestExposure?: Record<string, any>
  guestExposureLoading?: boolean
  peerNodes: ProxmoxNode[]
  nodeId: string
  actionLoading?: Record<string, GuestPowerAction | undefined>
}>()

const emit = defineEmits<{
  (e: 'migrate', guest: Guest): void
  (e: 'guest-action', guest: Guest, action: GuestPowerAction): void
}>()

const { t } = useI18n()
const isPhone = useMediaQuery('(max-width: 767.98px)')

// Only a VM can be migrated from here.
const showMigrate = computed(() => props.kind === 'vm' && can('proxmox.nodes'))
const showActionsCol = computed(() => showMigrate.value || can('proxmox.guests'))
const idLabel = computed(() => (props.kind === 'vm' ? 'VMID' : 'CT ID'))
const emptyText = computed(() => (props.kind === 'vm' ? t('proxmox.noVmsText') : t('proxmox.noLxcText')))
const colspan = computed(() => (showActionsCol.value ? 9 : 8))

function actionLoadingFor(guest: Guest): GuestPowerAction | null {
  return props.actionLoading?.[guest.id] ?? null
}

function phoneActions(guest: Guest): RowAction[] {
  const loading = actionLoadingFor(guest)
  const power = (action: GuestPowerAction, label: string, icon: RowAction['icon'], tone: RowAction['tone']): RowAction => ({
    key: action,
    label,
    icon,
    tone,
    disabled: loading !== null,
    loading: loading === action,
    run: () => emit('guest-action', guest, action),
  })
  const actions: RowAction[] = []
  if (can('proxmox.guests')) {
    if (guest.status === 'stopped') {
      actions.push(power('start', t('proxmox.startTooltip'), IconPlayerPlay, 'success'))
    } else {
      actions.push(
        power('reboot', t('proxmox.restartTooltip'), IconRefresh, 'warning'),
        power('shutdown', t('proxmox.stopTooltip'), IconPlayerStop, 'danger'),
      )
    }
  }
  if (showMigrate.value && props.peerNodes.length > 0) {
    actions.push({ key: 'migrate', label: t('proxmox.migrateButton'), icon: IconArrowsExchange, run: () => emit('migrate', guest) })
  }
  return actions
}

const sortKey = ref('vmid')
const sortDir = ref<'asc' | 'desc'>('asc')

function toggleSort(key: string) {
  if (sortKey.value === key) {
    sortDir.value = sortDir.value === 'asc' ? 'desc' : 'asc'
    return
  }
  sortKey.value = key
  sortDir.value = 'asc'
}

const sortOptions = computed(() => [
  { key: 'vmid', label: idLabel.value },
  { key: 'name', label: t('proxmox.nameColumn') },
  { key: 'status', label: t('proxmox.statusColumn') },
  { key: 'cpu_used', label: t('proxmox.cpuColumn') },
  { key: 'mem_used', label: t('proxmox.ramColumn') },
])

// Only the ethX interface(s) are shown here — full interface/IP detail
// (including non-eth interfaces) lives on the guest's own detail page.
function guestPrimaryIp(guest: Guest): string {
  const ifaces = props.guestNetworks?.[guest.vmid]
  if (!Array.isArray(ifaces)) return ''
  const ethIfaces = ifaces.filter((iface) => /^eth\d+$/i.test(iface?.name ?? ''))
  for (const iface of ethIfaces) {
    const ips = Array.isArray(iface?.ips) ? iface.ips : []
    const first = ips.find((ip: string) => typeof ip === 'string' && !ip.startsWith('fe80'))
    if (first) return first.split('/')[0]
  }
  return ''
}

function ramPct(guest: Guest): number | null {
  if (!guest.mem_alloc) return null
  return ((guest.mem_usage ?? 0) / guest.mem_alloc) * 100
}

function diskPct(guest: Guest): number | null {
  if (!guest.disk_alloc) return null
  return ((guest.disk_usage ?? 0) / guest.disk_alloc) * 100
}

// Flattens the guest's NPM exposure (map keyed by vmid, see useProxmoxNode's
// guestExposure) into a flat, deduped domain-name list for display/sort. One
// exposure.domains entry is already one domain name (see HostExposedDomain).
function guestDomains(guest: Guest): string[] {
  const exposure = props.guestExposure?.[String(guest.vmid)]
  const domains = exposure?.domains
  if (!Array.isArray(domains)) return []
  const names = new Set<string>()
  for (const d of domains) {
    if (d?.domain_name) names.add(d.domain_name)
  }
  return [...names]
}

const sortedGuests = computed(() => {
  const list = [...(props.guests ?? [])]
  list.sort((a, b) => {
    switch (sortKey.value) {
      case 'vmid': return compareValues(a.vmid, b.vmid, sortDir.value)
      case 'name': return compareValues(a.name || '', b.name || '', sortDir.value)
      case 'status': return compareValues(a.status || '', b.status || '', sortDir.value)
      case 'ip': return compareValues(guestPrimaryIp(a), guestPrimaryIp(b), sortDir.value)
      case 'domains': return compareValues(guestDomains(a).length, guestDomains(b).length, sortDir.value)
      case 'cpu_used': return compareValues(a.cpu_usage, b.cpu_usage, sortDir.value)
      case 'mem_used': return compareValues(ramPct(a) ?? -1, ramPct(b) ?? -1, sortDir.value)
      case 'disk_used': return compareValues(diskPct(a) ?? -1, diskPct(b) ?? -1, sortDir.value)
      default: return 0
    }
  })
  return list
})
</script>
