<template>
  <div class="card">
    <div class="card-header">
      <h3 class="card-title">
        {{ t('firewall.title') }}
      </h3>
      <div class="card-options">
        <RouterLink
          to="/security/firewall"
          class="text-decoration-none small"
        >
          {{ t('firewall.openPage') }}
        </RouterLink>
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
      v-else-if="loading && !detail"
      class="card-body"
    >
      <LoadingSkeleton
        variant="table"
        :lines="3"
      />
    </div>
    <EmptyState
      v-else-if="notRecorded"
      :title="t('firewall.notRecorded')"
      data-test="not-recorded"
    />
    <template v-else>
      <div class="card-body pb-0">
        <span
          v-if="detail?.enabled === undefined"
          class="badge bg-secondary-lt text-secondary"
          data-test="state"
        >{{ t('firewall.unknown') }}</span>
        <span
          v-else
          class="badge"
          :class="detail.enabled ? 'bg-success-lt text-success' : 'bg-warning-lt text-warning'"
          data-test="state"
        >{{ detail.enabled ? t('firewall.enabled') : t('firewall.disabled') }}</span>
        <span
          v-if="detail && detail.access_status !== 'ok'"
          class="badge bg-warning-lt text-warning ms-2"
        >{{ t(`firewall.access.${detail.access_status}`) }}</span>
      </div>
      <ul
        v-if="scopeFindings.length"
        class="list-group list-group-flush mt-2"
        data-test="scope-findings"
      >
        <li
          v-for="f in scopeFindings"
          :key="f.code"
          class="list-group-item"
        >
          <span
            class="badge me-2"
            :class="severityBadgeClass(f.severity)"
          >{{ t(`firewall.severity.${f.severity}`) }}</span>
          {{ t(`firewall.codes.${f.code}`) }}
          <span
            v-if="f.detail"
            class="text-muted small"
          > — {{ f.detail }}</span>
        </li>
      </ul>
      <div
        v-else
        class="card-body text-muted small"
      >
        {{ t('firewall.noFindings') }}
      </div>
      <PveFirewallScopeDetail
        :detail="detail"
        :loading="false"
        error=""
      />
    </template>
  </div>
</template>

<script setup lang="ts">
import { onMounted, toRef } from 'vue'
import { useI18n } from 'vue-i18n'
import EmptyState from '../../EmptyState.vue'
import LoadingSkeleton from '../../LoadingSkeleton.vue'
import PveFirewallScopeDetail from './PveFirewallScopeDetail.vue'
import { usePveFirewallForScope } from '../../../composables/usePveFirewallForScope'
import type { PveFirewallScopeKind } from '../../../types/pveFirewall'
import { severityBadgeClass } from '../../../utils/exposure'

const props = defineProps<{ connectionId: string; kind: PveFirewallScopeKind; scopeRef: string }>()
const { t } = useI18n()
const { detail, scopeFindings, loading, error, notRecorded, load } = usePveFirewallForScope(
  toRef(props, 'connectionId'), toRef(props, 'kind'), toRef(props, 'scopeRef'), t('firewall.loadError'),
)
onMounted(() => void load())
</script>
