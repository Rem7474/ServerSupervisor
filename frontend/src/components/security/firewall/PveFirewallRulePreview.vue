<template>
  <details data-test="rule-preview">
    <summary class="text-muted">
      {{ t('firewall.previewTitle') }}
    </summary>
    <div class="row g-2 mt-1">
      <div
        v-if="target.group"
        class="col-md-4"
      >
        <label
          :for="`${uid}-guest`"
          class="form-label"
        >{{ t('firewall.evalGuest') }}</label>
        <select
          :id="`${uid}-guest`"
          v-model="guest"
          class="form-select form-select-sm"
          data-test="preview-guest"
        >
          <option
            v-for="g in guests"
            :key="g"
            :value="g"
          >
            {{ g }}
          </option>
        </select>
      </div>
      <div class="col-md-3">
        <label
          :for="`${uid}-src`"
          class="form-label"
        >{{ t('firewall.evalSource') }}</label>
        <input
          :id="`${uid}-src`"
          v-model.trim="src"
          class="form-control form-control-sm"
          placeholder="203.0.113.10"
          data-test="preview-src"
          autocapitalize="none"
          autocorrect="off"
          spellcheck="false"
          inputmode="url"
          @keydown.enter.prevent="run"
        >
      </div>
      <div class="col-md-2">
        <label
          :for="`${uid}-proto`"
          class="form-label"
        >{{ t('firewall.colProto') }}</label>
        <select
          :id="`${uid}-proto`"
          v-model="proto"
          class="form-select form-select-sm"
        >
          <option value="tcp">
            tcp
          </option>
          <option value="udp">
            udp
          </option>
        </select>
      </div>
      <div class="col-md-2">
        <label
          :for="`${uid}-port`"
          class="form-label"
        >{{ t('firewall.colPort') }}</label>
        <input
          :id="`${uid}-port`"
          v-model.number="dport"
          type="number"
          min="1"
          max="65535"
          class="form-control form-control-sm"
          data-test="preview-port"
          @keydown.enter.prevent="run"
        >
      </div>
      <div class="col-md-1 d-flex align-items-end">
        <button
          type="button"
          class="btn btn-sm"
          :disabled="!canRun || loading"
          data-test="preview-run"
          @click="run"
        >
          {{ t('firewall.previewRun') }}
        </button>
      </div>
    </div>
    <div
      v-if="error"
      class="alert alert-danger mt-2 mb-0"
      role="alert"
    >
      {{ error }}
    </div>
    <div
      v-if="result"
      class="mt-2"
      data-test="preview-result"
    >
      <span class="text-muted small me-1">{{ t('firewall.previewNow') }}</span>
      <span
        class="badge"
        :class="resultClass(result.before.result)"
      >{{ t(`firewall.result.${result.before.result}`) }}</span>
      <span class="text-muted small mx-2">→ {{ t('firewall.previewAfter') }}</span>
      <span
        class="badge"
        :class="resultClass(result.after.result)"
      >{{ t(`firewall.result.${result.after.result}`) }}</span>
      <div
        v-if="result.after.rule || result.after.reason"
        class="text-muted small mt-1 font-monospace"
      >
        {{ result.after.rule || result.after.reason }}
      </div>
    </div>
  </details>
</template>

<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import api from '../../../api'
import { getApiErrorMessage } from '../../../api/client'
import type { PveFirewallPreview, PveFirewallResult, PveFirewallRuleInput, PveFirewallTarget } from '../../../types/pveFirewall'

const props = defineProps<{
  target: PveFirewallTarget
  rule: PveFirewallRuleInput
  /** Position of the rule being edited; null for a new one. */
  editPos: number | null
  guests: string[]
}>()
const { t } = useI18n()
const uid = useId()

const guest = ref(props.guests[0] ?? '')
const src = ref('')
const proto = ref('tcp')
const dport = ref<number | undefined>(undefined)
const result = ref<PveFirewallPreview | null>(null)
const loading = ref(false)
const error = ref('')

const canRun = computed(() => !!src.value && !!dport.value && (!props.target.group || !!guest.value))

// A verdict is only valid for the rule and the connection it was asked for.
watch(
  () => JSON.stringify([props.rule, guest.value, src.value, proto.value, dport.value]),
  () => {
    result.value = null
    error.value = ''
  },
)

async function run(): Promise<void> {
  if (!canRun.value) return
  loading.value = true
  error.value = ''
  try {
    result.value = (await api.previewPveFirewallRule(props.target, {
      rule: props.rule,
      edit_pos: props.editPos ?? undefined,
      guest: guest.value,
      src: src.value,
      proto: proto.value,
      dport: dport.value,
    })).data
  } catch (err: unknown) {
    error.value = getApiErrorMessage(err, t('firewall.evalError'))
  } finally {
    loading.value = false
  }
}

function resultClass(r: PveFirewallResult): string {
  if (r === 'allowed') return 'bg-warning-lt text-warning'
  if (r === 'denied') return 'bg-success-lt text-success'
  return 'bg-secondary-lt text-secondary'
}
</script>
