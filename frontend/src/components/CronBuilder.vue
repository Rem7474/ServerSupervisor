<template>
  <div class="border p-3 rounded">
    <div class="d-flex align-items-center justify-content-between mb-2">
      <label
        :for="expertMode ? `${uid}-expression` : undefined"
        class="form-label mb-0"
      >{{ t('common.cronBuilderExpressionLabel') }}</label>
      <div class="btn-group btn-group-sm">
        <button
          type="button"
          class="btn"
          :class="expertMode ? '' : 'btn-secondary'"
          @click="expertMode = false"
        >
          {{ t('common.cronBuilderVisualModeLabel') }}
        </button>
        <button
          type="button"
          class="btn"
          :class="expertMode ? 'btn-secondary' : ''"
          @click="expertMode = true"
        >
          {{ t('common.cronBuilderExpertModeLabel') }}
        </button>
      </div>
    </div>

    <!-- Expert mode: raw input -->
    <div v-if="expertMode">
      <input
        :id="`${uid}-expression`"
        :value="modelValue"
        type="text"
        class="form-control font-monospace"
        placeholder="0 3 * * 1"
        aria-describedby="cron-format-hint"
        autocapitalize="none"
        autocorrect="off"
        spellcheck="false"
        @input="$emit('update:modelValue', ($event.target as HTMLInputElement).value)"
      >
      <div
        id="cron-format-hint"
        class="form-hint"
      >
        {{ t('common.cronBuilderFormatHintPrefix') }}<code>TZ</code>{{ t('common.cronBuilderTzHintSuffix') }}
      </div>
    </div>

    <!-- Visual builder -->
    <div v-else>
      <div class="mb-2">
        <div class="form-label text-secondary small mb-1">
          {{ t('common.cronBuilderFrequencyLabel') }}
        </div>
        <div class="d-flex flex-wrap gap-2">
          <button
            v-for="f in frequencies"
            :key="f.key"
            type="button"
            class="btn btn-sm"
            :class="frequency === f.key ? 'btn-primary' : ''"
            @click="setFrequency(f.key as 'daily' | 'weekly' | 'monthly' | 'custom')"
          >
            {{ f.label }}
          </button>
        </div>
      </div>

      <!-- Days of week (weekly / custom) -->
      <div
        v-if="frequency === 'weekly' || frequency === 'custom'"
        class="mb-2"
      >
        <label
          :for="`${uid}-1`"
          class="form-label text-secondary small mb-1"
        >{{ t('common.cronBuilderDaysLabel') }}</label>
        <div class="d-flex flex-wrap gap-2">
          <label
            v-for="d in daysOfWeek"
            :key="d.value"
            class="form-check form-check-inline mb-0"
          >
            <input
              :id="`${uid}-1`"
              type="checkbox"
              class="form-check-input"
              :checked="selectedDays.includes(d.value)"
              @change="toggleDay(d.value)"
            >
            <span class="form-check-label">{{ d.label }}</span>
          </label>
        </div>
      </div>

      <!-- Day of month (monthly) -->
      <div
        v-if="frequency === 'monthly'"
        class="mb-2"
      >
        <label
          :for="`${uid}-2`"
          class="form-label text-secondary small mb-1"
        >{{ t('common.cronBuilderDayOfMonthLabel') }}</label>
        <select
          :id="`${uid}-2`"
          v-model="dayOfMonth"
          class="form-select form-select-sm w-auto"
          @change="buildCron"
        >
          <option
            v-for="d in 28"
            :key="d"
            :value="d"
          >
            {{ d }}
          </option>
        </select>
      </div>

      <!-- Hour + Minute -->
      <div class="d-flex gap-3 mb-2">
        <div>
          <label
            :for="`${uid}-3`"
            class="form-label text-secondary small mb-1"
          >{{ t('common.cronBuilderHourLabel') }}</label>
          <select
            :id="`${uid}-3`"
            v-model="hour"
            class="form-select form-select-sm"
            @change="buildCron"
          >
            <option
              v-for="h in 24"
              :key="h - 1"
              :value="h - 1"
            >
              {{ String(h - 1).padStart(2, '0') }}
            </option>
          </select>
        </div>
        <div>
          <label
            :for="`${uid}-4`"
            class="form-label text-secondary small mb-1"
          >{{ t('common.cronBuilderMinuteLabel') }}</label>
          <select
            :id="`${uid}-4`"
            v-model="minute"
            class="form-select form-select-sm"
            @change="buildCron"
          >
            <option
              v-for="m in minuteOptions"
              :key="m"
              :value="m"
            >
              {{ String(m).padStart(2, '0') }}
            </option>
          </select>
        </div>
      </div>

      <!-- Preview -->
      <div
        v-if="preview"
        class="form-hint text-primary"
      >
        <IconClock
          :size="14"
          class="me-1"
        />
        {{ preview }}
        <code class="ms-2 text-muted small">{{ modelValue }}</code>
      </div>
      <div class="form-hint">
        {{ t('common.cronBuilderTzHintPrefix') }}<code>TZ</code>{{ t('common.cronBuilderTzHintSuffix') }}
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, onMounted, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconClock } from '@tabler/icons-vue'
import { describeCron } from '../utils/cron'

