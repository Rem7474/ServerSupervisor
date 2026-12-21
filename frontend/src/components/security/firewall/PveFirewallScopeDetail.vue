<template>
  <div data-test="scope-detail">
    <div
      v-if="loading"
      class="card-body"
    >
      <LoadingSkeleton
        variant="table"
        :lines="4"
      />
    </div>
    <div
      v-else-if="error"
      class="alert alert-danger m-3"
      role="alert"
    >
      {{ error }}
    </div>
    <EmptyState
      v-else-if="detail && !detail.snapshot"
      :title="t('firewall.unreadableScope')"
      data-test="unreadable-scope"
    />
    <div
      v-else-if="snapshot"
      class="card-body"
    >
      <h4 class="mb-2">
        {{ t('firewall.options') }}
      </h4>
      <dl class="row mb-3">
        <dt class="col-sm-3">
          {{ t('firewall.optEnable') }}
        </dt>
        <dd class="col-sm-9">
          {{ snapshot.options?.enable ? t('firewall.enabled') : t('firewall.disabled') }}
        </dd>
        <template
          v-for="p in policies"
          :key="p.key"
        >
          <template v-if="snapshot.options?.[p.key]">
            <dt class="col-sm-3">
              {{ t(p.label) }}
            </dt>
            <dd class="col-sm-9">
              <span
                class="badge"
                :class="snapshot.options[p.key] === 'ACCEPT' ? 'bg-warning-lt text-warning' : 'bg-secondary-lt text-secondary'"
              >{{ snapshot.options[p.key] }}</span>
            </dd>
          </template>
        </template>
      </dl>

      <div class="d-flex align-items-center justify-content-between mb-2">
        <h4 class="mb-0">
          {{ t('firewall.rules') }}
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
        :rules="snapshot.rules ?? []"
        :editable="!!editTarget"
        @edit="openEdit"
        @remove="removeRule"
        @move="moveRule"
      />

      <template v-if="snapshot.ipsets?.length">
        <h4 class="mt-4 mb-2">
          {{ t('firewall.ipsets') }}
        </h4>
        <ul class="list-unstyled">
          <li
            v-for="s in snapshot.ipsets"
            :key="s.name"
            data-test="ipset"
          >
            <span class="fw-medium">{{ s.name }}</span>
            <span class="text-muted small"> · {{ t('firewall.entries', { count: s.entries?.length ?? 0 }, s.entries?.length ?? 0) }}</span>
            <div class="text-muted small font-monospace">
              {{ (s.entries ?? []).map((e) => e.cidr).join(', ') }}
            </div>
          </li>
        </ul>
      </template>

      <template v-if="snapshot.aliases?.length">
        <h4 class="mt-4 mb-2">
          {{ t('firewall.aliases') }}
        </h4>
        <ul class="list-unstyled font-monospace small">
          <li
            v-for="a in snapshot.aliases"
            :key="a.name"
          >
            {{ a.name }} = {{ a.cidr }}
          </li>
        </ul>
      </template>

      <template v-if="snapshot.groups?.length">
        <h4 class="mt-4 mb-2">
          {{ t('firewall.groups') }}
        </h4>
        <div
          v-for="g in snapshot.groups"
          :key="g.group"
          class="mb-3"
        >
          <div class="fw-medium">
            {{ g.group }}
            <span class="text-muted small">· {{ t('firewall.rulesCount', { count: g.rules?.length ?? 0 }, g.rules?.length ?? 0) }}</span>
          </div>
          <PveFirewallRulesTable :rules="g.rules ?? []" />
        </div>
      </template>

      <template v-if="nics.length">
        <h4 class="mt-4 mb-2">
          {{ t('firewall.nics') }}
        </h4>
        <ul class="list-unstyled">
          <li
            v-for="[nic, on] in nics"
            :key="nic"
          >
            <span class="font-monospace">{{ nic }}</span>
            <span
              class="badge ms-2"
              :class="on ? 'bg-success-lt text-success' : 'bg-secondary-lt text-secondary'"
            >{{ on ? t('firewall.nicFirewallOn') : t('firewall.nicFirewallOff') }}</span>
          </li>
        </ul>
      </template>
    </div>
    <PveFirewallRuleModal
      v-if="editTarget"
      :visible="modalOpen"
      :kind="editTarget.kind"
      :pos="editPos"
      :initial="editInitial"
      :saving="saving"
      :error="writeError"
      @close="modalOpen = false"
      @save="saveRule"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconPlus } from '@tabler/icons-vue'
import EmptyState from '../../EmptyState.vue'
import LoadingSkeleton from '../../LoadingSkeleton.vue'
import PveFirewallRulesTable from './PveFirewallRulesTable.vue'
import PveFirewallRuleModal from './PveFirewallRuleModal.vue'
import { ruleToInput, usePveFirewallRuleEdit } from '../../../composables/usePveFirewallRuleEdit'
import { useConfirmDialog } from '../../../composables/useConfirmDialog'
import type { PveFirewallRule, PveFirewallRuleInput, PveFirewallScopeDetail, PveFirewallTarget } from '../../../types/pveFirewall'

const props = defineProps<{
  detail: PveFirewallScopeDetail | null
  loading: boolean
  error: string
  /** Set for an administrator: the rules of this scope become editable. */
  editTarget?: PveFirewallTarget | null
}>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const confirmDialog = useConfirmDialog()
const edit = usePveFirewallRuleEdit(t('firewall.saveError'))
const { saving, error: writeError } = edit

const snapshot = computed(() => props.detail?.snapshot ?? null)
const nics = computed(() => Object.entries(snapshot.value?.nics ?? {}))
const policies = [
  { key: 'policy_in', label: 'firewall.policyIn' },
  { key: 'policy_out', label: 'firewall.policyOut' },
  { key: 'policy_forward', label: 'firewall.policyForward' },
] as const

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
  editInitial.value = { ...blankRule }
  modalOpen.value = true
}

function openEdit(rule: PveFirewallRule): void {
  writeError.value = ''
  editPos.value = rule.pos
  editRevision.value = props.detail?.revision ?? ''
  editInitial.value = ruleToInput(rule)
  modalOpen.value = true
}

async function saveRule(rule: PveFirewallRuleInput): Promise<void> {
  if (!props.editTarget) return
  const ok = editPos.value === null
    ? await edit.create(props.editTarget, rule)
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
  const revision = props.detail?.revision ?? ''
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
  if (await edit.move(props.editTarget, rule, delta, props.detail?.revision ?? '')) emit('changed')
  else if (edit.conflict.value) reportConflict()
  else actionError.value = writeError.value
}
</script>
