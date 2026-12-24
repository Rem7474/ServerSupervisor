<template>
  <div class="card">
    <div class="card-header">
      <h3 class="card-title">
        {{ t('firewall.scopesTitle') }}
      </h3>
    </div>
    <div class="table-responsive">
      <table class="table table-vcenter card-table">
        <thead>
          <tr>
            <th>{{ t('firewall.colScope') }}</th>
            <th>{{ t('firewall.colConnection') }}</th>
            <th>{{ t('firewall.colState') }}</th>
            <th>{{ t('firewall.colAccess') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="!scopes.length">
            <td colspan="4">
              <EmptyState :title="t('firewall.noScopes')" />
            </td>
          </tr>
          <tr
            v-for="s in scopes"
            :key="key(s)"
            class="clickable-row"
            :class="{ 'table-active': key(s) === selectedKey }"
            role="button"
            tabindex="0"
            data-test="scope-row"
            @click="$emit('select', s.connectionId, s.kind, s.ref)"
            @keydown.enter="$emit('select', s.connectionId, s.kind, s.ref)"
            @keydown.space.prevent="$emit('select', s.connectionId, s.kind, s.ref)"
          >
            <td>
              <span class="fw-medium">{{ s.scopeLabel }}</span>
              <span class="text-muted small"> · {{ t(`firewall.kind.${s.kind}`) }}</span>
            </td>
            <td>{{ s.connectionName }}</td>
            <td>
              <span
                v-if="s.enabled === undefined"
                class="badge bg-secondary-lt text-secondary"
              >{{ t('firewall.unknown') }}</span>
              <span
                v-else
                class="badge"
                :class="s.enabled ? 'bg-success-lt text-success' : 'bg-warning-lt text-warning'"
              >{{ s.enabled ? t('firewall.enabled') : t('firewall.disabled') }}</span>
            </td>
            <td>{{ t(`firewall.access.${s.access_status}`) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <div
      v-if="!selectedKey"
      class="card-footer text-muted small"
    >
      {{ t('firewall.pickScope') }}
    </div>
    <PveFirewallScopeDetail
      v-else
      :detail="detail"
      :loading="detailLoading"
      :error="detailError"
      :edit-target="editTarget"
      :guests="guests"
      @changed="$emit('changed')"
    />
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import EmptyState from '../../EmptyState.vue'
import PveFirewallScopeDetail from './PveFirewallScopeDetail.vue'
import type { PveFirewallScopeDetail as ScopeDetail, PveFirewallScopeKind, PveFirewallScopeStatus, PveFirewallTarget } from '../../../types/pveFirewall'

type ScopeRow = PveFirewallScopeStatus & { connectionId: string; connectionName: string; scopeLabel: string }

defineProps<{
  scopes: ScopeRow[]
  selectedKey: string
  detail: ScopeDetail | null
  detailLoading: boolean
  detailError: string
  editTarget?: PveFirewallTarget | null
  guests?: string[]
}>()
defineEmits<{ select: [connectionId: string, kind: PveFirewallScopeKind, ref: string]; changed: [] }>()

const { t } = useI18n()
const key = (s: ScopeRow): string => `${s.connectionId}:${s.kind}:${s.ref}`
</script>
