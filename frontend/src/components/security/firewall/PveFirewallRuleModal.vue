<template>
  <div v-if="visible">
    <div
      ref="modalRef"
      class="modal modal-blur fade show d-block"
      tabindex="-1"
      role="dialog"
      aria-modal="true"
    >
      <div class="modal-dialog modal-dialog-centered modal-lg">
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
                >
                  <option value="in">
                    {{ t('firewall.typeIn') }}
                  </option>
                  <option value="out">
                    {{ t('firewall.typeOut') }}
                  </option>
                </select>
              </div>
              <div class="col-md-4">
                <label
                  :for="`${uid}-action`"
                  class="form-label"
                >{{ t('firewall.fieldAction') }}</label>
                <select
                  :id="`${uid}-action`"
                  v-model="form.action"
                  class="form-select"
                >
                  <option
                    v-for="a in actions"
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
              <div class="col-md-6">
                <label
                  :for="`${uid}-source`"
                  class="form-label"
                >{{ t('firewall.fieldSource') }}</label>
                <input
                  :id="`${uid}-source`"
                  v-model="form.source"
                  type="text"
                  class="form-control font-monospace"
                >
                <div class="form-hint">
                  {{ t('firewall.hintAddr') }}
                </div>
              </div>
              <div class="col-md-6">
                <label
                  :for="`${uid}-dest`"
                  class="form-label"
                >{{ t('firewall.fieldDest') }}</label>
                <input
                  :id="`${uid}-dest`"
                  v-model="form.dest"
                  type="text"
                  class="form-control font-monospace"
                >
              </div>
              <div class="col-md-4">
                <label
                  :for="`${uid}-macro`"
                  class="form-label"
                >{{ t('firewall.fieldMacro') }}</label>
                <input
                  :id="`${uid}-macro`"
                  v-model="form.macro"
                  type="text"
                  class="form-control"
                >
                <div class="form-hint">
                  {{ t('firewall.hintMacro') }}
                </div>
              </div>
              <div class="col-md-2">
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
              <div class="col-md-3">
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
                >
              </div>
              <div class="col-md-3">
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
                >
              </div>
              <div class="col-12">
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
              <div class="col-md-4">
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
import type { PveFirewallRuleInput, PveFirewallScopeKind } from '../../../types/pveFirewall'

const props = defineProps<{
  visible: boolean
  kind: PveFirewallScopeKind
  /** Position of the rule being edited; null creates a new one. */
  pos: number | null
  initial: PveFirewallRuleInput
  saving: boolean
  error: string
}>()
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
watch(
  () => [props.visible, props.initial] as const,
  () => Object.assign(form, props.initial),
)

function submit(): void {
  emit('save', { ...form })
}
</script>
