<template>
  <PageLayout
    :title="ups ? upsLabel(ups) : t('ups.one')"
    :subtitle="subtitle"
    :parent="{ label: t('ups.title'), to: '/ups' }"
  >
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
    <template v-if="ups">
      <div
        v-if="ups.comm_state === 'missing'"
        class="alert alert-warning d-flex flex-wrap align-items-center gap-2"
        role="status"
      >
        <span class="me-auto">{{ t('ups.missingHint') }}</span>
        <button
          v-if="can('ups.manage')"
          type="button"
          class="btn"
          data-test="forget"
          @click="forget"
        >
          {{ t('ups.forget') }}
        </button>
      </div>
      <EntityTabShell
        v-model="tab"
        :tabs="tabs"
      >
        <template #overview>
          <UPSOverview :ups="ups" />
        </template>
        <template #charts>
          <UPSCharts :ups-id="id" />
        </template>
        <template #events>
          <UPSEvents :ups-id="id" />
        </template>
        <template #variables>
          <UPSVariables :variables="ups.variables" />
        </template>
        <template #controls>
          <UPSControls :ups="ups" />
        </template>
      </EntityTabShell>
    </template>
  </PageLayout>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import EntityTabShell, { type EntityTab } from '../../../components/EntityTabShell.vue'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import { can } from '../../../shared/auth'
import { useQueryParam } from '../../../shared/lib/useQueryParam'
import PageLayout from '../../../shared/ui/PageLayout.vue'
import UPSCharts from '../components/UPSCharts.vue'
import UPSControls from '../components/UPSControls.vue'
import UPSEvents from '../components/UPSEvents.vue'
import UPSOverview from '../components/UPSOverview.vue'
import UPSVariables from '../components/UPSVariables.vue'
import { upsLabel } from '../lib/ups'
import { useUPSDetail } from '../lib/useUPSDetail'

const { t } = useI18n()
const { id, ups, loading, error, forget } = useUPSDetail()
const subtitle = computed(() => {
  const u = ups.value
  return u && [u.manufacturer, u.model, `${u.name} @ ${u.connection_name}`].filter(Boolean).join(' · ')
})

const tabs = computed<EntityTab[]>(() => [
  { key: 'overview', label: t('ups.tabOverview') },
  { key: 'charts', label: t('ups.tabCharts'), lazy: true },
  { key: 'events', label: t('ups.tabEvents'), lazy: true },
  { key: 'variables', label: t('ups.tabVariables'), lazy: true },
  ...(can('ups.command') ? [{ key: 'controls', label: t('ups.tabControls'), lazy: true }] : []),
])
const requested = useQueryParam<string>('tab', 'overview')
const tab = computed({
  get: () => tabs.value.find((x) => x.key === requested.value)?.key ?? 'overview',
  set: (key) => { requested.value = key },
})
</script>
