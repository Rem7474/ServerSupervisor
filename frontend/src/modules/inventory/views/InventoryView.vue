<template>
  <PageLayout
    :title="t('inventory.title')"
    :subtitle="t('inventory.subtitle')"
  >
    <template #actions>
      <PageRefreshBar
        v-if="tab === 'machines'"
        v-model="autoRefresh"
        compact
        :interval-sec="INVENTORY_REFRESH_SEC"
        :last-updated-at="lastUpdatedAt"
      />
    </template>
    <EntityTabShell
      v-model="tab"
      :tabs="tabs"
    >
      <template #machines>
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
            :reset-key="statusFilter"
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
  </PageLayout>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import EntityTabShell, { type EntityTab } from '../../../components/EntityTabShell.vue'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import PageRefreshBar from '../../../components/PageRefreshBar.vue'
import InventoryAgentsPanel from '../components/InventoryAgentsPanel.vue'
import InventoryChangesPanel from '../components/InventoryChangesPanel.vue'
import InventoryOverviewCards from '../components/InventoryOverviewCards.vue'
import InventoryTargetList from '../components/InventoryTargetList.vue'
import { INVENTORY_REFRESH_SEC, useInventory } from '../lib/useInventory'
import { can } from '../../../shared/auth'
import { useQueryParam } from '../../../shared/lib/useQueryParam'
import PageLayout from '../../../shared/ui/PageLayout.vue'

const { t } = useI18n()
const {
  targets, loading, error, statusFilter, segments, currentCount, security, rebootCount, visibleTargets,
  autoRefresh, lastUpdatedAt, toggleStatus,
} = useInventory()

const tabs = computed<EntityTab[]>(() => [
  { key: 'machines', label: t('inventory.tabMachines') },
  { key: 'changes', label: t('inventory.tabChanges'), lazy: true },
  ...(can('inventory.agents') ? [{ key: 'agents', label: t('inventory.tabAgents'), lazy: true }] : []),
])
const requested = useQueryParam<string>('tab', 'machines')
const tab = computed({
  get: () => tabs.value.find((x) => x.key === requested.value)?.key ?? 'machines',
  set: (key) => { requested.value = key },
})
</script>
