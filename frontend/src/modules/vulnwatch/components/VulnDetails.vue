<template>
  <dl class="datagrid vuln-details">
    <div class="datagrid-item">
      <dt class="datagrid-title">
        {{ t('vulnwatch.identifiers') }}
      </dt>
      <dd class="datagrid-content text-break">
        {{ item.identifiers.join(', ') }}
      </dd>
    </div>
    <div
      v-if="item.action"
      class="datagrid-item"
    >
      <dt class="datagrid-title">
        {{ t('vulnwatch.action') }}
      </dt>
      <dd
        class="datagrid-content text-break vuln-action"
        data-test="action"
      >
        {{ item.action }}
      </dd>
    </div>
    <div
      v-if="item.sources.length"
      class="datagrid-item"
    >
      <dt class="datagrid-title">
        {{ t('vulnwatch.sources') }}
      </dt>
      <dd class="datagrid-content text-break">
        <div
          v-for="(source, i) in item.sources"
          :key="i"
          data-test="source"
        >
          <a
            v-if="sourceHost(source)"
            :href="source"
            target="_blank"
            rel="noopener noreferrer"
            class="text-decoration-none vuln-link"
          >{{ sourceHost(source) }}</a>
          <span v-else>{{ source }}</span>
        </div>
      </dd>
    </div>
    <div
      v-if="item.pull_requests?.length"
      class="datagrid-item"
    >
      <dt class="datagrid-title">
        {{ t('vulnwatch.pullRequests') }}
      </dt>
      <dd class="datagrid-content">
        <VulnPulls
          :pulls="item.pull_requests"
          titled
        />
      </dd>
    </div>
    <div class="datagrid-item">
      <dt class="datagrid-title">
        {{ t('vulnwatch.versions') }}
      </dt>
      <dd
        class="datagrid-content text-break"
        data-test="versions"
      >
        <div>
          {{ (installedVersion(item) ?? t('vulnwatch.versionPerMachine')) || t('vulnwatch.unknownVersion') }}
          →
          {{ item.fixed_version || t('vulnwatch.unknownVersion') }}
        </div>
        <div
          v-for="m in item.machines"
          :key="m.host_id ?? m.name"
        >
          <router-link
            v-if="machineRoute(m)"
            :to="machineRoute(m)!"
            class="text-decoration-none vuln-link"
          >
            {{ m.name }}
          </router-link>
          <span v-else>{{ m.name }}</span>
          : {{ m.installed_version || t('vulnwatch.unknownVersion') }}
        </div>
        <div
          v-if="item.location"
          class="text-secondary"
        >
          {{ item.location }}
        </div>
      </dd>
    </div>
    <div class="datagrid-item">
      <dt class="datagrid-title">
        {{ t('vulnwatch.dates') }}
      </dt>
      <dd class="datagrid-content">
        <div>{{ t('vulnwatch.firstSeen', { date: formatDateLong(item.first_seen_at) }) }}</div>
        <div>{{ t('vulnwatch.updated', { date: formatDateLong(item.updated_at) }) }}</div>
        <div>{{ t('vulnwatch.lastChecked', { date: formatDateLong(item.last_checked_at) }) }}</div>
        <div v-if="item.closed_at">
          {{ t('vulnwatch.closedOn', { date: formatDateLong(item.closed_at) }) }}
        </div>
        <div v-if="item.due_at">
          {{ t('vulnwatch.dueDate') }} :
          <VulnDue
            :due-at="item.due_at"
            :now="now"
          />
        </div>
      </dd>
    </div>
    <div
      v-if="item.status_reason"
      class="datagrid-item"
    >
      <dt class="datagrid-title">
        {{ t('vulnwatch.statusReason') }}
      </dt>
      <dd
        class="datagrid-content text-break"
        data-test="proof"
      >
        {{ item.status_reason }}
      </dd>
    </div>
  </dl>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { Vulnerability } from '../../../types/generated'
import { formatDateLong } from '../../../utils/formatters'
import { installedVersion, machineRoute, sourceHost } from '../lib/vulnwatch'
import VulnDue from './VulnDue.vue'
import VulnPulls from './VulnPulls.vue'

defineProps<{ item: Vulnerability; now: number }>()
const { t } = useI18n()
</script>

<style scoped>
.vuln-details {
  --tblr-datagrid-item-width: 100%;
  --tblr-datagrid-padding: 0.75rem;
}

.vuln-action {
  white-space: pre-wrap;
}

.vuln-link {
  display: inline-flex;
  min-height: 2rem;
  align-items: center;
}
</style>
