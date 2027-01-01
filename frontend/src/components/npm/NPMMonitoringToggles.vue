<!-- The uptime and SSL monitoring switches of a proxy host, each with what it reads.
     Both only say whether monitoring is on, so they share a column. -->
<template>
  <div class="d-flex flex-column flex-md-row justify-content-center gap-2 gap-md-3">
    <div class="d-flex flex-md-column align-items-center gap-2 gap-md-1">
      <label class="form-check form-switch mb-0 py-1 py-md-0">
        <input
          class="form-check-input"
          type="checkbox"
          :checked="host.uptime_monitoring_enabled"
          :disabled="!can('npm.manage') || busy || !host.npm_enabled"
          :title="t('npm.enableUptimeMonitoringTooltip')"
          @change="emit('toggle', 'uptime_monitoring_enabled', ($event.target as HTMLInputElement).checked)"
        >
        <span class="d-md-none ms-2">{{ t('common.uptime') }}</span>
      </label>
      <router-link
        v-if="host.uptime_probe_id && host.uptime_status"
        :to="`/monitoring/probes/${host.uptime_probe_id}`"
        class="badge small text-decoration-none"
        :class="uptimeBadge(host.uptime_status)"
        :title="t('npm.viewUptimeProbeTooltip')"
      >
        {{ host.uptime_status }}
        <span
          v-if="host.uptime_last_latency_ms"
          class="ms-1 opacity-75"
        >{{ host.uptime_last_latency_ms }}ms</span>
      </router-link>
      <span
        v-else-if="!host.uptime_probe_id"
        class="text-muted small"
      ><span class="d-md-none">{{ t('npm.notMonitored') }}</span><span class="d-none d-md-inline">—</span></span>
    </div>
    <div class="d-flex flex-md-column align-items-center gap-2 gap-md-1">
      <label class="form-check form-switch mb-0 py-1 py-md-0">
        <input
          class="form-check-input"
          type="checkbox"
          :checked="host.ssl_monitoring_enabled"
          :disabled="!can('npm.manage') || busy || !host.ssl_enabled || !host.npm_enabled"
          :title="!host.ssl_enabled ? t('npm.noSslUsedTooltip') : t('npm.enableSslMonitoringTooltip')"
          @change="emit('toggle', 'ssl_monitoring_enabled', ($event.target as HTMLInputElement).checked)"
        >
        <span class="d-md-none ms-2">SSL</span>
      </label>
      <router-link
        v-if="host.ssl_certificate_id && host.ssl_days_remaining !== null && host.ssl_days_remaining !== undefined"
        :to="`/monitoring/ssl/${host.ssl_certificate_id}`"
        class="badge small text-decoration-none"
        :class="sslBadge(host.ssl_days_remaining)"
        :title="t('npm.viewSslCertificateTooltip')"
      >
        {{ host.ssl_days_remaining }}{{ t('npm.daySuffix') }}
      </router-link>
      <span
        v-else-if="!host.ssl_enabled"
        class="text-muted small"
      >HTTP</span>
      <span
        v-else-if="!host.ssl_certificate_id"
        class="text-muted small"
      ><span class="d-md-none">{{ t('npm.notMonitored') }}</span><span class="d-none d-md-inline">—</span></span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { can } from '../../shared/auth'
import { probeStatusClass as uptimeBadge, sslDaysClass as sslBadge } from '../../utils/statusClasses'
import type { NPMProxyHostEnriched } from '../../types/npm'

defineProps<{
  host: NPMProxyHostEnriched
  /** A switch of this host is being saved. */
  busy?: boolean
}>()
const emit = defineEmits<{
  toggle: [field: 'uptime_monitoring_enabled' | 'ssl_monitoring_enabled', value: boolean]
}>()

const { t } = useI18n()
</script>
