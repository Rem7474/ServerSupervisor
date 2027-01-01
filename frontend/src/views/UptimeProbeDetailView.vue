<template>
  <div>
    <PageHeader
      class="mb-3"
      :title="probe?.name || '...'"
      :crumbs="[{ label: 'Monitoring', to: '/monitoring' }, { label: probe?.name || 'Sonde' }]"
    >
      <div
        v-if="probe"
        class="text-secondary"
      >
        <code>{{ probe.target }}</code>
      </div>
    </PageHeader>

    <UptimeDetailSection
      :probe-id="probeId"
      @loaded="onLoaded"
    />
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '../shared/ui/PageHeader.vue'
import UptimeDetailSection from '../components/monitoring/UptimeDetailSection.vue'
import type { UptimeProbe } from '../types/generated'
import { monitoringHostLink } from '../utils/monitoringRows'

const route = useRoute()
const router = useRouter()
const probeId = route.params.id as string
const probe = ref<UptimeProbe | null>(null)

// A probe created by an NPM proxy host's monitoring toggle has a combined
// uptime+SSL page at /monitoring/host/:id (see MonitoringHostDetailView) —
// send any deep link that lands here (notifications, command palette,
// bookmarks) there instead of showing uptime alone.
function onLoaded(p: UptimeProbe | null): void {
  probe.value = p
  if (p?.npm_proxy_host_id) {
    router.replace(monitoringHostLink(p.npm_proxy_host_id, p.npm_domain))
  }
}
</script>
