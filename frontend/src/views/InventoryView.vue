<template>
  <div>
    <div class="page-header d-print-none mb-4">
      <h1 class="page-title">
        {{ t('inventory.title') }}
      </h1>
      <div class="text-muted small mt-1">
        {{ t('inventory.subtitle') }}
      </div>
    </div>
    <EntityTabShell
      v-model="tab"
      :tabs="tabs"
    >
      <template #machines>
        <PageRefreshBar
          v-model="autoRefresh"
          class="mb-3"
          :interval-sec="INVENTORY_REFRESH_SEC"
          :last-updated-at="lastUpdatedAt"
        />
        <div
          v-if="error"
          class="alert alert-danger"
          role="alert"
        >
          {{ error }}
        </div>
        <LoadingSkeleton
          v-if="loading"
          variant="list"
        />
        <template v-else>
          <InventoryOverviewCards
            v-if="targets.length"
            :segments="segments"
            :total="targets.length"
            :current-count="currentCount"
            :filter="statusFilter"
            :security="security"
            :reboot-count="rebootCount"
            @toggle="toggleStatus"
          />
          <InventoryTargetList
            v-if="targets.length || !error"
            :targets="visibleTargets"
          />
        </template>
      </template>
      <template #changes>
        <InventoryChangesPanel :targets="targets" />
      </template>
      <template #agents>
        <InventoryAgentsPanel />
      </template>
    </EntityTabShell>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import EntityTabShell, { type EntityTab } from '../components/EntityTabShell.vue'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import PageRefreshBar from '../components/PageRefreshBar.vue'
import InventoryAgentsPanel from '../components/inventory/InventoryAgentsPanel.vue'
import InventoryChangesPanel from '../components/inventory/InventoryChangesPanel.vue'
import InventoryOverviewCards from '../components/inventory/InventoryOverviewCards.vue'
import InventoryTargetList from '../components/inventory/InventoryTargetList.vue'
import { INVENTORY_REFRESH_SEC, useInventory } from '../composables/useInventory'
import { useAuthStore } from '../stores/auth'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const {
  targets, loading, error, statusFilter, segments, currentCount, security, rebootCount, visibleTargets,
  autoRefresh, lastUpdatedAt, load, toggleStatus,
} = useInventory()

const tabs = computed<EntityTab[]>(() => [
  { key: 'machines', label: t('inventory.tabMachines') },
  { key: 'changes', label: t('inventory.tabChanges'), lazy: true },
  ...(auth.isAdmin ? [{ key: 'agents', label: t('inventory.tabAgents'), lazy: true }] : []),
])
const tab = computed({
  get: () => tabs.value.find((x) => x.key === route.query.tab)?.key ?? 'machines',
  set: (key) => void router.replace({ query: { ...route.query, tab: key } }),
})

onMounted(() => void load())
</script>
