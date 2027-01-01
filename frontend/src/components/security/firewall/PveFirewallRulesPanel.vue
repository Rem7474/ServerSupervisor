<template>
  <div class="card">
    <div class="card-header">
      <h3 class="card-title">
        {{ t('firewall.scopesTitle') }}
      </h3>
    </div>
    <div class="table-responsive">
      <table class="table table-hover table-vcenter card-table">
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
            class="cursor-pointer"
            :class="{ 'table-active': key(s) === selectedKey }"
            role="button"
            tabindex="0"
            data-test="scope-row"
            @click="select(s)"
            @keydown.enter="select(s)"
            @keydown.space.prevent="select(s)"
          >
            <td>
              <span class="fw-medium">{{ s.scopeLabel }}</span>
              <span
                v-if="s.kind !== 'cluster'"
                class="text-muted small"
              > · {{ t(`firewall.kind.${s.kind}`) }}</span>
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
    <div
      v-else
      ref="detailEl"
    >
      <h4
        v-if="selected"
        class="card-header d-lg-none mb-0"
      >
        {{ selected.scopeLabel }}
      </h4>
      <PveFirewallScopeDetail
        :detail="detail"
        :loading="detailLoading"
        :error="detailError"
        :edit-target="editTarget"
        :guests="guests"
        @changed="$emit('changed')"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { isNarrowScreen, reveal } from '../../../composables/useReveal'
import EmptyState from '../../EmptyState.vue'
import PveFirewallScopeDetail from './PveFirewallScopeDetail.vue'
import type { PveFirewallScopeDetail as ScopeDetail, PveFirewallScopeKind, PveFirewallScopeStatus, PveFirewallTarget } from '../../../types/pveFirewall'

type ScopeRow = PveFirewallScopeStatus & { connectionId: string; connectionName: string; scopeLabel: string }

const props = defineProps<{
  scopes: ScopeRow[]
  selectedKey: string
  detail: ScopeDetail | null
  detailLoading: boolean
  detailError: string
  editTarget?: PveFirewallTarget | null
  guests?: string[]
}>()
const emit = defineEmits<{ select: [connectionId: string, kind: PveFirewallScopeKind, ref: string]; changed: [] }>()

const { t } = useI18n()
const key = (s: ScopeRow): string => `${s.connectionId}:${s.kind}:${s.ref}`

// The detail opens below the list, off a narrow screen: bring it there, again
// once loaded since it is only then tall enough to reach the top.
const detailEl = ref<HTMLElement | null>(null)
const selected = computed(() => props.scopes.find((s) => key(s) === props.selectedKey))
let toReveal = false

function select(s: ScopeRow): void {
  emit('select', s.connectionId, s.kind, s.ref)
  if (!isNarrowScreen()) return
  toReveal = true
  void reveal(() => detailEl.value)
}

watch(() => props.detailLoading, (loading) => {
  if (loading || !toReveal) return
  toReveal = false
  void reveal(() => detailEl.value)
})
</script>
