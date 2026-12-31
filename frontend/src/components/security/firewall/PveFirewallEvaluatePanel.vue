<template>
  <div class="card">
    <div class="card-header">
      <h3 class="card-title">
        {{ t('firewall.evaluateTitle') }}
      </h3>
    </div>
    <form
      class="card-body row g-3"
      data-test="evaluate-form"
      @submit.prevent="submit"
    >
      <div class="col-md-4">
        <label
          class="form-label required"
          for="eval-connection-id"
        >{{ t('firewall.filters.connection') }}</label>
        <select
          id="eval-connection-id"
          v-model="connectionId"
          class="form-select"
          data-test="eval-connection"
        >
          <option
            v-for="c in connections"
            :key="c.connection_id"
            :value="c.connection_id"
          >
            {{ c.name }}
          </option>
        </select>
      </div>
      <div class="col-md-8">
        <label
          class="form-label required"
          for="eval-guest-id"
        >{{ t('firewall.evalGuest') }}</label>
        <select
          id="eval-guest-id"
          v-model="guest"
          class="form-select"
          data-test="eval-guest"
        >
          <option
            v-for="g in guestOptions"
            :key="g.value"
            :value="g.value"
          >
            {{ g.label }}
          </option>
        </select>
      </div>
      <div class="col-md-5">
        <label
          class="form-label required"
          for="eval-src-id"
        >{{ t('firewall.evalSource') }}</label>
        <input
          id="eval-src-id"
          v-model.trim="src"
          class="form-control"
          placeholder="203.0.113.10"
          data-test="eval-src"
          autocapitalize="none"
          autocorrect="off"
          spellcheck="false"
          inputmode="url"
        >
        <div class="form-hint">
          {{ t('firewall.evalSourceHint') }}
        </div>
      </div>
      <div class="col-md-3">
        <label
          class="form-label required"
          for="eval-proto-id"
        >{{ t('firewall.colProto') }}</label>
        <select
          id="eval-proto-id"
          v-model="proto"
          class="form-select"
          data-test="eval-proto"
        >
          <option value="tcp">
            tcp
          </option>
          <option value="udp">
            udp
          </option>
        </select>
      </div>
      <div class="col-md-4">
        <label
          class="form-label required"
          for="eval-port-id"
        >{{ t('firewall.colPort') }}</label>
        <input
          id="eval-port-id"
          v-model.number="dport"
          type="number"
          min="1"
          max="65535"
          class="form-control"
          data-test="eval-port"
        >
      </div>
      <div class="col-12">
        <button
          type="submit"
          class="btn btn-primary"
          :disabled="!canSubmit || loading"
          data-test="eval-submit"
        >
          {{ t('firewall.evalSubmit') }}
        </button>
      </div>
    </form>

    <div
      v-if="error"
      class="alert alert-danger mx-3"
      role="alert"
    >
      {{ error }}
    </div>
    <div
      v-if="result"
      class="card-body border-top"
      data-test="eval-result"
    >
      <span
        class="badge fs-4"
        :class="resultClass(result.verdict.result)"
      >{{ t(`firewall.result.${result.verdict.result}`) }}</span>
      <div
        v-if="result.verdict.rule"
        class="mt-2"
      >
        {{ result.verdict.default ? t('firewall.evalDefault') : t('firewall.evalRule') }}
        <span class="font-monospace">{{ result.verdict.rule }}</span>
      </div>
      <div
        v-if="result.verdict.reason"
        class="text-muted small mt-1"
      >
        {{ result.verdict.reason }}
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { usePveFirewallEvaluate } from '../../../composables/usePveFirewallEvaluate'
import type { PveFirewallConnection, PveFirewallResult } from '../../../types/pveFirewall'
import type { ProxmoxGuest } from '../../../types/generated'

const props = defineProps<{ connections: PveFirewallConnection[]; guests: ProxmoxGuest[] }>()
const { t } = useI18n()
const { result, loading, error, evaluate } = usePveFirewallEvaluate(t('firewall.evalError'))

const connectionId = ref(props.connections[0]?.connection_id ?? '')
const guest = ref('')
const src = ref('')
const proto = ref('tcp')
const dport = ref<number | undefined>(undefined)

const guestOptions = computed(() =>
  props.guests
    .filter((g) => g.connection_id === connectionId.value)
    .map((g) => ({ value: `${g.node_name}/${g.vmid}`, label: `${g.name} (${g.node_name}/${g.vmid})` })),
)
watch([connectionId, guestOptions], () => {
  if (!guestOptions.value.some((o) => o.value === guest.value)) guest.value = guestOptions.value[0]?.value ?? ''
}, { immediate: true })

const canSubmit = computed(() => !!connectionId.value && !!guest.value && !!src.value && !!dport.value)

function submit(): void {
  if (!canSubmit.value) return
  void evaluate({ connection_id: connectionId.value, guest: guest.value, src: src.value, proto: proto.value, dport: dport.value })
}

function resultClass(r: PveFirewallResult): string {
  if (r === 'allowed') return 'bg-warning-lt text-warning'
  if (r === 'denied') return 'bg-success-lt text-success'
  return 'bg-secondary-lt text-secondary'
}
</script>
