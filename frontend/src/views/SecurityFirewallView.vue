<template>
  <div>
    <div class="page-header d-print-none mb-4">
      <h1 class="page-title">
        {{ t('firewall.title') }}
      </h1>
      <div class="text-muted small mt-1">
        {{ t('firewall.subtitle') }}
      </div>
    </div>

    <div
      v-if="error"
      class="alert alert-danger"
      role="alert"
    >
      {{ error }}
    </div>

    <div class="mb-3 d-flex gap-2">
      <select
        v-model="connectionFilter"
        class="form-select form-select-sm w-auto"
        :aria-label="t('firewall.filters.connection')"
        data-test="connection-filter"
      >
        <option value="">
          {{ t('firewall.filters.allConnections') }}
        </option>
        <option
          v-for="c in connections"
          :key="c.connection_id"
          :value="c.connection_id"
        >
          {{ c.name }}
        </option>
      </select>
    </div>

    <LoadingSkeleton
      v-if="loading && !connections.length"
      variant="table"
      :lines="4"
    />
    <EntityTabShell
      v-else
      v-model="tab"
      :tabs="tabs"
    >
      <template #findings>
        <PveFirewallFindingsPanel
          :findings="findings"
          :counts="counts"
          :severity-filter="severityFilter"
          :unreadable="unreadableScopes"
          @toggle-severity="toggleSeverity"
          @select-scope="openScope"
        />
      </template>
      <template #rules>
        <PveFirewallRulesPanel
          :scopes="scopes"
          :selected-key="selectedKey"
          :detail="detail"
          :detail-loading="detailLoading"
          :detail-error="detailError"
          :edit-target="editTarget"
          :guests="guestRefs"
          @select="openScope"
          @changed="reloadSelected"
        />
      </template>
      <template #history>
        <PveFirewallHistoryPanel :connections="connections" />
      </template>
      <template #evaluate>
        <PveFirewallEvaluatePanel
          :connections="connections"
          :guests="guests"
        />
      </template>
    </EntityTabShell>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { getActivePinia } from 'pinia'
import { useI18n } from 'vue-i18n'
import EntityTabShell from '../components/EntityTabShell.vue'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import PveFirewallFindingsPanel from '../components/security/firewall/PveFirewallFindingsPanel.vue'
import PveFirewallHistoryPanel from '../components/security/firewall/PveFirewallHistoryPanel.vue'
import PveFirewallEvaluatePanel from '../components/security/firewall/PveFirewallEvaluatePanel.vue'
import PveFirewallRulesPanel from '../components/security/firewall/PveFirewallRulesPanel.vue'
import { usePveFirewall } from '../composables/usePveFirewall'
import { usePveFirewallScope } from '../composables/usePveFirewallScope'
import { useAuthStore } from '../stores/auth'
import type { PveFirewallScopeKind, PveFirewallSeverity, PveFirewallTarget } from '../types/pveFirewall'

const { t } = useI18n()
const { connections, guests, loading, error, connectionFilter, severityFilter, findings, counts, scopes, unreadableScopes, load } =
  usePveFirewall(t('firewall.loadError'))
const { detail, loading: detailLoading, error: detailError, load: loadScope } = usePveFirewallScope(t('firewall.scopeLoadError'))

const tab = ref('findings')
const selectedKey = ref('')
const selected = ref<PveFirewallTarget | null>(null)
// Rule editing is for administrators only; the server enforces it too.
const isAdmin = computed(() => (getActivePinia() ? useAuthStore().isAdmin : false))
const guestRefs = computed(() =>
  guests.value
    .filter((g) => g.connection_id === selected.value?.connection_id)
    .map((g) => `${g.node_name}/${g.vmid}`),
)
const editTarget = computed(() => (isAdmin.value ? selected.value : null))
const tabs = computed(() => [
  { key: 'findings', label: t('firewall.tabs.findings'), badges: [{ value: findings.value.length }] },
  { key: 'rules', label: t('firewall.tabs.rules'), lazy: true },
  { key: 'history', label: t('firewall.tabs.history'), lazy: true },
  { key: 'evaluate', label: t('firewall.tabs.evaluate'), lazy: true },
])

function toggleSeverity(sev: PveFirewallSeverity): void {
  severityFilter.value = severityFilter.value === sev ? '' : sev
}

function openScope(connectionId: string, kind: PveFirewallScopeKind, ref: string): void {
  selectedKey.value = `${connectionId}:${kind}:${ref}`
  selected.value = { connection_id: connectionId, kind, ref }
  tab.value = 'rules'
  void loadScope(connectionId, kind, ref)
}

function reloadSelected(): void {
  const s = selected.value
  if (!s) return
  void loadScope(s.connection_id, s.kind, s.ref)
  void load()
}

onMounted(() => void load())
</script>
