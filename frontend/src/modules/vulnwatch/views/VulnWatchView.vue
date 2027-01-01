<template>
  <PageLayout :title="t('vulnwatch.title')">
    <EntityTabShell
      v-model="tab"
      :tabs="tabs"
    >
      <template #vulnerabilities>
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
        <template v-else-if="summary">
          <div
            v-if="!run && !items.length"
            class="card"
          >
            <EmptyState
              :title="t('vulnwatch.noRun')"
              :subtitle="t('vulnwatch.noRunHint')"
              :cta-label="t('vulnwatch.openAccess')"
              cta-to="/connected-apps"
            />
          </div>
          <template v-else>
            <VulnRunHead
              v-if="run"
              :run="run"
              :stale-days="staleDays"
            />
            <VulnRecentlyClosed
              v-if="summary.recently_closed?.length"
              :items="summary.recently_closed"
              @open="show"
            />
            <VulnCounters
              :counts="summary.counts"
              :selected="filters.priority.value"
              @toggle="filters.togglePriority"
            />
            <p
              v-if="uncountedP3"
              class="text-secondary small"
              data-test="uncounted-p3"
            >
              {{ t('vulnwatch.uncountedP3', uncountedP3) }}
            </p>
            <VulnFilters
              v-model:product="filters.product.value"
              v-model:machine="filters.machine.value"
              v-model:status="filters.status.value"
              :products="filters.products.value"
              :machines="filters.machines.value"
              :locations="filters.locations.value"
              :count="filters.count.value"
              @clear="filters.clear"
            />
            <VulnList
              :items="filters.visible.value"
              :filtered="filters.count.value > 0"
              :now="now"
              :reset-key="`${filters.priority.value}|${filters.product.value}|${filters.machine.value}|${filters.status.value}`"
              @open="show"
              @clear="filters.clear"
            />
          </template>
        </template>
      </template>
      <template #runs>
        <VulnRuns />
      </template>
      <template #context>
        <VulnContextPanel />
      </template>
    </EntityTabShell>
    <VulnDetailModal
      :open="itemId !== ''"
      :item="item"
      :loading="loading || (!item && itemsFetching)"
      :error="error"
      :failure="failure"
      :removing="removing"
      :now="now"
      @close="close"
      @remove="removeItem"
    />
  </PageLayout>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import EmptyState from '../../../components/EmptyState.vue'
import EntityTabShell, { type EntityTab } from '../../../components/EntityTabShell.vue'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import { useQueryParam } from '../../../shared/lib/useQueryParam'
import PageLayout from '../../../shared/ui/PageLayout.vue'
import VulnContextPanel from '../components/VulnContextPanel.vue'
import VulnCounters from '../components/VulnCounters.vue'
import VulnDetailModal from '../components/VulnDetailModal.vue'
import VulnFilters from '../components/VulnFilters.vue'
import VulnList from '../components/VulnList.vue'
import VulnRecentlyClosed from '../components/VulnRecentlyClosed.vue'
import VulnRunHead from '../components/VulnRunHead.vue'
import VulnRuns from '../components/VulnRuns.vue'
import { useVulnDetail } from '../lib/useVulnDetail'
import { useVulnWatch } from '../lib/useVulnWatch'

const { t } = useI18n()
const { summary, run, items, now, staleDays, uncountedP3, loading, error, filters, itemsFetching } = useVulnWatch()
const { id: itemId, item, failure, show, close, removeItem, removing } = useVulnDetail(() => items.value)

const tabs = computed<EntityTab[]>(() => [
  { key: 'vulnerabilities', label: t('vulnwatch.tabVulnerabilities') },
  { key: 'runs', label: t('vulnwatch.tabRuns'), lazy: true },
  { key: 'context', label: t('vulnwatch.tabContext'), lazy: true },
])
const requested = useQueryParam<string>('tab', 'vulnerabilities')
const tab = computed({
  get: () => tabs.value.find((x) => x.key === requested.value)?.key ?? 'vulnerabilities',
  set: (key) => { requested.value = key },
})
</script>
