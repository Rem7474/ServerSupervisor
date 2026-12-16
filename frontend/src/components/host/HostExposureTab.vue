<template>
  <div>
    <ul
      class="nav nav-segmented nav-sm mb-3"
      role="tablist"
      :aria-label="t('host.exposureLabel')"
    >
      <li
        v-for="k in SECTIONS"
        :key="k"
        class="nav-item"
        role="presentation"
      >
        <button
          type="button"
          role="tab"
          class="nav-link"
          :class="{ active: section === k }"
          :aria-selected="section === k"
          :data-test="`section-${k}`"
          @click="section = k"
        >
          {{ t(`exposure.sections.${k}`) }}
          <span
            v-if="k === 'findings' && openFindings > 0"
            class="badge bg-danger-lt text-danger ms-1"
          >{{ openFindings }}</span>
        </button>
      </li>
    </ul>

    <div v-if="section === 'findings'">
      <div
        v-if="findingsError"
        class="alert alert-danger"
        role="alert"
      >
        {{ findingsError }}
      </div>
      <div class="card">
        <ExposureFindingsTable
          :findings="findings"
          :can-ack="auth.canManage"
          :busy="busy"
          @ack="acknowledge"
          @unack="unacknowledge"
        />
      </div>
    </div>

    <ExposureSurfacePanel
      v-else-if="section === 'surface'"
      :surface="surface"
      :error="surfaceError"
    />

    <template v-else>
      <PageRefreshBar
        v-model="autoRefresh"
        :label="t('host.exposureLabel')"
        :interval-sec="EXPOSURE_REFRESH_SEC"
        :last-updated-at="lastUpdatedAt"
      />
      <div class="d-flex align-items-center gap-2 mb-3">
        <div class="d-flex gap-2 flex-wrap">
          <button
            v-for="p in PERIODS"
            :key="p.value"
            type="button"
            class="btn btn-sm"
            :class="period === p.value ? 'btn-primary' : ''"
            @click="period = p.value"
          >
            {{ p.label }}
          </button>
        </div>
        <span
          v-if="loading"
          class="spinner-border spinner-border-sm text-muted"
        />
      </div>

      <ExposureDomainsPanel
        :exposure="exposure"
        :loading="loading"
        :error="error"
        :period="period"
        :period-label="periodLabel"
        :subject-label="t('host.thisHostSubject')"
      />
    </template>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, watch } from 'vue'
import { useAutoRefresh } from '../../composables/useAutoRefresh'
import { useI18n } from 'vue-i18n'
import api from '../../api'
import ExposureDomainsPanel from '../security/ExposureDomainsPanel.vue'
import PageRefreshBar from '../PageRefreshBar.vue'
import ExposureFindingsTable from '../security/ExposureFindingsTable.vue'
import ExposureSurfacePanel from '../security/ExposureSurfacePanel.vue'
import { useAuthStore } from '../../stores/auth'
import { useExposureFindings } from '../../composables/useExposureFindings'
import { useExposureSurface } from '../../composables/useExposureSurface'
import type { HostExposure } from '../../types/host'
import { getApiErrorMessage } from '../../api/client'

const props = defineProps<{ hostId: string }>()

const emit = defineEmits<{ (e: 'loaded', domainCount: number): void }>()

const { t } = useI18n()
const auth = useAuthStore()

const SECTIONS = ['findings', 'surface', 'domains'] as const
const section = ref<(typeof SECTIONS)[number]>('findings')

const { findings, busy, error: findingsError, load: loadFindings, acknowledge, unacknowledge } =
  useExposureFindings(props.hostId, t('host.loadError'))
const openFindings = computed(() => findings.value.filter((f) => !f.acknowledged_at && !f.resolved_at).length)

const { surface, error: surfaceError, load: loadSurface } = useExposureSurface(props.hostId, t('host.loadError'))

const PERIODS = computed(() => [
  { value: '24h', label: t('host.timeRange24h') },
  { value: '168h', label: t('host.timeRange7d') },
  { value: '720h', label: t('host.timeRange30d') },
])

const EXPOSURE_REFRESH_SEC = 60

const exposure = ref<HostExposure | null>(null)
const loading = ref(false)
const error = ref('')
const period = ref('24h')
const autoRefresh = ref(true)
const lastUpdatedAt = ref<Date | null>(null)

const periodLabel = computed(() => PERIODS.value.find((p) => p.value === period.value)?.label ?? period.value)

async function load(): Promise<void> {
  loading.value = true
  error.value = ''
  try {
    const res = await api.getHostExposure(props.hostId, period.value)
    exposure.value = res.data
    lastUpdatedAt.value = new Date()
    emit('loaded', exposure.value?.domains.length ?? 0)
  } catch (err: unknown) {
    error.value = getApiErrorMessage(err, t('host.loadError'))
  } finally {
    loading.value = false
  }
}

watch(period, load)
useAutoRefresh(load, { intervalSec: EXPOSURE_REFRESH_SEC, enabled: autoRefresh })
onMounted(() => {
  void load()
  void loadFindings()
  void loadSurface()
})
</script>
