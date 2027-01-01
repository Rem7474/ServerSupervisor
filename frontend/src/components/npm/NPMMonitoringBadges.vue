<!-- What the uptime and SSL monitoring of a proxy host read, as badges. Nothing for what is not watched or switched off. -->
<template>
  <router-link
    v-if="host.uptime_probe_id && activeUptimeStatus(host)"
    :to="`/monitoring/probes/${host.uptime_probe_id}`"
    class="badge text-decoration-none"
    :class="probeStatusClass(host.uptime_status)"
  >
    {{ host.uptime_status }}<template v-if="host.uptime_last_latency_ms">
      {{ host.uptime_last_latency_ms }} ms
    </template>
  </router-link>
  <router-link
    v-if="host.ssl_certificate_id && activeSslDays(host) != null"
    :to="`/monitoring/ssl/${host.ssl_certificate_id}`"
    class="badge text-decoration-none"
    :class="sslDaysClass(activeSslDays(host))"
  >
    SSL {{ host.ssl_days_remaining }} {{ t('npm.daySuffix') }}
  </router-link>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { probeStatusClass, sslDaysClass } from '../../utils/statusClasses'
import type { NPMProxyHostEnriched } from '../../types/npm'
import { activeSslDays, activeUptimeStatus } from '../../composables/useNPM'

defineProps<{ host: NPMProxyHostEnriched }>()

const { t } = useI18n()
</script>
