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
          <th
            v-if="editable"
            class="text-end"
          >
            {{ t('firewall.colActions') }}
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-if="!rules.length">
          <td :colspan="editable ? 9 : 8">
            <EmptyState :title="t('firewall.noRules')" />
          </td>
        </tr>
        <tr
          v-for="(r, i) in rules"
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
          <td
            v-if="editable"
            class="text-end text-nowrap"
          >
            <button
              type="button"
              class="btn btn-icon btn-sm btn-ghost-secondary"
              :title="t('firewall.ruleMoveUp')"
              :aria-label="t('firewall.ruleMoveUp')"
              :disabled="i === 0"
              data-test="rule-up"
              @click="$emit('move', r, -1)"
            >
              <IconArrowUp :size="14" />
            </button>
            <button
              type="button"
              class="btn btn-icon btn-sm btn-ghost-secondary"
              :title="t('firewall.ruleMoveDown')"
              :aria-label="t('firewall.ruleMoveDown')"
              :disabled="i === rules.length - 1"
              data-test="rule-down"
              @click="$emit('move', r, 1)"
            >
              <IconArrowDown :size="14" />
            </button>
            <button
              type="button"
              class="btn btn-icon btn-sm btn-ghost-secondary"
              :title="t('firewall.ruleEdit')"
              :aria-label="t('firewall.ruleEdit')"
              data-test="rule-edit"
              @click="$emit('edit', r)"
            >
              <IconPencil :size="14" />
            </button>
            <button
              type="button"
              class="btn btn-icon btn-sm btn-ghost-danger"
              :title="t('firewall.ruleDelete')"
              :aria-label="t('firewall.ruleDelete')"
              data-test="rule-delete"
              @click="$emit('remove', r)"
            >
              <IconTrash :size="14" />
            </button>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { IconArrowDown, IconArrowUp, IconPencil, IconTrash } from '@tabler/icons-vue'
import EmptyState from '../../EmptyState.vue'
import type { PveFirewallRule } from '../../../types/pveFirewall'

defineProps<{ rules: PveFirewallRule[]; editable?: boolean }>()
defineEmits<{ edit: [rule: PveFirewallRule]; remove: [rule: PveFirewallRule]; move: [rule: PveFirewallRule, delta: number] }>()
const { t } = useI18n()

function actionClass(action: string): string {
  if (action === 'ACCEPT') return 'bg-success-lt text-success'
  if (action === 'DROP' || action === 'REJECT') return 'bg-danger-lt text-danger'
  return 'bg-secondary-lt text-secondary'
}
</script>
