<template>
  <div v-if="visible">
    <div
      ref="modalRef"
      class="modal modal-blur fade show d-block"
      tabindex="-1"
      role="dialog"
      aria-modal="true"
    >
      <div class="modal-dialog modal-dialog-centered modal-lg modal-dialog-scrollable modal-fullscreen-sm-down">
        <form
          class="modal-content"
          @submit.prevent="submit"
        >
          <div class="modal-header">
            <h5 class="modal-title">
              {{ pos === null ? t('firewall.ruleModalCreate') : t('firewall.ruleModalEdit', { pos }) }}
            </h5>
            <button
              type="button"
              class="btn-close"
              :aria-label="t('common.close')"
              @click="$emit('close')"
            />
          </div>
          <div class="modal-body">
            <div
              class="alert alert-warning"
              role="note"
            >
              {{ t('firewall.ruleRiskWarning') }}
            </div>
            <div
              v-if="error"
              class="alert alert-danger"
              role="alert"
              data-test="rule-error"
            >
              {{ error }}
            </div>
            <div class="row g-3">
              <div class="col-md-4">
                <label
                  :for="`${uid}-type`"
                  class="form-label"
                >{{ t('firewall.fieldType') }}</label>
                <select
                  :id="`${uid}-type`"
                  v-model="form.type"
                  class="form-select"
                  data-test="rule-type"
                  @change="onTypeChange"
                >
                  <option value="in">
                    {{ t('firewall.typeIn') }}
                  </option>
                  <option value="out">
                    {{ t('firewall.typeOut') }}
                  </option>
                  <option
                    v-if="groups.length || isGroupRule"
                    value="group"
                  >
                    {{ t('firewall.typeGroup') }}
                  </option>
                </select>
              </div>
              <div class="col-md-4">
                <label
                  :for="`${uid}-action`"
                  class="form-label"
                >{{ isGroupRule ? t('firewall.fieldGroup') : t('firewall.fieldAction') }}</label>
                <select
                  :id="`${uid}-action`"
                  v-model="form.action"
                  class="form-select"
                >
                  <option
                    v-for="a in isGroupRule ? groups : actions"
                    :key="a"
                    :value="a"
                  >
                    {{ a }}
                  </option>
                </select>
              </div>
              <div class="col-md-4 d-flex align-items-end">
                <label class="form-check mb-2">
                  <input
                    v-model="form.enable"
                    type="checkbox"
                    class="form-check-input"
                  >
                  <span class="form-check-label">{{ t('firewall.fieldEnable') }}</span>
                </label>
              </div>
              <datalist :id="`${uid}-addresses`">
                <option
                  v-for="a in addresses"
                  :key="a"
                  :value="a"
                />
              </datalist>
              <div
                v-if="!isGroupRule"
                class="col-md-6"
              >
                <label
                  :for="`${uid}-source`"
                  class="form-label"
                >{{ t('firewall.fieldSource') }}</label>
                <input
                  :id="`${uid}-source`"
                  v-model="form.source"
                  :list="`${uid}-addresses`"
                  type="text"
                  class="form-control font-monospace"
                  autocapitalize="none"
                  autocorrect="off"
                  spellcheck="false"
                  inputmode="url"
                >
                <div class="form-hint">
                  {{ t('firewall.hintAddr') }}
                </div>
              </div>
              <div
                v-if="!isGroupRule"
                class="col-md-6"
              >
                <label
                  :for="`${uid}-dest`"
                  class="form-label"
                >{{ t('firewall.fieldDest') }}</label>
                <input
                  :id="`${uid}-dest`"
                  v-model="form.dest"
                  :list="`${uid}-addresses`"
                  type="text"
                  class="form-control font-monospace"
                  autocapitalize="none"
                  autocorrect="off"
                  spellcheck="false"
                  inputmode="url"
                >
              </div>
              <div
                v-if="!isGroupRule"
                class="col-md-4"
              >
                <label
                  :for="`${uid}-macro`"
                  class="form-label"
                >{{ t('firewall.fieldMacro') }}</label>
                <select
                  v-if="macros.length"
                  :id="`${uid}-macro`"
                  v-model="form.macro"
                  class="form-select"
                  data-test="rule-macro"
                  @change="onMacroChange"
                >
                  <option value="">
                    {{ t('firewall.macroNone') }}
                  </option>
                  <option
                    v-for="m in macroOptions"
                    :key="m.macro"
                    :value="m.macro"
                  >
                    {{ m.descr ? `${m.macro} — ${m.descr}` : m.macro }}
                  </option>
                </select>
                <input
                  v-else
                  :id="`${uid}-macro`"
                  v-model="form.macro"
                  type="text"
                  class="form-control"
                  data-test="rule-macro"
                  autocapitalize="none"
                  autocorrect="off"
                  spellcheck="false"
                >
                <div class="form-hint">
                  {{ t('firewall.hintMacro') }}
                </div>
              </div>
              <div
                v-if="!isGroupRule"
                class="col-md-2"
              >
                <label
                  :for="`${uid}-proto`"
                  class="form-label"
                >{{ t('firewall.fieldProto') }}</label>
                <select
                  :id="`${uid}-proto`"
                  v-model="form.proto"
                  class="form-select"
                  :disabled="!!form.macro"
                >
                  <option value="">
                    {{ t('firewall.protoAny') }}
                  </option>
                  <option
                    v-for="p in protos"
                    :key="p"
                    :value="p"
                  >
                    {{ p }}
                  </option>
                </select>
              </div>
              <div
                v-if="!isGroupRule"
                class="col-md-3"
              >
                <label
                  :for="`${uid}-dport`"
                  class="form-label"
                >{{ t('firewall.fieldDport') }}</label>
                <input
                  :id="`${uid}-dport`"
                  v-model="form.dport"
                  type="text"
                  class="form-control font-monospace"
                  :disabled="!!form.macro"
                  autocapitalize="none"
                  autocorrect="off"
                  spellcheck="false"
                >
              </div>
              <div
                v-if="!isGroupRule"
                class="col-md-3"
              >
                <label
                  :for="`${uid}-sport`"
                  class="form-label"
                >{{ t('firewall.fieldSport') }}</label>
                <input
                  :id="`${uid}-sport`"
                  v-model="form.sport"
                  type="text"
                  class="form-control font-monospace"
                  :disabled="!!form.macro"
                  autocapitalize="none"
                  autocorrect="off"
                  spellcheck="false"
                >
              </div>
              <div
                v-if="!isGroupRule"
                class="col-12"
              >
                <div class="form-hint mt-0">
                  {{ t('firewall.hintPort') }}
                </div>
              </div>
              <div
                v-if="guestScope"
                class="col-md-4"
              >
                <label
                  :for="`${uid}-iface`"
                  class="form-label"
                >{{ t('firewall.fieldIface') }}</label>
                <select
                  :id="`${uid}-iface`"
                  v-model="form.iface"
                  class="form-select"
                >
                  <option value="">
                    {{ t('firewall.ifaceAny') }}
                  </option>
                  <option
                    v-for="n in 4"
                    :key="n"
                    :value="`net${n - 1}`"
                  >
                    net{{ n - 1 }}
                  </option>
                </select>
              </div>
              <div
                v-if="!isGroupRule"
                class="col-md-4"
              >
                <label
                  :for="`${uid}-log`"
                  class="form-label"
                >{{ t('firewall.fieldLog') }}</label>
                <select
                  :id="`${uid}-log`"
                  v-model="form.log"
                  class="form-select"
                >
                  <option value="">
                    {{ t('firewall.logDefault') }}
                  </option>
                  <option
                    v-for="l in logLevels"
                    :key="l"
                    :value="l"
                  >
                    {{ l }}
                  </option>
                </select>
              </div>
              <div
                v-if="pos === null"
                class="col-md-4"
              >
                <label
                  :for="`${uid}-position`"
                  class="form-label"
                >{{ t('firewall.fieldPosition') }}</label>
                <select
                  :id="`${uid}-position`"
                  v-model="position"
                  class="form-select"
                  data-test="rule-position"
                >
                  <option value="end">
                    {{ t('firewall.positionEnd') }}
                  </option>
                  <option value="top">
                    {{ t('firewall.positionTop') }}
                  </option>
                </select>
              </div>
              <div class="col-12">
                <label
                  :for="`${uid}-comment`"
                  class="form-label"
                >{{ t('firewall.fieldComment') }}</label>
                <input
                  :id="`${uid}-comment`"
                  v-model="form.comment"
                  type="text"
                  class="form-control"
                >
              </div>
              <div
                v-if="visible && previewTarget"
                class="col-12"
              >
                <PveFirewallRulePreview
                  :target="previewTarget"
                  :rule="payload"
                  :edit-pos="pos"
                  :guests="guests"
                />
              </div>
            </div>
          </div>
          <div class="modal-footer">
            <button
              type="button"
              class="btn"
              @click="$emit('close')"
            >
              {{ t('common.cancel') }}
            </button>
            <button
              type="submit"
              class="btn btn-primary"
              :disabled="saving"
              data-test="rule-save"
            >
              <span
                v-if="saving"
                class="spinner-border spinner-border-sm me-2"
              />
              {{ t('firewall.save') }}
            </button>
          </div>
        </form>
      </div>
    </div>
    <div class="modal-backdrop fade show" />
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useModalChrome } from '../../../composables/useModalChrome'
import PveFirewallRulePreview from './PveFirewallRulePreview.vue'
import type { PveFirewallMacro, PveFirewallRuleInput, PveFirewallScopeKind, PveFirewallTarget } from '../../../types/pveFirewall'

