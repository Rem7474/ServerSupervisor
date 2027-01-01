<template>
  <div>
    <PageHeader
      class="mb-3"
      :title="t('monitoring.pageTitle')"
      :crumbs="[{ label: t('nav.sections.control.items.dashboard'), to: '/' }, { label: t('monitoring.pageTitle') }]"
      :subtitle="t('monitoring.pageSubtitle')"
    >
      <template #actions>
        <router-link
          to="/monitoring/board"
          class="btn btn-sm"
          :aria-label="t('monitoringBoard.open')"
        >
          <IconLayoutGrid
            :size="14"
            class="icon me-0 me-md-1"
          />
          <span class="d-none d-md-inline">{{ t('monitoringBoard.open') }}</span>
        </router-link>
        <!-- One entry point into the shared create modal (see
             MonitoringOverviewPanel.vue), which already lets the user pick
             uptime, SSL, or both inside — two separate buttons here used to
             just pre-select a type the modal's own toggle already covers. -->
        <button
          v-if="can('monitoring.manage')"
          type="button"
          class="btn btn-sm"
          :aria-label="t('monitoring.statusPage.openButton')"
          @click="statusPageOpen = true"
        >
          <IconWorld
            :size="14"
            class="icon me-0 me-md-1"
          />
          <span class="d-none d-md-inline">{{ t('monitoring.statusPage.openButton') }}</span>
        </button>
        <button
          v-if="can('monitoring.manage')"
          type="button"
          class="btn btn-primary btn-sm"
          :aria-label="t('monitoring.newTrackerButton')"
          @click="panelRef?.openCreateProbe()"
        >
          <IconPlus
            :size="14"
            class="icon me-0 me-md-1"
          />
          <span class="d-none d-md-inline">{{ t('monitoring.newTrackerButton') }}</span>
        </button>
      </template>
    </PageHeader>

    <MonitoringOverviewPanel ref="panelRef" />

    <MonitoringSlaPanel class="mt-3" />

    <StatusPageSettingsModal
      v-if="statusPageOpen"
      @close="statusPageOpen = false"
    />
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconLayoutGrid, IconPlus, IconWorld } from '@tabler/icons-vue'
import PageHeader from '../shared/ui/PageHeader.vue'
import MonitoringOverviewPanel from '../components/monitoring/MonitoringOverviewPanel.vue'
import MonitoringSlaPanel from '../components/monitoring/MonitoringSlaPanel.vue'
import StatusPageSettingsModal from '../components/monitoring/StatusPageSettingsModal.vue'
import { can } from '../shared/auth'

const { t } = useI18n()

const panelRef = ref<InstanceType<typeof MonitoringOverviewPanel> | null>(null)
const statusPageOpen = ref(false)
</script>
