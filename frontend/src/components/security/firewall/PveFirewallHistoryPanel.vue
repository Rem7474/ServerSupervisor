<template>
  <div class="card">
    <div class="card-header">
      <h3 class="card-title">
        {{ t('firewall.historyTitle') }}
      </h3>
      <div class="card-options">
        <select
          v-model="connectionId"
          class="form-select form-select-sm"
          :aria-label="t('firewall.filters.connection')"
          data-test="history-connection"
        >
          <option
            v-for="c in connections"
            :key="c.connection_id"
            :value="c.connection_id"
          >
            {{ c.name }}
          </option>
        </select>
      </div>
    </div>
    <div
      v-if="error"
      class="alert alert-danger m-3"
      role="alert"
    >
      {{ error }}
    </div>
    <div
      v-else-if="loading && !changes.length"
      class="card-body"
    >
      <LoadingSkeleton
        variant="table"
        :lines="4"
      />
    </div>
    <EmptyState
      v-else-if="!changes.length"
      :title="t('firewall.noChanges')"
    />
    <div
      v-else
      class="list-group list-group-flush"
    >
      <div
        v-for="ch in changes"
        :key="ch.id"
        class="list-group-item"
        data-test="change"
      >
        <div class="d-flex justify-content-between">
          <span class="fw-medium">
            {{ [t(`firewall.kind.${ch.scope_kind}`), ch.scope_ref].filter(Boolean).join(' · ') }}
          </span>
          <span class="text-muted small">{{ formatDateTime(ch.changed_at) }}</span>
        </div>
        <ul class="mb-0 mt-1 small">
          <li
            v-for="(d, i) in ch.changes"
            :key="i"
          >
            <span class="badge bg-secondary-lt text-secondary me-1">{{ changeLabel(d.kind) }}</span>
            <span class="font-monospace">{{ d.ref }}</span>
            <span
              v-if="d.detail"
              class="text-muted"
            > — {{ d.detail }}</span>
          </li>
        </ul>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import EmptyState from '../../EmptyState.vue'
import LoadingSkeleton from '../../LoadingSkeleton.vue'
import { usePveFirewallChanges } from '../../../composables/usePveFirewallChanges'
import type { PveFirewallConnection } from '../../../types/pveFirewall'
import { formatDateTime } from '../../../utils/formatters'

const props = defineProps<{ connections: PveFirewallConnection[] }>()
const { t, te } = useI18n()
const { changes, loading, error, load } = usePveFirewallChanges(t('firewall.historyLoadError'))

const connectionId = ref(props.connections[0]?.connection_id ?? '')
watch(
  () => props.connections,
  (list) => {
    if (!list.some((c) => c.connection_id === connectionId.value)) connectionId.value = list[0]?.connection_id ?? ''
  },
)
watch(connectionId, (id) => void load(id), { immediate: true })

// Unknown change kinds fall back to the raw identifier.
const changeLabel = (kind: string): string => (te(`firewall.changeKinds.${kind}`) ? t(`firewall.changeKinds.${kind}`) : kind)
</script>
