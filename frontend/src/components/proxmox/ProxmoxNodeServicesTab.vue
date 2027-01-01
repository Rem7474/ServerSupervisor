<template>
  <div>
    <div class="card-header d-flex align-items-center gap-2 flex-wrap">
      <div class="btn-group btn-group-sm">
        <button
          type="button"
          :class="filter === 'active' ? 'btn btn-primary' : 'btn'"
          @click="filter = 'active'"
        >
          {{ t('proxmox.activeFilterLabel') }}
        </button>
        <button
          type="button"
          :class="filter === 'all' ? 'btn btn-primary' : 'btn'"
          @click="filter = 'all'"
        >
          {{ t('proxmox.allLabel') }}
        </button>
      </div>
      <button
        type="button"
        class="btn btn-sm ms-2"
        :disabled="loading"
        @click="emit('refresh')"
      >
        <span
          v-if="loading"
          class="spinner-border spinner-border-sm me-1"
        />
        <IconRefresh
          v-else
          :size="16"
          class="icon icon-sm me-1"
        />
        {{ loading ? t('proxmox.loadingLabel') : t('proxmox.refreshButton') }}
      </button>
      <span
        v-if="actionMsg"
        :class="['small ms-2', actionOk ? 'text-success' : 'text-danger']"
      >{{ actionMsg }}</span>
    </div>
    <div
      v-if="error"
      class="card-body pb-0"
    >
      <div class="alert alert-danger mb-0">
        {{ error }}
      </div>
    </div>
    <div
      v-if="loading && !services.length"
      class="card-body"
    >
      <LoadingSkeleton
        variant="table"
        :lines="4"
      />
    </div>
    <div
      v-if="!services.length && !loading && !error"
      class="card-body"
    >
      <div class="text-secondary small">
        {{ t('proxmox.clickRefreshHint') }}
      </div>
    </div>
    <PhoneListHeader
      v-if="filteredServices.length"
      :label="t('proxmox.serviceCount', { count: filteredServices.length }, filteredServices.length)"
    >
      <SortSelect
        v-model:sort-key="sortKey"
        v-model:direction="sortDir"
        class="btn-sm"
        :options="sortOptions"
      />
    </PhoneListHeader>
    <div
      v-if="filteredServices.length"
      class="table-responsive scroll-table"
    >
      <table
        class="table table-vcenter table-striped card-table table-mobile-md"
        role="table"
      >
        <thead class="sticky-md-top">
          <tr>
            <th>
              <SortableHeader
                :label="t('proxmox.serviceColumn')"
                :active="sortKey === 'name'"
                :direction="sortDir"
                @toggle="toggleSort('name')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('proxmox.stateColumn')"
                :active="sortKey === 'activeState'"
                :direction="sortDir"
                @toggle="toggleSort('activeState')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('proxmox.subStateColumn')"
                :active="sortKey === 'subState'"
                :direction="sortDir"
                @toggle="toggleSort('subState')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('proxmox.startupColumn')"
                :active="sortKey === 'unitState'"
                :direction="sortDir"
                @toggle="toggleSort('unitState')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('proxmox.descriptionColumn')"
                :active="sortKey === 'desc'"
                :direction="sortDir"
                @toggle="toggleSort('desc')"
              />
            </th>
            <th v-if="can('proxmox.nodes')">
              {{ t('proxmox.actionsColumn') }}
            </th>
          </tr>
        </thead>
        <tbody role="rowgroup">
          <tr
            v-for="svc in pagedServices"
            :key="svc.name"
            class="flex-row"
            role="row"
          >
            <td
              class="font-monospace small fw-medium flex-fill overflow-hidden"
              role="cell"
            >
              <div class="d-flex align-items-center gap-2">
                <span
                  class="me-auto"
                  :class="{ 'text-break': isPhone }"
                >{{ svc.name }}</span>
                <span
                  class="d-md-none flex-shrink-0"
                  :class="svcStateClass(svc['active-state'])"
                >{{ svc['active-state'] || svc.state }}</span>
              </div>
              <div class="d-md-none fw-normal text-secondary text-truncate">
                {{ [svc['sub-state'], svc['unit-state']].filter(Boolean).join(' · ') }}
              </div>
              <div
                v-if="svc.desc"
                class="d-md-none font-sans-serif fw-normal text-secondary text-break"
              >
                {{ svc.desc }}
              </div>
            </td>
            <td
              class="d-none d-md-table-cell"
              role="cell"
            >
              <span :class="svcStateClass(svc['active-state'])">{{ svc['active-state'] || svc.state }}</span>
            </td>
            <td
              class="text-secondary small d-none d-md-table-cell"
              role="cell"
            >
              {{ svc['sub-state'] || '—' }}
            </td>
            <td
              class="text-secondary small d-none d-md-table-cell"
              role="cell"
            >
              {{ svc['unit-state'] || '—' }}
            </td>
            <td
              role="cell"
              class="text-secondary small text-break d-none d-md-table-cell"
              :title="svc.desc"
            >
              {{ svc.desc || '—' }}
            </td>
            <td
              v-if="can('proxmox.nodes')"
              class="text-nowrap"
              role="cell"
            >
              <!-- inline from 768 px: the buttons stay on the left of their column -->
              <div class="d-md-inline-block">
                <RowActions
                  :actions="serviceActions(svc)"
                  :name="svc.name"
                />
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <ListFooter
      v-bind="footer"
      manual
      @select="setPage"
      @more="nextPage"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconPlayerPlay, IconPlayerStop, IconRefresh, IconReload } from '@tabler/icons-vue'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import SortableHeader from '../common/SortableHeader.vue'
