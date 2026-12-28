import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useConfirmDialog } from '../../../composables/useConfirmDialog'
import type { UPSCommand, UPSDetail, UPSWritable } from '../../../types/generated'
import { useUPSControls, useUPSControlWrites } from '../queries'
import { commandLabel, failure } from './ups'

/** The commands and settings of a UPS: each one is confirmed, then sent once. */
export function useUPSControlPanel(ups: () => UPSDetail) {
  const { t } = useI18n()
  const dialog = useConfirmDialog()
  const query = useUPSControls(() => ups().id)
  const { command, variable } = useUPSControlWrites(() => ups().id)
  const actionError = ref('')
  const sent = ref('')
  const error = computed(() => actionError.value || failure(query.error.value, 'ups.controlsLoadError'))
  const busy = computed(() => command.isPending.value || variable.isPending.value)

  /** The only trace of what a command did, on the UPS that give one. */
  const feedback = computed(() => {
    const value = (name: string) => ups().variables.find((v) => v.name === name)?.value
    const test = value('ups.test.result')
    const beeper = value('ups.beeper.status')
    return [test && t('ups.lastTest', { result: test }), beeper && t('ups.beeper', { state: beeper })].filter((x): x is string => !!x)
  })

  /** Asks before anything leaves. A high risk is confirmed by typing the name of the UPS. */
  function confirm(title: string, lines: string[], risk: string, okLabel: string): Promise<boolean> {
    const feeds = ups().hosts.map((h) => h.name).join(', ')
    const atStake = feeds ? t('ups.confirmFeeds', { hosts: feeds }) : t('ups.confirmFeedsUnknown')
    return dialog.confirm({
      title,
      message: (risk === 'low' ? lines : [...lines, atStake]).join('\n\n'),
      okLabel,
      variant: risk === 'low' ? 'warning' : 'danger',
      requiredText: risk === 'high' ? ups().name : undefined,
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

  return { controls: query.data, loading: query.isPending, error, sent, busy, feedback, run, change }
}
