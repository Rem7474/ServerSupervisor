<template>
  <div>
    <PageHeader
      class="mb-3"
      :title="host?.domain_names?.[0] || (loading ? '' : '—')"
      :crumbs="[{ label: 'Monitoring', to: '/monitoring' }, { label: host?.domain_names?.[0] || t('host.monitoringFallback') }]"
    >
      <LoadingSkeleton
        v-if="loading && !host"
        variant="badge-list"
        :lines="1"
        class="mt-1"
      />
      <div
        v-else-if="host"
        class="text-secondary"
      >
        <code>{{ host.forward_host }}:{{ host.forward_port }}</code>
        <router-link
          to="/npm"
          class="badge bg-azure-lt text-azure text-decoration-none ms-2"
        >
          {{ t('host.viewInNpm') }}
        </router-link>
        <div
          v-if="host.domain_names.length > 1"
          class="d-flex flex-wrap gap-1 mt-1"
          data-test="other-domains"
        >
          <span
            v-for="domain in host.domain_names.slice(1)"
            :key="domain"
            class="badge bg-secondary-lt text-secondary mw-100 text-truncate"
            :title="domain"
          >{{ domain }}</span>
        </div>
      </div>
      <template
        v-if="host?.uptime_probe_id || host?.ssl_certificate_id"
        #actions
      >
        <PageRefreshBar
          v-model="autoRefresh"
          compact
          :interval-sec="host.uptime_probe_id ? PROBE_REFRESH_SEC : CERT_REFRESH_SEC"
          :last-updated-at="lastUpdatedAt"
        />
      </template>
    </PageHeader>

    <div
      v-if="loading && !host"
      class="row row-cards"
    >
      <div
        v-for="kind in (['probe', 'cert'] as const)"
        :key="kind"
        class="col-lg-6"
      >
        <LoadingSkeleton
          variant="badge-list"
          :lines="1"
          class="mb-2"
        />
        <MonitoringSectionSkeleton
          :kind="kind"
          compact
        />
      </div>
    </div>

    <div
      v-else-if="error"
      class="alert alert-danger"
    >
      {{ error }}
    </div>

    <template v-else-if="host">
      <div
        v-if="!host.npm_enabled"
        class="alert alert-warning"
        data-test="npm-disabled"
      >
        {{ t('host.domainDisabledInNpm') }}
      </div>

      <div class="row row-cards">
        <div
          v-for="part in parts"
          :key="part.kind"
          class="col-lg-6"
          :data-test="`part-${part.kind}`"
        >
          <div class="d-flex align-items-center justify-content-between gap-2 mb-2">
            <h3 class="mb-0">
              {{ part.heading }}
            </h3>
            <div class="d-flex align-items-center gap-2">
              <span
                v-if="saving === part.field"
                class="spinner-border spinner-border-sm text-secondary"
                role="status"
                :aria-label="t('host.loadingLabel')"
              />
              <label class="form-check form-switch mb-0 py-2">
                <input
                  class="form-check-input"
                  type="checkbox"
                  role="switch"
                  :aria-label="part.switchLabel"
                  :checked="part.on"
                  :disabled="part.locked"
                  @change="setTracking(part.field, ($event.target as HTMLInputElement).checked)"
                >
                <span class="form-check-label">{{ t('host.trackingSwitchLabel') }}</span>
              </label>
            </div>
          </div>

          <UptimeDetailSection
            v-if="part.kind === 'probe' && host.uptime_probe_id"
            :key="`${host.uptime_probe_id}-${revisions.uptime_monitoring_enabled}`"
            ref="uptimeSectionRef"
            v-model:auto-refresh="autoRefresh"
            :probe-id="host.uptime_probe_id"
            compact
            hide-refresh-bar
          />
          <SslDetailSection
            v-else-if="part.kind === 'cert' && host.ssl_certificate_id"
            :key="`${host.ssl_certificate_id}-${revisions.ssl_monitoring_enabled}`"
            ref="sslSectionRef"
            v-model:auto-refresh="autoRefresh"
            :cert-id="host.ssl_certificate_id"
            compact
            hide-refresh-bar
          />
          <div
            v-else
            class="card"
          >
            <div class="card-body">
              <EmptyState
                :title="part.emptyTitle"
                :subtitle="part.emptySubtitle"
                :cta-label="part.canEnable ? t('host.enableTrackingButton') : ''"
                @cta="setTracking(part.field, true)"
              />
            </div>
          </div>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import PageHeader from '../shared/ui/PageHeader.vue'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import EmptyState from '../components/EmptyState.vue'
import MonitoringSectionSkeleton from '../components/monitoring/MonitoringSectionSkeleton.vue'
import PageRefreshBar from '../components/PageRefreshBar.vue'
import UptimeDetailSection from '../components/monitoring/UptimeDetailSection.vue'
import SslDetailSection from '../components/monitoring/SslDetailSection.vue'
import { useMonitoringHostDetail } from '../composables/useMonitoringHostDetail'
import { PROBE_REFRESH_SEC } from '../composables/useUptimeProbeDetail'
import { can } from '../shared/auth'

// Matches the certificate section's own refresh period.
const CERT_REFRESH_SEC = 60

const { t } = useI18n()
const { host, loading, error, saving, revisions, setTracking } = useMonitoringHostDetail()

// Both parts always show, whether or not their record exists.
const parts = computed(() => {
  const h = host.value
  if (!h) return []
  const allowed = can('npm.manage') && h.npm_enabled
  const locked = !allowed || saving.value !== null
  const noCert = !h.ssl_enabled && !h.ssl_certificate_id
  return [
    {
      kind: 'probe' as const,
      field: 'uptime_monitoring_enabled' as const,
      heading: t('host.availabilityHeading'),
      switchLabel: t('host.uptimeTrackingAria'),
      on: h.uptime_monitoring_enabled,
      locked,
      canEnable: allowed,
      emptyTitle: t('host.uptimeNotTrackedTitle'),
      emptySubtitle: allowed ? t('host.uptimeNotTrackedSubtitle') : '',
    },
    {
      kind: 'cert' as const,
      field: 'ssl_monitoring_enabled' as const,
      heading: t('host.sslCertLabel'),
      switchLabel: t('host.certTrackingAria'),
      on: h.ssl_monitoring_enabled,
      locked: locked || !h.ssl_enabled,
      canEnable: allowed && h.ssl_enabled,
      emptyTitle: t(noCert ? 'host.noCertTitle' : 'host.certNotTrackedTitle'),
      emptySubtitle: noCert ? t('host.noCertSubtitle') : (allowed ? t('host.certNotTrackedSubtitle') : ''),
    },
  ]
})

// One refresh bar drives both sections and shows the most recent update.
// The refs sit in a v-for, so each one is a list of at most one section.
const uptimeSectionRef = useTemplateRef<InstanceType<typeof UptimeDetailSection>[]>('uptimeSectionRef')
const sslSectionRef = useTemplateRef<InstanceType<typeof SslDetailSection>[]>('sslSectionRef')
const autoRefresh = ref(true)
const lastUpdatedAt = computed<Date | null>(() => {
  const a = uptimeSectionRef.value?.[0]?.lastUpdatedAt ?? null
  const b = sslSectionRef.value?.[0]?.lastUpdatedAt ?? null
  if (a && b) return a > b ? a : b
  return a ?? b
})
</script>
