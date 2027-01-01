<template>
  <div>
    <div
      class="row row-cards mb-3"
      data-test="summary"
    >
      <div
        v-for="sev in PVE_FIREWALL_SEVERITIES"
        :key="sev"
        class="col-4"
      >
        <button
          type="button"
          class="card card-sm w-100 text-start"
          :class="{ 'border-primary': severityFilter === sev }"
          :data-test="`kpi-${sev}`"
          @click="$emit('toggle-severity', sev)"
        >
          <div class="card-body">
            <div class="subheader">
              {{ t(`firewall.severity.${sev}`) }}
            </div>
            <div class="h1 mb-0">
              {{ counts[sev] }}
            </div>
          </div>
        </button>
      </div>
    </div>

    <div class="card mb-3">
      <div class="table-responsive">
        <table
          class="table table-hover table-vcenter card-table table-mobile-md"
          role="table"
        >
          <thead>
            <tr>
              <th>{{ t('firewall.colSeverity') }}</th>
              <th>{{ t('firewall.colFinding') }}</th>
              <th>{{ t('firewall.colScope') }}</th>
              <th>{{ t('firewall.colConnection') }}</th>
            </tr>
          </thead>
          <tbody role="rowgroup">
            <tr v-if="!findings.length">
              <td colspan="4">
                <EmptyState :title="t('firewall.noFindings')" />
              </td>
            </tr>
            <tr
              v-for="f in pagedFindings"
              :key="`${f.connectionId}:${f.code}:${f.scope_kind}:${f.scope_ref}`"
              class="cursor-pointer flex-row flex-wrap"
              role="button"
              tabindex="0"
              data-test="finding-row"
              @click="$emit('select-scope', f.connectionId, f.scope_kind, f.scope_ref)"
              @keydown.enter="$emit('select-scope', f.connectionId, f.scope_kind, f.scope_ref)"
              @keydown.space.prevent="$emit('select-scope', f.connectionId, f.scope_kind, f.scope_ref)"
            >
              <td
                class="col-4 col-md-auto order-1 text-end text-md-start"
                role="cell"
              >
                <span
                  class="badge"
                  :class="severityBadgeClass(f.severity)"
                >{{ t(`firewall.severity.${f.severity}`) }}</span>
              </td>
              <td
                class="col-8 col-md-auto order-first"
                role="cell"
              >
                <div class="fw-medium">
                  {{ t(`firewall.codes.${f.code}`) }}
                </div>
                <div
                  v-if="f.detail"
                  class="text-muted small"
                >
                  {{ f.detail }}
                </div>
              </td>
              <td
                class="flex-fill order-2"
                role="cell"
              >
                {{ f.scopeLabel }}
                <span
                  v-if="f.scope_kind !== 'cluster'"
                  class="text-muted small"
                >· {{ t(`firewall.kind.${f.scope_kind}`) }}</span>
              </td>
              <td
                class="flex-fill order-2"
                role="cell"
              >
                {{ f.connectionName }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <ListFooter
        v-bind="footer"
        :manual="unreadable.length > 0"
        @select="setPage"
        @more="nextPage"
      />
    </div>

    <div
      v-if="unreadable.length"
      class="card"
      data-test="unreadable"
    >
      <div class="card-header">
        <h3 class="card-title">
          {{ t('firewall.unreadableTitle') }}
        </h3>
      </div>
      <div class="card-body text-muted small">
        {{ t('firewall.unreadableHint') }}
      </div>
      <div class="table-responsive">
        <table
          class="table table-vcenter card-table table-sm table-mobile-md"
          role="table"
        >
          <thead>
            <tr>
              <th>{{ t('firewall.colScope') }}</th>
              <th>{{ t('firewall.colConnection') }}</th>
              <th>{{ t('firewall.colAccess') }}</th>
              <th>{{ t('firewall.colComment') }}</th>
            </tr>
          </thead>
          <tbody role="rowgroup">
            <tr
              v-for="s in unreadable"
              :key="`${s.connectionId}:${s.kind}:${s.ref}`"
              class="flex-row flex-wrap"
            >
              <td
                class="col-8 col-md-auto order-first"
                role="cell"
              >
                {{ s.scopeLabel }}
              </td>
              <td
                class="flex-fill"
                role="cell"
              >
                {{ s.connectionName }}
              </td>
              <td
                class="col-4 col-md-auto order-first text-end text-md-start"
                role="cell"
              >
                <span class="badge bg-warning-lt text-warning">{{ t(`firewall.access.${s.access_status}`) }}</span>
              </td>
              <td
                class="text-muted small col-12 col-md-auto"
                :class="{ 'd-none d-md-table-cell': !s.access_error }"
                role="cell"
              >
                {{ s.access_error }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import EmptyState from '../../EmptyState.vue'
import ListFooter from '../../../shared/ui/ListFooter.vue'
import { usePagination } from '../../../composables/usePagination'
import { PVE_FIREWALL_SEVERITIES, type PveFirewallFindingRow } from '../../../composables/usePveFirewall'
import type { PveFirewallScopeKind, PveFirewallScopeStatus, PveFirewallSeverity } from '../../../types/pveFirewall'
import { severityBadgeClass } from '../../../utils/exposure'

const props = defineProps<{
  findings: PveFirewallFindingRow[]
  counts: Record<PveFirewallSeverity, number>
  severityFilter: PveFirewallSeverity | ''
  connectionFilter?: string
  unreadable: (PveFirewallScopeStatus & { connectionId: string; connectionName: string; scopeLabel: string })[]
}>()
defineEmits<{
  'toggle-severity': [severity: PveFirewallSeverity]
  'select-scope': [connectionId: string, kind: PveFirewallScopeKind, ref: string]
}>()

const { t } = useI18n()
const { pagedItems: pagedFindings, footer, setPage, nextPage } = usePagination({
  items: computed(() => props.findings),
  pageSize: 25,
  allFromTablet: true,
  resetOn: [() => props.severityFilter, () => props.connectionFilter],
})
</script>