const uid = useId()

const { t } = useI18n()

const props = withDefaults(defineProps<{
  modelValue?: string
}>(), {
  modelValue: '',
})

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
}>()

const expertMode = ref(false)
const frequency = ref<'daily' | 'weekly' | 'monthly' | 'custom'>('daily')
const selectedDays = ref<number[]>([1])
const hour = ref(3)
const minute = ref(0)
const dayOfMonth = ref(1)

const frequencies = computed(() => [
  { key: 'daily', label: t('common.cronBuilderFreqDaily') },
  { key: 'weekly', label: t('common.cronBuilderFreqWeekly') },
  { key: 'monthly', label: t('common.cronBuilderFreqMonthly') },
  { key: 'custom', label: t('common.cronBuilderFreqCustom') }
])

const daysOfWeek = computed(() => [
  { value: 1, label: t('common.cronBuilderDayMon') },
  { value: 2, label: t('common.cronBuilderDayTue') },
  { value: 3, label: t('common.cronBuilderDayWed') },
  { value: 4, label: t('common.cronBuilderDayThu') },
  { value: 5, label: t('common.cronBuilderDayFri') },
  { value: 6, label: t('common.cronBuilderDaySat') },
  { value: 0, label: t('common.cronBuilderDaySun') }
])

const COMMON_MINUTES = [0, 5, 10, 15, 20, 30, 45, 59]
// The current minute stays selectable when it is not one of the usual ones.
const minuteOptions = computed(() => [...new Set([...COMMON_MINUTES, minute.value])].sort((a, b) => a - b))

const preview = computed(() => describeCron(props.modelValue?.trim() ?? ''))

function buildCron(): void {
  const m = String(minute.value)
  const h = String(hour.value)
  let cron = ''

  if (frequency.value === 'daily') {
    cron = `${m} ${h} * * *`
  } else if (frequency.value === 'weekly') {
    const days = selectedDays.value.length ? selectedDays.value.sort((a, b) => a - b).join(',') : '1'
    cron = `${m} ${h} * * ${days}`
  } else if (frequency.value === 'monthly') {
    cron = `${m} ${h} ${dayOfMonth.value} * *`
  } else if (frequency.value === 'custom') {
    const days = selectedDays.value.length ? selectedDays.value.sort((a, b) => a - b).join(',') : '*'
    cron = `${m} ${h} * * ${days}`
  }

  emit('update:modelValue', cron)
}

function setFrequency(f: 'daily' | 'weekly' | 'monthly' | 'custom'): void {
  frequency.value = f
  if (f === 'weekly' && selectedDays.value.length === 0) {
    selectedDays.value = [1]
  }
  buildCron()
}

function toggleDay(d: number): void {
  const idx = selectedDays.value.indexOf(d)
  if (idx === -1) {
    selectedDays.value = [...selectedDays.value, d]
  } else {
    selectedDays.value = selectedDays.value.filter(x => x !== d)
  }
  buildCron()
}

// Parse incoming cron expression to populate the visual builder
function parseCron(expr: string): void {
  if (!expr) return
  const presets = ['@daily', '@hourly', '@weekly', '@monthly', '@yearly']
  if (presets.includes(expr)) {
    expertMode.value = true
    return
  }
  const parts = expr.split(' ')
  if (parts.length !== 5) {
    expertMode.value = true
    return
  }
  const [min, hr, dom, month, dow] = parts
  const whole = (field: string, lowest: number, highest: number): boolean =>
    /^\d+$/.test(field) && Number(field) >= lowest && Number(field) <= highest
  // Anything the visual fields cannot say (steps, ranges, "every hour") stays
  // text: the first tap in the visual mode would rewrite it.
  const days = dow === '*' ? [] : dow.split(',')
  const representable = whole(min, 0, 59) && whole(hr, 0, 23) && month === '*'
    && days.every((d) => whole(d, 0, 6))
    && (dom === '*' || (dow === '*' && whole(dom, 1, 28)))
  if (!representable) {
    expertMode.value = true
    return
  }
  minute.value = Number(min)
  hour.value = Number(hr)

  if (dom !== '*') {
    frequency.value = 'monthly'
    dayOfMonth.value = Number(dom)
  } else if (!days.length) {
    frequency.value = 'daily'
  } else {
    selectedDays.value = days.map(Number)
    frequency.value = days.length === 1 ? 'weekly' : 'custom'
  }
}

onMounted(() => {
  parseCron(props.modelValue)
})

watch(() => props.modelValue, (_val) => {
  // Only re-parse when switching to visual from expert or on init
  // Don't re-parse on every emit to avoid infinite loop
}, { immediate: false })
</script>


