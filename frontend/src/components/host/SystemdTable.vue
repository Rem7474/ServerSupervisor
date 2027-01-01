<template>
  <div
    v-if="services.length"
    :class="['table-responsive', { 'scroll-table': !inPanel }]"
  >
    <table class="table table-vcenter table-striped card-table">
      <thead class="sticky-md-top">
        <tr>
          <th>
            <SortableHeader
              label="Service"
              :active="sortKey === 'name'"
              :direction="sortDir"
              @toggle="toggleSort('name')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('host.stateColumn')"
              :active="sortKey === 'active_state'"
              :direction="sortDir"
              @toggle="toggleSort('active_state')"
            />
          </th>
          <th>
            <SortableHeader
              :label="t('host.modeColumn')"
              :active="sortKey === 'sub_state'"
              :direction="sortDir"
              @toggle="toggleSort('sub_state')"
            />
          </th>
          <th>
            <SortableHeader
              label="Description"
              :active="sortKey === 'description'"
              :direction="sortDir"
              @toggle="toggleSort('description')"
            />
          </th>
          <th v-if="!readonly">
            Actions
          </th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="svc in pagedServices"
          :key="svc.name"
        >
          <td class="font-monospace small">
            {{ svc.name }}
          </td>
          <td>
            <span :class="stateClass(svc.active_state)">{{ svc.active_state }}</span>
          </td>
          <td class="text-secondary small">
            {{ svc.sub_state }}
          </td>
          <td
            class="td-truncate text-secondary small text-truncate"
            :title="svc.description"
          >
            {{ svc.description || '—' }}
          </td>
          <td
            v-if="!readonly"
            class="text-nowrap"
          >
            <div class="d-flex align-items-center gap-1">
              <button
                v-if="svc.active_state !== 'active'"
                type="button"
                :disabled="!!actionPending[svc.name]"
                class="btn btn-icon btn-sm btn-ghost-success"
                :title="t('host.startTooltip')"
                :aria-label="t('host.startServiceAriaLabel')"
                @click="$emit('action', svc.name, 'start')"
              >
                <span
                  v-if="actionPending[svc.name] === 'start'"
                  class="spinner-border spinner-border-sm"
                />
                <IconPlayerPlay
                  v-else
                  :size="16"
                  class="icon icon-sm"
                />
              </button>
              <button
                v-if="svc.active_state === 'active'"
                type="button"
                :disabled="!!actionPending[svc.name]"
                class="btn btn-icon btn-sm btn-ghost-danger"
                :title="t('host.stopTooltip')"
                :aria-label="t('host.stopServiceAriaLabel')"
                @click="$emit('action', svc.name, 'stop')"
              >
                <span
                  v-if="actionPending[svc.name] === 'stop'"
                  class="spinner-border spinner-border-sm"
                />
                <IconPlayerStop
                  v-else
                  :size="16"
                  class="icon icon-sm"
                />
              </button>
              <button
                type="button"
                :disabled="!!actionPending[svc.name]"
                class="btn btn-icon btn-sm btn-ghost-warning"
                :title="t('host.restartTooltip')"
                :aria-label="t('host.restartServiceAriaLabel')"
                @click="$emit('action', svc.name, 'restart')"
              >
                <span
                  v-if="actionPending[svc.name] === 'restart'"
                  class="spinner-border spinner-border-sm"
                />
                <IconRefresh
                  v-else
                  :size="16"
                  class="icon icon-sm"
                />
              </button>
              <button
                type="button"
                :disabled="!!actionPending[svc.name]"
                class="btn btn-icon btn-sm btn-ghost-secondary"
                :title="t('host.statusTooltip')"
                :aria-label="t('host.viewServiceStatusAriaLabel')"
                @click="$emit('action', svc.name, 'status')"
              >
                <span
                  v-if="actionPending[svc.name] === 'status'"
                  class="spinner-border spinner-border-sm"
                />
                <IconTerminal2
                  v-else
                  :size="16"
                  class="icon icon-sm"
                />
              </button>
            </div>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
  <div
    v-else
    class="text-secondary small"
  >
    {{ t('host.noServices') }}
  </div>
  <ListFooter
    v-bind="footer"
    class="px-0 bg-transparent"
    @select="setPage"
    @more="nextPage"
  />
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { IconPlayerPlay, IconPlayerStop, IconRefresh, IconTerminal2 } from '@tabler/icons-vue'
import SortableHeader from '../common/SortableHeader.vue'
import ListFooter from '../../shared/ui/ListFooter.vue'
import { usePagination } from '../../composables/usePagination'
import { useTableSort } from '../../composables/useTableSort'

const { t } = useI18n()

export interface SystemdService {
  name: string
  active_state?: string
  sub_state?: string
  description?: string
}

const props = withDefaults(defineProps<{
  services: SystemdService[]
  // Hides the Actions column entirely — used when rendering a past command's
  // output (CommandLogPanel.vue) rather than the live host-detail panel,
  // where start/stop/restart wouldn't make sense against a historical log.
  readonly?: boolean
  // Inside the console panel, which is already the scroll box.
  inPanel?: boolean
  actionPending?: Record<string, string | null>
}>(), {
  readonly: false,
  actionPending: () => ({}),
})

const { sortKey, sortDir, toggleSort, sortedItems: sortedServices } = useTableSort(
  () => props.services,
  null,
  {
    name: (s) => s.name,
    active_state: (s) => s.active_state ?? '',
    sub_state: (s) => s.sub_state ?? '',
    description: (s) => s.description ?? '',
  },
)

const { pagedItems: pagedServices, footer, setPage, nextPage } = usePagination({
  items: sortedServices,
  pageSize: 25,
  allFromTablet: true,
  resetOn: [sortKey, sortDir],
})

defineEmits<{
  (e: 'action', serviceName: string, action: 'start' | 'stop' | 'restart' | 'status'): void
}>()

function stateClass(state: string | undefined): string {
  if (state === 'active') return 'badge bg-success-lt text-success'
  if (state === 'failed') return 'badge bg-danger-lt text-danger'
  if (state === 'activating' || state === 'deactivating') return 'badge bg-warning-lt text-warning'
  return 'badge bg-secondary-lt text-secondary'
}
</script>
