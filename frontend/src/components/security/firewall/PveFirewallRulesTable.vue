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
          class="flex-row"
          :class="{ 'text-muted': !r.enable }"
          data-test="rule-row"
          role="row"
        >
          <td
            class="d-none d-md-table-cell"
            role="cell"
          >
            {{ r.pos }}
          </td>
          <td
            class="d-md-none flex-fill overflow-hidden"
            role="cell"
          >
            <div class="d-flex flex-wrap align-items-center gap-2">
              <span class="fw-medium">#{{ r.pos }}</span>
              <span>{{ r.type }}</span>
              <span
                class="badge"
                :class="actionClass(r.action)"
              >{{ r.action }}</span>
              <span
                v-if="!r.enable"
                class="text-muted small"
              >{{ t('firewall.ruleDisabled') }}</span>
            </div>
            <div
              v-if="target(r)"
              class="small text-break"
            >
              {{ target(r) }}
            </div>
            <div
              v-if="r.source"
              class="small font-monospace text-break"
            >
              <span class="text-secondary">{{ t('firewall.colSource') }}</span> {{ r.source }}
            </div>
            <div
              v-if="r.dest"
              class="small font-monospace text-break"
            >
              <span class="text-secondary">{{ t('firewall.colDest') }}</span> {{ r.dest }}
            </div>
            <div
              v-if="r.comment"
              class="small text-secondary text-break"
            >
              {{ r.comment }}
            </div>
          </td>
          <td
            class="d-none d-md-table-cell"
            role="cell"
          >
            {{ r.type }}
          </td>
          <td
            class="d-none d-md-table-cell"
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
            class="font-monospace d-none d-md-table-cell"
            role="cell"
          >
            {{ r.source || '—' }}
          </td>
          <td
            class="font-monospace d-none d-md-table-cell"
            role="cell"
          >
            {{ r.dest || '—' }}
          </td>
          <td
            class="d-none d-md-table-cell"
            role="cell"
          >
            {{ r.proto || r.macro || '—' }}
          </td>
          <td
            class="d-none d-md-table-cell"
            role="cell"
          >
            {{ r.dport || '—' }}
          </td>
          <td
            class="text-muted small d-none d-md-table-cell"
            role="cell"
          >
            {{ r.comment }}
          </td>
          <td
            v-if="editable"
            class="text-md-end text-nowrap"
            role="cell"
          >
            <RowActions
              v-if="isPhone"
              :actions="phoneActions(r, i)"
              :name="`#${r.pos}`"
            />
            <div
              v-else
              class="btn-list justify-content-md-end flex-wrap flex-md-nowrap"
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
import RowActions, { type RowAction } from '../../../shared/ui/RowActions.vue'
import { useMediaQuery } from '../../../composables/useMediaQuery'

const props = defineProps<{ rules: PveFirewallRule[]; editable?: boolean }>()
const emit = defineEmits<{ edit: [rule: PveFirewallRule]; remove: [rule: PveFirewallRule]; move: [rule: PveFirewallRule, delta: number] }>()
const { t } = useI18n()
const isPhone = useMediaQuery('(max-width: 767.98px)')

/** What the rule applies to: macro or protocol, and port. */
function target(r: PveFirewallRule): string {
  return [r.macro || r.proto, r.dport && `${t('firewall.colPort')} ${r.dport}`].filter(Boolean).join(' · ')
}

function phoneActions(r: PveFirewallRule, index: number): RowAction[] {
  return [
    { key: 'up', label: t('firewall.ruleMoveUp'), icon: IconArrowUp, disabled: index === 0, test: 'rule-up', run: () => emit('move', r, -1) },
    { key: 'down', label: t('firewall.ruleMoveDown'), icon: IconArrowDown, disabled: index === props.rules.length - 1, test: 'rule-down', run: () => emit('move', r, 1) },
    { key: 'edit', label: t('firewall.ruleEdit'), icon: IconPencil, test: 'rule-edit', run: () => emit('edit', r) },
    { key: 'delete', label: t('firewall.ruleDelete'), icon: IconTrash, tone: 'danger', test: 'rule-delete', run: () => emit('remove', r) },
  ]
}

function actionClass(action: string): string {
  if (action === 'ACCEPT') return 'bg-success-lt text-success'
  if (action === 'DROP' || action === 'REJECT') return 'bg-danger-lt text-danger'
  return 'bg-secondary-lt text-secondary'
}
</script>
