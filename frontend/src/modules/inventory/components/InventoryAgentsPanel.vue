<template>
  <div class="card">
    <div class="card-header d-flex flex-wrap gap-2">
      <div class="me-auto">
        <h3 class="card-title">
          {{ t('inventory.agentsTitle') }}
        </h3>
        <div class="text-secondary small">
          {{ t('inventory.agentsHint') }}
        </div>
      </div>
      <button
        type="button"
        class="btn btn-primary"
        data-test="add-agent"
        @click="openCreate"
      >
        <IconPlus
          :size="16"
          class="icon me-1"
        />
        {{ t('inventory.addMachine') }}
      </button>
    </div>
    <div
      v-if="error"
      class="alert alert-danger m-3 mb-0"
      role="alert"
    >
      {{ error }}
    </div>
    <div
      v-if="success"
      class="alert alert-success m-3 mb-0"
      role="status"
    >
      {{ success }}
    </div>
    <div class="table-responsive">
      <table class="table table-vcenter card-table">
        <thead>
          <tr>
            <th>
              <SortableHeader
                :label="t('inventory.colMachine')"
                :active="sortKey === 'name'"
                :direction="sortDir"
                @toggle="toggleSort('name')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('inventory.colAccess')"
                :active="sortKey === 'access'"
                :direction="sortDir"
                @toggle="toggleSort('access')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('inventory.colLastSent')"
                :active="sortKey === 'last'"
                :direction="sortDir"
                @toggle="toggleSort('last')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('inventory.colAgentVersion')"
                :active="sortKey === 'version'"
                :direction="sortDir"
                @toggle="toggleSort('version')"
              />
            </th>
            <th class="text-end">
              <span class="visually-hidden">{{ t('inventory.colActions') }}</span>
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="!agents.length">
            <td colspan="5">
              <LoadingSkeleton
                v-if="loading"
                variant="table"
                :lines="4"
              />
              <EmptyState
                v-else
                :title="t('inventory.noAgents')"
              />
            </td>
          </tr>
          <tr
            v-for="a in sortedItems"
            :key="a.target_id"
            :data-test="`agent-${a.name}`"
          >
            <td>
              <span class="fw-medium text-break">{{ a.name }}</span>
              <span
                v-if="a.kind === 'standalone'"
                class="badge bg-secondary-lt text-secondary ms-2"
              >{{ t('inventory.targetKind.standalone') }}</span>
            </td>
            <td>
              <span
                class="badge"
                :class="ACCESS_CLASS[inventoryAccess(a)]"
              >{{ t(`inventory.access.${inventoryAccess(a)}`) }}</span>
            </td>
            <td>
              <template v-if="a.last_used_at">
                <div>{{ formatRelativeTime(a.last_used_at) }}</div>
                <div class="small text-secondary">
                  {{ a.last_used_ip }}
                </div>
              </template>
              <span
                v-else
                class="text-secondary"
              >{{ t('common.never') }}</span>
            </td>
            <td class="text-secondary">
              {{ a.agent_version || '—' }}
            </td>
            <td class="text-end text-nowrap">
              <button
                type="button"
                class="btn btn-icon btn-sm btn-ghost-secondary"
                :title="t('inventory.renewButton')"
                :aria-label="t('inventory.renewAria', { name: a.name })"
                @click="renew(a)"
              >
                <IconKey :size="16" />
              </button>
              <button
                v-if="inventoryAccess(a) !== 'revoked'"
                type="button"
                class="btn btn-icon btn-sm btn-ghost-danger"
                :title="t('inventory.revokeButton')"
                :aria-label="t('inventory.revokeAria', { name: a.name })"
                @click="revoke(a)"
              >
                <IconBan :size="16" />
              </button>
              <button
                v-if="a.kind === 'standalone'"
                type="button"
                class="btn btn-icon btn-sm btn-ghost-danger"
                :title="t('common.delete')"
                :aria-label="t('inventory.deleteAria', { name: a.name })"
                @click="remove(a)"
              >
                <IconTrash :size="16" />
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <InventoryTokenDialog
      v-model:name="name"
      :open="showDialog"
      :token="token"
      :saving="saving"
      :error="dialogError"
      @submit="create"
      @close="closeDialog"
    />
  </div>
</template>

<script setup lang="ts">
import { onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconBan, IconKey, IconPlus, IconTrash } from '@tabler/icons-vue'
import EmptyState from '../../../components/EmptyState.vue'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import SortableHeader from '../../../components/common/SortableHeader.vue'
import InventoryTokenDialog from './InventoryTokenDialog.vue'
import { formatRelativeTime } from '../../../composables/useDateFormatter'
import { inventoryAccess, useInventoryAgents, type InventoryAccess } from '../lib/useInventoryAgents'
import { useTableSort } from '../../../composables/useTableSort'

const ACCESS_CLASS: Record<InventoryAccess, string> = {
  active: 'bg-success-lt text-success',
  revoked: 'bg-danger-lt text-danger',
  none: 'bg-secondary-lt text-secondary',
}

const { t } = useI18n()
const {
  agents, loading, error, success, showDialog, name, token, saving, dialogError,
  load, openCreate, closeDialog, create, renew, revoke, remove,
} = useInventoryAgents()
const { sortKey, sortDir, toggleSort, sortedItems } = useTableSort(() => agents.value, 'name', {
  name: (a) => a.name,
  access: (a) => inventoryAccess(a),
  last: (a) => a.last_used_at,
  version: (a) => a.agent_version,
})

onMounted(() => void load())
</script>
