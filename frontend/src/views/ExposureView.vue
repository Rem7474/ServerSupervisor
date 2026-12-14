<template>
  <div>
    <div class="page-header d-print-none mb-4">
      <div class="row g-2 align-items-center">
        <div class="col">
          <h1 class="page-title">
            {{ t('exposure.title') }}
          </h1>
          <div class="text-muted small mt-1">
            {{ t('exposure.subtitle') }}
          </div>
        </div>
      </div>
    </div>

    <div
      v-if="error"
      class="alert alert-danger"
      role="alert"
    >
      {{ error }}
    </div>

    <div
      v-if="summary"
      class="row row-cards mb-3"
      data-test="summary"
    >
      <div
        v-for="sev in EXPOSURE_SEVERITIES"
        :key="sev"
        class="col-6 col-md-3"
      >
        <button
          type="button"
          class="card card-sm w-100 text-start"
          :class="{ 'border-primary': filters.severity === sev }"
          :data-test="`kpi-${sev}`"
          @click="toggleSeverity(sev)"
        >
          <div class="card-body">
            <div class="subheader">
              {{ t(`exposure.severity.${sev}`) }}
            </div>
            <div class="h1 mb-0">
              {{ summary[sev] }}
            </div>
          </div>
        </button>
      </div>
    </div>

    <div class="card">
      <div class="card-header">
        <h3 class="card-title">
          {{ t('exposure.findingsTitle') }}
        </h3>
        <div class="card-options">
          <select
            v-model="filters.status"
            class="form-select form-select-sm"
            :aria-label="t('exposure.colStatus')"
            data-test="status-filter"
            @change="reload"
          >
            <option value="open">
              {{ t('exposure.status.open') }}
            </option>
            <option value="resolved">
              {{ t('exposure.status.resolved') }}
            </option>
            <option value="all">
              {{ t('exposure.status.all') }}
            </option>
          </select>
        </div>
      </div>
      <div
        v-if="loading && !findings.length"
        class="card-body"
      >
        <LoadingSkeleton
          variant="table"
          :lines="4"
        />
      </div>
      <ExposureFindingsTable
        v-else
        :findings="findings"
        show-host
        :can-ack="auth.canManage"
        :busy="busy"
        @ack="onAck"
        @unack="onUnack"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import ExposureFindingsTable from '../components/security/ExposureFindingsTable.vue'
import { useAuthStore } from '../stores/auth'
import { useExposureFindings } from '../composables/useExposureFindings'
import { EXPOSURE_SEVERITIES } from '../utils/exposure'

const { t } = useI18n()
const auth = useAuthStore()
const { findings, summary, loading, busy, error, filters, load, loadSummary, acknowledge, unacknowledge } =
  useExposureFindings(undefined, t('exposure.loadError'))

async function reload(): Promise<void> {
  await Promise.all([load(), loadSummary()])
}

function toggleSeverity(sev: string): void {
  filters.value.severity = filters.value.severity === sev ? '' : sev
  void load()
}

async function onAck(id: number, reason: string): Promise<void> {
  if (await acknowledge(id, reason)) await loadSummary()
}

async function onUnack(id: number): Promise<void> {
  if (await unacknowledge(id)) await loadSummary()
}

onMounted(() => void reload())
</script>
