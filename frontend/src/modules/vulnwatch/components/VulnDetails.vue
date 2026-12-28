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
      v-if="item.status_reason"
      class="datagrid-item"
    >
      <dt class="datagrid-title">
        {{ t('vulnwatch.statusReason') }}
      </dt>
      <dd class="datagrid-content text-break">
        {{ item.status_reason }}
      </dd>
    </div>
    <div
      v-if="item.machines.length > 1"
      class="datagrid-item"
    >
      <dt class="datagrid-title">
        {{ t('vulnwatch.installedPerMachine') }}
      </dt>
      <dd class="datagrid-content text-break">
        <div
          v-for="m in item.machines"
          :key="m.name"
        >
          {{ m.name }} : {{ m.installed_version || t('vulnwatch.unknownVersion') }}
        </div>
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
            class="text-decoration-none vuln-source"
          >{{ sourceHost(source) }}</a>
          <span v-else>{{ source }}</span>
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
      </dd>
    </div>
  </dl>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { Vulnerability } from '../../../types/generated'
import { formatDateLong } from '../../../utils/formatters'
import { sourceHost } from '../lib/vulnwatch'

defineProps<{ item: Vulnerability }>()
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

.vuln-source {
  display: inline-flex;
  min-height: 2rem;
  align-items: center;
}
</style>
