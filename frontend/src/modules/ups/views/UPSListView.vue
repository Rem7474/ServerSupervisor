<template>
  <PageLayout
    :title="t('ups.title')"
    :subtitle="t('ups.subtitle')"
  >
    <EntityTabShell
      v-model="tab"
      :tabs="tabs"
    >
      <template #overview>
        <div
          v-if="error"
          class="alert alert-danger"
          role="alert"
        >
          {{ error }}
        </div>
        <LoadingSkeleton
          v-if="query.isPending.value"
          variant="list"
        />
        <div
          v-else-if="list.length"
          class="row row-cards"
        >
          <div
            v-for="u in list"
            :key="u.id"
            class="col-md-6 col-xl-4"
          >
            <UPSCard :ups="u" />
          </div>
        </div>
        <div
          v-else-if="!error"
          class="card"
        >
          <EmptyState
            :icon="IconBatteryCharging"
            :title="t('ups.none')"
            :subtitle="t(can('ups.manage') ? 'ups.noneAdmin' : 'ups.noneReader')"
          />
          <div
            v-if="can('ups.manage')"
            class="text-center pb-4"
          >
            <button
              type="button"
              class="btn btn-primary"
              @click="tab = 'connections'"
            >
              {{ t('ups.openConnections') }}
            </button>
          </div>
        </div>
      </template>
      <template #connections>
        <UPSConnectionsPanel />
      </template>
    </EntityTabShell>
  </PageLayout>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconBatteryCharging } from '@tabler/icons-vue'
import EmptyState from '../../../components/EmptyState.vue'
import EntityTabShell, { type EntityTab } from '../../../components/EntityTabShell.vue'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import { can } from '../../../shared/auth'
import { useQueryParam } from '../../../shared/lib/useQueryParam'
import PageLayout from '../../../shared/ui/PageLayout.vue'
import UPSCard from '../components/UPSCard.vue'
import UPSConnectionsPanel from '../components/UPSConnectionsPanel.vue'
import { failure, sortUPS } from '../lib/ups'
import { useUPSList, useUPSLive } from '../queries'

const { t } = useI18n()
const query = useUPSList()
useUPSLive()
const list = computed(() => sortUPS(query.data.value ?? []))
const error = computed(() => failure(query.error.value, 'ups.loadError'))

const tabs = computed<EntityTab[]>(() => [
  { key: 'overview', label: t('ups.tabOverview') },
  ...(can('ups.manage') ? [{ key: 'connections', label: t('ups.tabConnections'), lazy: true }] : []),
])
const requested = useQueryParam<string>('tab', 'overview')
const tab = computed({
  get: () => tabs.value.find((x) => x.key === requested.value)?.key ?? 'overview',
  set: (key) => { requested.value = key },
})
</script>
