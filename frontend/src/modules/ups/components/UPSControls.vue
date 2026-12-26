<template>
  <div>
    <div
      v-if="error"
      class="alert alert-danger"
      role="alert"
      data-test="controls-error"
    >
      {{ error }}
    </div>
    <div
      v-if="sent"
      class="alert alert-info"
      role="status"
      data-test="controls-sent"
    >
      {{ sent }}
    </div>
    <LoadingSkeleton
      v-if="query.isPending.value"
      variant="list"
    />
    <template v-if="controls">
      <div
        v-if="!controls.can_write"
        class="alert alert-warning"
        role="status"
      >
        {{ t('ups.noUserHint') }}
        <router-link
          to="/settings?tab=integrations"
          class="alert-link"
        >
          {{ t('ups.openConnections') }}
        </router-link>
      </div>
      <div class="row row-cards">
        <div class="col-lg-6">
          <div class="card">
            <div class="card-header d-block">
              <h3 class="card-title">
                {{ t('ups.commandsTitle') }}
              </h3>
              <div
                v-if="feedback.length"
                class="text-secondary small"
              >
                {{ feedback.join(' · ') }}
              </div>
            </div>
            <div class="list-group list-group-flush">
              <div
                v-for="c in controls.commands"
                :key="c.name"
                class="list-group-item d-flex align-items-center gap-2"
                :data-test="`command-${c.name}`"
              >
                <div class="me-auto">
                  <div class="d-flex flex-wrap align-items-center gap-2">
                    {{ commandLabel(c.name) }}
                    <UPSRiskBadge :risk="c.risk" />
                  </div>
                  <div class="text-secondary small">
                    {{ commandHint(c.name) }}
                  </div>
                </div>
                <button
                  type="button"
                  class="btn flex-shrink-0"
                  :disabled="!controls.can_write || busy"
                  :aria-label="`${t('ups.send')} : ${commandLabel(c.name)}`"
                  @click="run(c)"
                >
                  {{ t('ups.send') }}
                </button>
              </div>
            </div>
            <EmptyState
              v-if="!controls.commands.length"
              :title="t('ups.noCommands')"
            />
          </div>
        </div>
        <div class="col-lg-6">
          <div class="card">
            <div class="card-header">
              <h3 class="card-title">
                {{ t('ups.settingsTitle') }}
              </h3>
            </div>
            <div class="list-group list-group-flush">
              <UPSSettingRow
                v-for="v in controls.variables"
                :key="v.name"
                :variable="v"
                :disabled="!controls.can_write || busy"
                :save="(value: string) => change(v, value)"
              />
            </div>
            <EmptyState
              v-if="!controls.variables.length"
              :title="t('ups.noSettings')"
            />
          </div>
        </div>
      </div>
      <details
        v-if="controls.blocked.length"
        class="mt-3 text-secondary"
        data-test="blocked"
      >
        <summary>{{ t('ups.blockedTitle', { n: controls.blocked.length }, controls.blocked.length) }}</summary>
        <p class="small mt-2 mb-1">
          {{ t('ups.blockedHint') }}
        </p>
        <span class="font-monospace small text-break">{{ controls.blocked.join(', ') }}</span>
      </details>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import EmptyState from '../../../components/EmptyState.vue'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import { useConfirmDialog } from '../../../composables/useConfirmDialog'
import type { UPSCommand, UPSDetail, UPSWritable } from '../../../types/generated'
import { commandHint, commandLabel, failure } from '../lib/ups'
import { useUPSControls, useUPSControlWrites } from '../queries'
import UPSRiskBadge from './UPSRiskBadge.vue'
import UPSSettingRow from './UPSSettingRow.vue'

const props = defineProps<{ ups: UPSDetail }>()
const { t } = useI18n()
const dialog = useConfirmDialog()
const query = useUPSControls(() => props.ups.id)
const { command, variable } = useUPSControlWrites(() => props.ups.id)
const controls = query.data
const actionError = ref('')
const sent = ref('')
const error = computed(() => actionError.value || failure(query.error.value, 'ups.controlsLoadError'))
const busy = computed(() => command.isPending.value || variable.isPending.value)

/** The only trace of what a command did, on the UPS that give one. */
const feedback = computed(() => {
  const value = (name: string) => props.ups.variables.find((v) => v.name === name)?.value
  const test = value('ups.test.result')
  const beeper = value('ups.beeper.status')
  return [test && t('ups.lastTest', { result: test }), beeper && t('ups.beeper', { state: beeper })].filter((x): x is string => !!x)
})

/** Asks before anything leaves. A high risk is confirmed by typing the name of the UPS. */
function confirm(title: string, lines: string[], risk: string, okLabel: string): Promise<boolean> {
  const feeds = props.ups.hosts.map((h) => h.name).join(', ')
  const atStake = feeds ? t('ups.confirmFeeds', { hosts: feeds }) : t('ups.confirmFeedsUnknown')
  return dialog.confirm({
    title,
    message: (risk === 'low' ? lines : [...lines, atStake]).join('\n\n'),
    okLabel,
    variant: risk === 'low' ? 'warning' : 'danger',
    requiredText: risk === 'high' ? props.ups.name : undefined,
  })
}

async function send(name: string, request: () => Promise<unknown>): Promise<boolean> {
  actionError.value = ''
  sent.value = ''
  try {
    await request()
    sent.value = t('ups.sent', { name })
    return true
  } catch (e: unknown) {
    actionError.value = failure(e, 'ups.actionError')
    return false
  }
}

async function run(c: UPSCommand): Promise<void> {
  const label = commandLabel(c.name)
  const what = c.risk === 'low' ? 'ups.confirmLow' : c.name === 'test.battery.start.quick' ? 'ups.confirmQuick' : 'ups.confirmDeep'
  if (!await confirm(t('ups.confirmCommand', { name: label }), [t(what)], c.risk, t('ups.send'))) return
  await send(label, () => command.mutateAsync({ command: c.name, acknowledge_risk: c.risk !== 'low' }))
}

async function change(v: UPSWritable, value: string): Promise<boolean> {
  const lines = [t('ups.confirmValue', { old: v.value || t('ups.emptyValue'), new: value || t('ups.emptyValue') })]
  if (v.risk !== 'low') lines.push(t('ups.confirmSettingRisk'))
  if (!await confirm(t('ups.confirmSetting', { name: v.name }), lines, v.risk, t('ups.change'))) return false
  return send(v.name, () => variable.mutateAsync({ name: v.name, value, acknowledge_risk: v.risk !== 'low' }))
}
</script>