import PhoneListHeader from '../../shared/ui/PhoneListHeader.vue'
import SortSelect from '../../shared/ui/SortSelect.vue'
import RowActions, { type RowAction } from '../../shared/ui/RowActions.vue'
import { useMediaQuery } from '../../composables/useMediaQuery'
import { useTableSort } from '../../composables/useTableSort'
import ListFooter from '../../shared/ui/ListFooter.vue'
import { usePagination } from '../../composables/usePagination'
import { can } from '../../shared/auth'

const { t } = useI18n()
const isPhone = useMediaQuery('(max-width: 767.98px)')

interface Service {
  name: string
  state?: string
  'active-state'?: string
  desc?: string
  [key: string]: unknown
}

const props = defineProps<{
  services: Service[]
  loading?: boolean
  error?: string
  actionMsg?: string
  actionOk?: boolean
  actionLoading?: Record<string, string | null>
}>()

const emit = defineEmits<{
  (e: 'refresh'): void
  (e: 'action', payload: { name: string; action: string }): void
}>()

const filter = ref<'active' | 'all'>('active')

const filteredServices = computed(() => {
  if (filter.value === 'all') return props.services
  return props.services.filter((s) => s['active-state'] === 'active' || s.state === 'running')
})

const { sortKey, sortDir, toggleSort, sortedItems: sortedServices } = useTableSort(
  () => filteredServices.value,
  'name',
  {
    name: (s) => s.name,
    activeState: (s) => s['active-state'] || s.state || '',
    subState: (s) => String(s['sub-state'] ?? ''),
    unitState: (s) => String(s['unit-state'] ?? ''),
    desc: (s) => s.desc ?? '',
  },
)

const { pagedItems: pagedServices, footer, setPage, nextPage } = usePagination({
  items: sortedServices,
  pageSize: 25,
  allFromTablet: true,
  resetOn: [filter, sortKey, sortDir],
})

const sortOptions = computed(() => [
  { key: 'name' as const, label: t('proxmox.serviceColumn') },
  { key: 'activeState' as const, label: t('proxmox.stateColumn') },
  { key: 'subState' as const, label: t('proxmox.subStateColumn') },
  { key: 'unitState' as const, label: t('proxmox.startupColumn') },
])

function serviceActions(svc: Service): RowAction[] {
  const pending = props.actionLoading?.[svc.name]
  const action = (key: 'start' | 'stop' | 'restart' | 'reload', icon: RowAction['icon'], tone: RowAction['tone']): RowAction => ({
    key,
    label: t(`proxmox.${key}Tooltip`),
    ariaLabel: t(`proxmox.${key}AriaLabel`),
    icon,
    tone,
    disabled: Boolean(pending),
    loading: pending === key,
    run: () => emit('action', { name: svc.name, action: key }),
  })
  return [
    svc['active-state'] === 'active'
      ? action('stop', IconPlayerStop, 'danger')
      : action('start', IconPlayerPlay, 'success'),
    action('restart', IconRefresh, 'warning'),
    action('reload', IconReload, 'secondary'),
  ]
}

function svcStateClass(state?: string): string {
  if (state === 'active') return 'badge bg-success-lt text-success'
  if (state === 'failed') return 'badge bg-danger-lt text-danger'
  if (state === 'activating' || state === 'deactivating') return 'badge bg-warning-lt text-warning'
  return 'badge bg-secondary-lt text-secondary'
}
</script>
