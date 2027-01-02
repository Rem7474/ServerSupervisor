<template>
  <div>
    <PageHeader
      class="mb-3"
      :title="monitor?.domain || (loading ? '' : '—')"
      :crumbs="[{ label: 'Monitoring', to: '/monitoring' }, { label: monitor?.domain || t('host.monitoringFallback') }]"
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
          v-if="others.length"
          class="d-flex flex-wrap align-items-center column-gap-2 small"
          data-test="other-domains"
        >
          {{ t('host.otherDomains') }}
          <router-link
            v-for="m in others"
            :key="m.domain"
            :to="monitoringHostLink(host.id, m.domain)"
            class="d-inline-flex align-items-center gap-1 py-1 text-break"
            :title="stateOf(m).label"
          >
            <span
              class="status-dot flex-shrink-0"
              :class="stateOf(m).dot"
              role="img"
              :aria-label="stateOf(m).label"
            />
            {{ m.domain }}
          </router-link>
        </div>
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

      <div class="row row-cards">
        <div
          v-for="part in parts"
          :key="part.kind"
          class="col-lg-6"
          :data-test="`part-${part.kind}`"
        >
          <div class="d-flex align-items-center justify-content-between gap-2 mb-2">
            <div>
              <h3 class="mb-0">
                {{ part.heading }}
              </h3>
              <div
                v-if="others.length"
                class="small text-secondary"
                data-test="shared-switch"
              >
                {{ t('host.sharedSwitch', { count: host.monitors.length }) }}
              </div>
            </div>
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
import { computed, ref, useTemplateRef, watch } from 'vue'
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
import { CERT_WARNING_DAYS, monitoringHostLink } from '../utils/monitoringRows'
import type { NPMDomainMonitor } from '../types/npm'
import { can } from '../shared/auth'

// Matches the certificate section's own refresh period.
const CERT_REFRESH_SEC = 60

const { t } = useI18n()
const { host, loading, error, saving, revisions, setTracking } = useMonitoringHostDetail()

const addressDomain = useQueryParam<string>('domain', '')

const monitorProbe = (m: NPMDomainMonitor) => host.value?.uptime_monitoring_enabled && m.uptime_probe_id ? m.uptime_status : undefined
const monitorCert = (m: NPMDomainMonitor) => host.value?.ssl_monitoring_enabled && m.ssl_certificate_id ? m : undefined

function hasIssue(m: NPMDomainMonitor): boolean {
  const cert = monitorCert(m)
  return monitorProbe(m) === 'down' || Boolean(cert && (cert.ssl_error || (cert.ssl_days_remaining ?? Infinity) <= CERT_WARNING_DAYS))
}

// Without a domain in the address, the first with a problem. Settled on arrival:
// a switch turned off must not change the page for the one of another domain.
const firstDomain = ref('')
watch(host, (h) => {
  if (h && !firstDomain.value) firstDomain.value = (h.monitors.find(hasIssue) ?? h.monitors[0])?.domain ?? ''
})
const monitor = computed<NPMDomainMonitor | undefined>(() => {
  const named = (domain: string) => host.value?.monitors.find((m) => m.domain === domain)
  return named(addressDomain.value) ?? named(firstDomain.value)
})
const others = computed(() => host.value?.monitors.filter((m) => m !== monitor.value) ?? [])

function stateOf(m: NPMDomainMonitor): { dot: string; label: string } {
  if (hasIssue(m)) {
    return monitorProbe(m) === 'down'
      ? { dot: 'status-red', label: t('host.domainDown') }
      : { dot: 'status-yellow', label: t('host.domainCertIssue') }
  }
  return monitorProbe(m) || monitorCert(m)
    ? { dot: 'status-green', label: t('host.domainOk') }
    : { dot: 'status-secondary', label: t('host.domainNotTracked') }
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
