<template>
  <div>
    <div class="d-flex align-items-center justify-content-between mb-2">
      <h4 class="mb-0">
        <slot name="title">
          {{ t('firewall.rules') }}
        </slot>
      </h4>
      <button
        v-if="editTarget"
        type="button"
        class="btn btn-sm btn-primary"
        data-test="rule-add"
        @click="openCreate"
      >
        <IconPlus :size="14" />
        {{ t('firewall.ruleAdd') }}
      </button>
    </div>
    <div
      v-if="actionError"
      class="alert alert-danger"
      role="alert"
      data-test="rule-action-error"
    >
      {{ actionError }}
    </div>
    <PveFirewallRulesTable
      :rules="rules"
      :editable="!!editTarget"
      @edit="openEdit"
      @remove="removeRule"
      @move="moveRule"
    />
    <PveFirewallRuleModal
      v-if="editTarget"
      :visible="modalOpen"
      :kind="editTarget.kind"
      :pos="editPos"
      :initial="editInitial"
      :saving="saving"
      :error="writeError"
      :macros="macros"
      :addresses="addresses"
      :groups="groups"
      :preview-target="previewTarget"
      :guests="guests"
      @close="modalOpen = false"
      @save="saveRule"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconPlus } from '@tabler/icons-vue'
import PveFirewallRulesTable from './PveFirewallRulesTable.vue'
import PveFirewallRuleModal from './PveFirewallRuleModal.vue'
import { ruleToInput, usePveFirewallRuleEdit } from '../../../composables/usePveFirewallRuleEdit'
import { useConfirmDialog } from '../../../composables/useConfirmDialog'
import type { PveFirewallMacro, PveFirewallRule, PveFirewallRuleInput, PveFirewallTarget } from '../../../types/pveFirewall'

const props = withDefaults(defineProps<{
  rules: PveFirewallRule[]
  /** Revision of the scope these rules were read from. */
  revision: string
  /** Set for an administrator: the rules become editable. */
  editTarget?: PveFirewallTarget | null
  macros?: PveFirewallMacro[]
  addresses?: string[]
  groups?: string[]
  guests?: string[]
}>(), {
  editTarget: null,
  macros: () => [],
  addresses: () => [],
  groups: () => [],
  guests: () => [],
})
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const confirmDialog = useConfirmDialog()
const edit = usePveFirewallRuleEdit(t('firewall.saveError'))
const { saving, error: writeError } = edit

/** Only guest and security group rules change what reaches a guest. */
const previewTarget = computed(() => {
  const target = props.editTarget
  return target && (target.group || target.kind === 'lxc' || target.kind === 'qemu') ? target : null
})

const blankRule: PveFirewallRuleInput = {
  type: 'in', action: 'ACCEPT', enable: true, source: '', dest: '', proto: '', sport: '', dport: '',
  macro: '', iface: '', log: '', comment: '', icmp_type: '',
}
const modalOpen = ref(false)
const editPos = ref<number | null>(null)
const editInitial = ref<PveFirewallRuleInput>({ ...blankRule })
const editRevision = ref('')
const actionError = ref('')

function openCreate(): void {
  writeError.value = ''
  editPos.value = null
  editRevision.value = props.revision
  editInitial.value = { ...blankRule }
  modalOpen.value = true
}

function openEdit(rule: PveFirewallRule): void {
  writeError.value = ''
  editPos.value = rule.pos
  editRevision.value = props.revision
  editInitial.value = ruleToInput(rule)
  modalOpen.value = true
}

async function saveRule(rule: PveFirewallRuleInput): Promise<void> {
  if (!props.editTarget) return
  // Appending does not depend on what is there; any position does.
  const positional = rule.pos !== undefined ? { ...rule, revision: editRevision.value } : rule
  const ok = editPos.value === null
    ? await edit.create(props.editTarget, positional)
    : await edit.update(props.editTarget, editPos.value, { ...rule, revision: editRevision.value })
  if (ok) {
    modalOpen.value = false
    emit('changed')
  } else if (edit.conflict.value) {
    modalOpen.value = false
    reportConflict()
  }
}

/** The list on screen is outdated: say so and show the current one. */
function reportConflict(): void {
  actionError.value = t('firewall.conflict')
  emit('changed')
}

async function removeRule(rule: PveFirewallRule): Promise<void> {
  if (!props.editTarget) return
  const revision = props.revision
  const confirmed = await confirmDialog.confirm({
    title: t('firewall.deleteConfirmTitle'),
    message: t('firewall.deleteConfirmMessage', { pos: rule.pos, action: rule.action }),
    variant: 'danger',
    destructive: true,
  })
  if (!confirmed) return
  actionError.value = ''
  if (await edit.remove(props.editTarget, rule.pos, revision)) emit('changed')
  else if (edit.conflict.value) reportConflict()
  else actionError.value = writeError.value
}

async function moveRule(rule: PveFirewallRule, delta: number): Promise<void> {
  if (!props.editTarget) return
  actionError.value = ''
  if (await edit.move(props.editTarget, rule, delta, props.revision)) emit('changed')
  else if (edit.conflict.value) reportConflict()
  else actionError.value = writeError.value
}
</script>
