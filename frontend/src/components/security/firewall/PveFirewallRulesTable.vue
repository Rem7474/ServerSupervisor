<template>
  <div class="table-responsive">
    <table
      class="table table-vcenter table-sm table-mobile-md"
      role="table"
    >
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
      <tbody role="rowgroup">
        <tr v-if="!rules.length">
          <td :colspan="editable ? 9 : 8">
            <EmptyState :title="t('firewall.noRules')" />
          </td>
        </tr>
        <tr
          v-for="(r, i) in rules"
          :key="r.pos"
          class="flex-row flex-wrap"
          :class="{ 'text-muted': !r.enable }"
          data-test="rule-row"
          role="row"
        >
          <td
            class="flex-fill order-first"
            role="cell"
          >
            {{ r.pos }}
          </td>
          <td
            class="flex-fill order-first"
            role="cell"
          >
            {{ r.type }}
          </td>
          <td
            class="flex-fill order-first"
            role="cell"
          >
            <span
              class="badge"
              :class="actionClass(r.action)"
            >{{ r.action }}</span>
            <span
              v-if="!r.enable"
              class="text-muted small ms-1"
            >{{ t('firewall.ruleDisabled') }}</span>
          </td>
          <td
            class="font-monospace col-6 col-md-auto"
            :class="{ 'd-none d-md-table-cell': !r.source }"
            :data-label="t('firewall.colSource')"
            role="cell"
          >
            {{ r.source || '—' }}
          </td>
          <td
            class="font-monospace col-6 col-md-auto"
            :class="{ 'd-none d-md-table-cell': !r.dest }"
            :data-label="t('firewall.colDest')"
            role="cell"
          >
            {{ r.dest || '—' }}
          </td>
          <td
            class="flex-fill order-first"
            role="cell"
          >
            {{ r.proto || r.macro || '—' }}
          </td>
          <td
            class="flex-fill"
            :class="{ 'd-none d-md-table-cell': !r.dport }"
            role="cell"
            :data-label="t('firewall.colPort')"
          >
            {{ r.dport || '—' }}
          </td>
          <td
            class="text-muted small col-12 col-md-auto"
            :class="{ 'd-none d-md-table-cell': !r.comment }"
            role="cell"
          >
            {{ r.comment }}
          </td>
          <td
            v-if="editable"
            class="text-md-end text-nowrap col-12 col-md-auto"
            role="cell"
          >
            <div class="btn-list justify-content-md-end flex-wrap flex-md-nowrap">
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
            </div>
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
