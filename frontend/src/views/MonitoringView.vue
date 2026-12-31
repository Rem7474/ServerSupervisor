<template>
  <div>
    <div class="page-header mb-3">
      <div class="d-flex flex-column flex-lg-row align-items-lg-center justify-content-between gap-3">
        <div>
          <div class="page-pretitle">
            <router-link
              to="/"
              class="text-decoration-none"
            >
              {{ t('nav.sections.control.items.dashboard') }}
            </router-link>
            <span class="text-muted mx-1">/</span>
            <span>{{ t('monitoring.pageTitle') }}</span>
          </div>
          <h1 class="page-title">
            {{ t('monitoring.pageTitle') }}
          </h1>
          <div class="text-muted d-none d-md-block">
            {{ t('monitoring.pageSubtitle') }}
          </div>
        </div>
        <div class="d-flex flex-wrap gap-2">
          <router-link
            to="/monitoring/board"
            class="btn btn-sm"
          >
            <IconLayoutGrid
              :size="14"
              class="icon me-1"
            />
            {{ t('monitoringBoard.open') }}
          </router-link>
          <!-- One entry point into the shared create modal (see
               MonitoringOverviewPanel.vue), which already lets the user pick
               uptime, SSL, or both inside — two separate buttons here used to
               just pre-select a type the modal's own toggle already covers. -->
          <button
            v-if="can('monitoring.manage')"
            type="button"
            class="btn btn-sm"
            @click="statusPageOpen = true"
          >
            <IconWorld
              :size="14"
              class="icon me-1"
            />
            {{ t('monitoring.statusPage.openButton') }}
          </button>
          <button
            v-if="can('monitoring.manage')"
            type="button"
            class="btn btn-primary btn-sm"
            @click="panelRef?.openCreateProbe()"
          >
            <IconPlus
              :size="14"
              class="icon me-1"
            />
            {{ t('monitoring.newTrackerButton') }}
          </button>
        </div>
      </div>
    </div>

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
import MonitoringOverviewPanel from '../components/monitoring/MonitoringOverviewPanel.vue'
import MonitoringSlaPanel from '../components/monitoring/MonitoringSlaPanel.vue'
import StatusPageSettingsModal from '../components/monitoring/StatusPageSettingsModal.vue'
import { can } from '../shared/auth'

const { t } = useI18n()

const panelRef = ref<InstanceType<typeof MonitoringOverviewPanel> | null>(null)
const statusPageOpen = ref(false)
</script>