const props = withDefaults(defineProps<{
  visible: boolean
  kind: PveFirewallScopeKind
  /** Position of the rule being edited; null creates a new one. */
  pos: number | null
  initial: PveFirewallRuleInput
  saving: boolean
  error: string
  macros?: PveFirewallMacro[]
  /** Aliases and IP sets offered for source and destination. */
  addresses?: string[]
  /** Security groups that can be included; none inside a group. */
  groups?: string[]
  /** Set when the verdict of a connection can be tried before saving. */
  previewTarget?: PveFirewallTarget | null
  /** Guests to try the verdict on, for a security group rule. */
  guests?: string[]
}>(), {
  macros: () => [],
  addresses: () => [],
  groups: () => [],
  previewTarget: null,
  guests: () => [],
})
const emit = defineEmits<{ close: []; save: [rule: PveFirewallRuleInput] }>()

const { t } = useI18n()
const uid = useId()
const modalRef = ref<HTMLElement | null>(null)
useModalChrome(modalRef, () => props.visible, { onClose: () => emit('close') })

const actions = ['ACCEPT', 'DROP', 'REJECT'] as const
const protos = ['tcp', 'udp', 'icmp']
const logLevels = ['nolog', 'info', 'notice', 'warning', 'err', 'crit', 'alert', 'emerg', 'debug']
const guestScope = computed(() => props.kind === 'lxc' || props.kind === 'qemu')

