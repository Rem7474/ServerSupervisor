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
      </div>
      <template
        v-if="host && (monitor?.uptime_probe_id || monitor?.ssl_certificate_id)"
        #actions
      >
        <PageRefreshBar
          v-model="autoRefresh"
          compact
          :interval-sec="monitor?.uptime_probe_id ? PROBE_REFRESH_SEC : CERT_REFRESH_SEC"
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

      <div
        v-if="host.monitors.length > 1"
        class="card mb-3"
      >
        <div
          class="list-group list-group-flush"
          data-test="domain-picker"
        >
          <button
            v-for="m in host.monitors"
            :key="m.domain"
            type="button"
            class="list-group-item list-group-item-action shadow-none d-flex flex-wrap align-items-center gap-2"
            :class="{ active: m === monitor }"
            :aria-current="m === monitor ? 'true' : undefined"
            @click="selectedDomain = m.domain"
          >
            <span class="flex-fill text-break">{{ m.domain }}</span>
            <span
              v-for="badge in badgesOf(m)"
              :key="badge.label"
              class="badge"
              :class="badge.tone"
            >{{ badge.label }}</span>
          </button>
        </div>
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
            v-if="part.kind === 'probe' && monitor?.uptime_probe_id"
            :key="`${monitor.uptime_probe_id}-${revisions.uptime_monitoring_enabled}`"
            ref="uptimeSectionRef"
            v-model:auto-refresh="autoRefresh"
            :probe-id="monitor.uptime_probe_id"
            compact
            hide-refresh-bar
          />
          <SslDetailSection
            v-else-if="part.kind === 'cert' && monitor?.ssl_certificate_id"
            :key="`${monitor.ssl_certificate_id}-${revisions.ssl_monitoring_enabled}`"
            ref="sslSectionRef"
            v-model:auto-refresh="autoRefresh"
            :cert-id="monitor.ssl_certificate_id"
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
import { useQueryParam } from '../shared/lib/useQueryParam'
import { CERT_WARNING_DAYS } from '../utils/monitoringRows'
import { probeStatusClass, sslDaysClass } from '../utils/statusClasses'
import type { NPMDomainMonitor } from '../types/npm'
import { can } from '../shared/auth'

// Matches the certificate section's own refresh period.
const CERT_REFRESH_SEC = 60

const { t } = useI18n()
const { host, loading, error, saving, revisions, setTracking } = useMonitoringHostDetail()

const selectedDomain = useQueryParam<string>('domain', '')

const monitorProbe = (m: NPMDomainMonitor) => host.value?.uptime_monitoring_enabled && m.uptime_probe_id ? m.uptime_status : undefined
const monitorCert = (m: NPMDomainMonitor) => host.value?.ssl_monitoring_enabled && m.ssl_certificate_id ? m : undefined

function hasIssue(m: NPMDomainMonitor): boolean {
  const cert = monitorCert(m)
  return monitorProbe(m) === 'down' || Boolean(cert && (cert.ssl_error || (cert.ssl_days_remaining ?? Infinity) <= CERT_WARNING_DAYS))
}

// The domain whose details show: the chosen one, else the first with a problem.
const monitor = computed<NPMDomainMonitor | undefined>(() => {
  const all = host.value?.monitors ?? []
  return all.find((m) => m.domain === selectedDomain.value) ?? all.find(hasIssue) ?? all[0]
})

function badgesOf(m: NPMDomainMonitor): { label: string; tone: string }[] {
  const badges = []
  const status = monitorProbe(m)
  if (status) badges.push({ label: status.toUpperCase(), tone: probeStatusClass(status) })
  const cert = monitorCert(m)
  if (cert?.ssl_error) badges.push({ label: t('host.certErrorBadge'), tone: 'bg-red-lt text-red' })
  else if (cert?.ssl_days_remaining != null) {
    badges.push({ label: `SSL ${cert.ssl_days_remaining} ${t('npm.daySuffix')}`, tone: sslDaysClass(cert.ssl_days_remaining) })
  }
  return badges
}

// Both parts always show, whether or not their record exists.
const parts = computed(() => {
  const h = host.value
  if (!h) return []
  const allowed = can('npm.manage') && h.npm_enabled
  const locked = !allowed || saving.value !== null
  const noCert = !h.ssl_enabled && !monitor.value?.ssl_certificate_id
  const domain = monitor.value?.domain ?? ''
  // "*.example.com" is no address: nothing tells which one to check.
  const wildcard = domain.startsWith('*.') && h.domain_names.some((name) => !name.startsWith('*.'))
  const empty = (on: boolean, title: string, subtitle: string) => {
    if (wildcard) return { canEnable: false, emptyTitle: t('host.wildcardTitle'), emptySubtitle: t('host.wildcardSubtitle', { domain }) }
    if (on) return { canEnable: false, emptyTitle: t('host.trackingPendingTitle'), emptySubtitle: t('host.trackingPendingSubtitle') }
    return { canEnable: allowed, emptyTitle: t(title), emptySubtitle: allowed ? t(subtitle) : '' }
  }
  return [
    {
      kind: 'probe' as const,
      field: 'uptime_monitoring_enabled' as const,
      heading: t('host.availabilityHeading'),
      switchLabel: t('host.uptimeTrackingAria'),
      on: h.uptime_monitoring_enabled,
      locked,
      ...empty(h.uptime_monitoring_enabled, 'host.uptimeNotTrackedTitle', 'host.uptimeNotTrackedSubtitle'),
    },
    {
      kind: 'cert' as const,
      field: 'ssl_monitoring_enabled' as const,
      heading: t('host.sslCertLabel'),
      switchLabel: t('host.certTrackingAria'),
      on: h.ssl_monitoring_enabled,
      locked: locked || !h.ssl_enabled,
      ...(noCert
        ? { canEnable: false, emptyTitle: t('host.noCertTitle'), emptySubtitle: t('host.noCertSubtitle') }
        : empty(h.ssl_monitoring_enabled, 'host.certNotTrackedTitle', 'host.certNotTrackedSubtitle')),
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
