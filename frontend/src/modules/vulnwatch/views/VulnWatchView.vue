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
            <VulnCounters :counts="summary.counts" />
            <p
              v-if="uncountedP3"
              class="text-secondary small"
              data-test="uncounted-p3"
            >
              {{ t('vulnwatch.uncountedP3', uncountedP3) }}
            </p>
            <VulnList
              :items="items"
              :expanded="expanded"
              :now="now"
              @toggle="toggle"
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
import VulnList from '../components/VulnList.vue'
import VulnRunHead from '../components/VulnRunHead.vue'
import VulnRuns from '../components/VulnRuns.vue'
import { useVulnWatch } from '../lib/useVulnWatch'

const { t } = useI18n()
const { summary, run, items, now, staleDays, uncountedP3, loading, error, expanded, toggle } = useVulnWatch()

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
