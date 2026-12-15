<template>
  <div class="table-responsive">
    <table class="table table-vcenter table-sm">
      <thead>
        <tr>
          <th>{{ t('firewall.colPos') }}</th>
          <th>{{ t('firewall.colType') }}</th>
          <th>{{ t('firewall.colAction') }}</th>
          <th>{{ t('firewall.colSource') }}</th>
          <th>{{ t('firewall.colDest') }}</th>
          <th>{{ t('firewall.colProto') }}</th>
          <th>{{ t('firewall.colPort') }}</th>
          <th>{{ t('firewall.colComment') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-if="!rules.length">
          <td colspan="8">
            <EmptyState :title="t('firewall.noRules')" />
          </td>
        </tr>
        <tr
          v-for="r in rules"
          :key="r.pos"
          :class="{ 'text-muted': !r.enable }"
          data-test="rule-row"
        >
          <td>{{ r.pos }}</td>
          <td>{{ r.type }}</td>
          <td>
            <span
              class="badge"
              :class="actionClass(r.action)"
            >{{ r.action }}</span>
            <span
              v-if="!r.enable"
              class="text-muted small ms-1"
            >{{ t('firewall.ruleDisabled') }}</span>
          </td>
          <td class="font-monospace">
            {{ r.source || '—' }}
          </td>
          <td class="font-monospace">
            {{ r.dest || '—' }}
          </td>
          <td>{{ r.proto || r.macro || '—' }}</td>
          <td>{{ r.dport || '—' }}</td>
          <td class="text-muted small">
            {{ r.comment }}
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import EmptyState from '../../EmptyState.vue'
import type { PveFirewallRule } from '../../../types/pveFirewall'

defineProps<{ rules: PveFirewallRule[] }>()
const { t } = useI18n()

function actionClass(action: string): string {
  if (action === 'ACCEPT') return 'bg-success-lt text-success'
  if (action === 'DROP' || action === 'REJECT') return 'bg-danger-lt text-danger'
  return 'bg-secondary-lt text-secondary'
}
</script>