const form = reactive<PveFirewallRuleInput>({ ...props.initial })
const position = ref<'end' | 'top'>('end')
watch(
  () => [props.visible, props.initial] as const,
  () => {
    Object.assign(form, props.initial)
    position.value = 'end'
  },
)

const isGroupRule = computed(() => form.type === 'group')

// The rule's current macro stays selectable even if the list lacks it.
const macroOptions = computed(() =>
  !form.macro || props.macros.some((m) => m.macro === form.macro)
    ? props.macros
    : [{ macro: form.macro, descr: '' }, ...props.macros],
)

function onMacroChange(): void {
  if (form.macro) Object.assign(form, { proto: '', dport: '', sport: '' })
}

function onTypeChange(): void {
  form.action = isGroupRule.value ? (props.groups[0] ?? '') : 'ACCEPT'
}

/** What is saved: a group inclusion carries no match, a new rule its place. */
const payload = computed<PveFirewallRuleInput>(() => {
  const rule: PveFirewallRuleInput = { ...form }
  if (isGroupRule.value) {
    Object.assign(rule, { source: '', dest: '', proto: '', sport: '', dport: '', macro: '', log: '', icmp_type: '' })
  }
  if (props.pos === null && position.value === 'top') rule.pos = 0
  return rule
})

function submit(): void {
  emit('save', payload.value)
}
</script>
