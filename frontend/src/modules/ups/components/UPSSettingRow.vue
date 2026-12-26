<template>
  <div
    class="list-group-item"
    :data-test="`setting-${variable.name}`"
  >
    <div class="d-flex flex-wrap align-items-center gap-2">
      <div class="me-auto">
        <div class="d-flex flex-wrap align-items-center gap-2">
          <span class="font-monospace small text-break">{{ variable.name }}</span>
          <UPSRiskBadge :risk="variable.risk" />
        </div>
        <div class="text-secondary small">
          {{ variable.description }}
        </div>
      </div>
      <template v-if="!editing">
        <span class="text-break">{{ variable.value || '—' }}</span>
        <button
          type="button"
          class="btn"
          :disabled="disabled"
          :aria-label="t('ups.changeAria', { name: variable.name })"
          @click="start"
        >
          {{ t('ups.change') }}
        </button>
      </template>
    </div>
    <form
      v-if="editing"
      class="mt-2"
      @submit.prevent="submit"
    >
      <select
        v-if="variable.options.length && !variable.ranges.length"
        v-model="value"
        class="form-select"
        :aria-label="t('ups.newValue', { name: variable.name })"
      >
        <!-- upsd may report a value outside its own list. -->
        <option
          v-if="!variable.options.includes(variable.value)"
          :value="variable.value"
          disabled
        >
          {{ variable.value || t('ups.emptyValue') }}
        </option>
        <option
          v-for="o in variable.options"
          :key="o"
          :value="o"
        >
          {{ o }}
        </option>
      </select>
      <input
        v-else
        v-model="value"
        type="text"
        class="form-control"
        :inputmode="variable.kind === 'text' ? 'text' : 'decimal'"
        :maxlength="variable.max_length || 255"
        :aria-label="t('ups.newValue', { name: variable.name })"
        :aria-describedby="hint ? uid : undefined"
        autocomplete="off"
      >
      <small
        v-if="hint"
        :id="uid"
        class="form-hint"
      >{{ hint }}</small>
      <div class="d-flex gap-2 mt-2">
        <button
          type="submit"
          class="btn btn-primary"
          :disabled="disabled || value === variable.value"
        >
          {{ t('ups.change') }}
        </button>
        <button
          type="button"
          class="btn"
          @click="editing = false"
        >
          {{ t('common.cancel') }}
        </button>
      </div>
    </form>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import type { UPSWritable } from '../../../types/generated'
import UPSRiskBadge from './UPSRiskBadge.vue'

const props = defineProps<{ variable: UPSWritable; disabled: boolean; save: (value: string) => Promise<boolean> }>()
const { t } = useI18n()
const uid = useId()
const editing = ref(false)
const value = ref('')

const hint = computed(() => {
  const { options, ranges, max_length: max } = props.variable
  if (ranges.length) {
    return t('ups.accepted', { ranges: [...ranges.map((r) => t('ups.rangeSpan', { min: r.min, max: r.max })), ...options].join(', ') })
  }
  return props.variable.kind === 'text' && max ? t('ups.maxLength', { n: max }) : ''
})

function start(): void {
  value.value = props.variable.value
  editing.value = true
}

async function submit(): Promise<void> {
  if (await props.save(value.value.trim())) editing.value = false
}
</script>
