<template>
  <div class="mb-3">
    <div class="d-flex align-items-center justify-content-between mb-2">
      <h4 class="mb-0">
        {{ t('firewall.options') }}
      </h4>
      <button
        v-if="editTarget && !editing"
        type="button"
        class="btn btn-sm"
        data-test="options-edit"
        @click="open"
      >
        <IconPencil :size="14" />
        {{ t('firewall.ruleEdit') }}
      </button>
    </div>
    <div
      v-if="error"
      class="alert alert-danger"
      role="alert"
      data-test="options-error"
    >
      {{ error }}
    </div>

    <dl
      v-if="!editing"
      class="row mb-0"
    >
      <template
        v-for="f in fields"
        :key="f.key"
      >
        <template v-if="f.key === 'enable' || current(f) !== undefined">
          <dt class="col-sm-3">
            {{ t(f.label) }}
          </dt>
          <dd class="col-sm-9">
            <span
              v-if="f.type === 'policy'"
              class="badge"
              :class="current(f) === 'ACCEPT' ? 'bg-warning-lt text-warning' : 'bg-secondary-lt text-secondary'"
            >{{ current(f) }}</span>
            <template v-else>
              {{ current(f) ? t('firewall.enabled') : t('firewall.disabled') }}
            </template>
          </dd>
        </template>
      </template>
    </dl>

    <form
      v-else
      class="row g-2"
      data-test="options-form"
      @submit.prevent="save"
    >
      <div
        v-for="f in fields"
        :key="f.key"
        class="col-md-4"
      >
        <label
          :for="`${uid}-${f.key}`"
          class="form-label"
        >{{ t(f.label) }}</label>
        <select
          :id="`${uid}-${f.key}`"
          v-model="draft[f.key]"
          class="form-select form-select-sm"
          :data-test="`option-${f.key}`"
        >
          <option value="">
            {{ t('firewall.optionUnchanged') }}
          </option>
          <template v-if="f.type === 'policy'">
            <option
              v-for="p in f.key === 'policy_forward' ? ['ACCEPT', 'DROP'] : ['ACCEPT', 'DROP', 'REJECT']"
              :key="p"
              :value="p"
            >
              {{ p }}
            </option>
          </template>
          <template v-else>
            <option value="1">
              {{ t('firewall.enabled') }}
            </option>
            <option value="0">
              {{ t('firewall.disabled') }}
            </option>
          </template>
        </select>
      </div>
      <div class="col-12 d-flex gap-2">
        <button
          type="submit"
          class="btn btn-sm btn-primary"
          :disabled="saving || !dirty"
          data-test="options-save"
        >
          {{ t('firewall.save') }}
        </button>
        <button
          type="button"
          class="btn btn-sm"
          @click="editing = false"
        >
          {{ t('common.cancel') }}
        </button>
      </div>
    </form>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconPencil } from '@tabler/icons-vue'
import api from '../../../api'
import { usePveFirewallWrite } from '../../../composables/usePveFirewallWrite'
import type { PveFirewallOptionsInput, PveFirewallScopeKind, PveFirewallSnapshot, PveFirewallTarget } from '../../../types/pveFirewall'

type Options = NonNullable<PveFirewallSnapshot['options']>
interface Field {
  key: keyof Options
  label: string
  type: 'flag' | 'policy'
  kinds: PveFirewallScopeKind[]
}

const props = defineProps<{
  kind: PveFirewallScopeKind
  options?: Options
  revision: string
  editTarget?: PveFirewallTarget | null
}>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const uid = useId()
const { saving, error, write } = usePveFirewallWrite(t('firewall.lockoutTitle'), t('firewall.saveError'))

const all: PveFirewallScopeKind[] = ['cluster', 'node', 'lxc', 'qemu']
const guests: PveFirewallScopeKind[] = ['lxc', 'qemu']
const filtering: PveFirewallScopeKind[] = ['cluster', 'lxc', 'qemu']
const allFields: Field[] = [
  { key: 'enable', label: 'firewall.optEnable', type: 'flag', kinds: all },
  { key: 'policy_in', label: 'firewall.policyIn', type: 'policy', kinds: filtering },
  { key: 'policy_out', label: 'firewall.policyOut', type: 'policy', kinds: filtering },
  { key: 'policy_forward', label: 'firewall.policyForward', type: 'policy', kinds: ['cluster'] },
  { key: 'ebtables', label: 'firewall.optEbtables', type: 'flag', kinds: ['cluster'] },
  { key: 'nftables', label: 'firewall.optNftables', type: 'flag', kinds: ['node'] },
  { key: 'nosmurfs', label: 'firewall.optNosmurfs', type: 'flag', kinds: ['node'] },
  { key: 'dhcp', label: 'firewall.optDhcp', type: 'flag', kinds: guests },
  { key: 'ipfilter', label: 'firewall.optIpfilter', type: 'flag', kinds: guests },
  { key: 'macfilter', label: 'firewall.optMacfilter', type: 'flag', kinds: guests },
  { key: 'ndp', label: 'firewall.optNdp', type: 'flag', kinds: guests },
  { key: 'radv', label: 'firewall.optRadv', type: 'flag', kinds: guests },
]
const fields = computed(() => allFields.filter((f) => f.kinds.includes(props.kind)))
const current = (f: Field): string | number | undefined => props.options?.[f.key]

const editing = ref(false)
const draft = reactive<Record<string, string>>({})
const dirty = computed(() => Object.values(draft).some(Boolean))

function open(): void {
  for (const f of allFields) draft[f.key] = ''
  error.value = ''
  editing.value = true
}

async function save(): Promise<void> {
  const target = props.editTarget
  if (!target) return
  const changes: Record<string, string | boolean> = {}
  for (const f of fields.value) {
    const value = draft[f.key]
    if (value) changes[f.key] = f.type === 'policy' ? value : value === '1'
  }
  const revision = props.revision
  const ok = await write((confirmLockout) =>
    api.setPveFirewallOptions(target, { ...(changes as Partial<PveFirewallOptionsInput>), revision, confirm_lockout: confirmLockout }))
  if (ok) {
    editing.value = false
    emit('changed')
  }
}
</script>
