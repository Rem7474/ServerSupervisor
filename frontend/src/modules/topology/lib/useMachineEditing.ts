import { ref, type Ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useConfirmDialog } from '../../../composables/useConfirmDialog'
import { defaultPortSetting, dropService, newService, writePort, writeService, type ManualService } from './config'
import { portSettings, type TopologyMachine } from './topology'
import type { MapEditor } from './useMapEditor'

/** A port of the machine, or a port added by hand: what the dialog edits. */
export type RouteForm = ManualService & { enabled: boolean }

export interface Editing {
  title: string
  isPort: boolean
  value: RouteForm
}

/** What can be changed from the details of a machine. */
export function useMachineEditing(machine: Ref<TopologyMachine>, editor: MapEditor) {
  const { t } = useI18n()
  const dialog = useConfirmDialog()
  const editing = ref<Editing | null>(null)
  const error = ref('')

  const open = (next: Editing): void => {
    error.value = ''
    editing.value = next
  }
  /** The port added by hand at this number, which is edited in place of the port. */
  const serviceAt = (port: number): ManualService | undefined =>
    editor.current.value.services.find((s) => machine.value.settingKeys.includes(s.hostId) && Number(s.internalPort) === port)

  function edit(port: number): void {
    const service = serviceAt(port)
    if (service) {
      open({ title: t('topology.editNamed', { name: service.name }), isPort: false, value: { ...service, enabled: true } })
      return
    }
    const setting = portSettings(editor.current.value, machine.value)[port] ?? defaultPortSetting()
    open({ title: t('topology.editPort', { port }), isPort: true, value: { id: '', tags: '', hostId: machine.value.settingKeys[0]!, internalPort: port, ...setting } })
  }

  function add(): void {
    open({ title: t('topology.addPort'), isPort: false, value: { ...newService(machine.value.settingKeys[0]), linkToProxy: false, enabled: true } })
  }

  async function apply(value: RouteForm): Promise<void> {
    const isPort = editing.value?.isPort
    const { enabled, ...service } = value
    error.value = await editor.commit((map) => {
      if (!isPort) {
        writeService(map, service)
        return
      }
      const { id: _id, tags: _tags, hostId: _host, internalPort, ...setting } = service
      writePort(map, machine.value.settingKeys, Number(internalPort), { ...setting, enabled })
    })
    if (!error.value) editing.value = null
  }

  async function remove(): Promise<void> {
    const service = editing.value?.value
    if (!service?.id) return
    const ok = await dialog.confirm({
      title: t('topology.removeNamed', { name: service.name }), message: t('topology.removeConfirm', { name: service.name }), variant: 'danger', okLabel: t('common.delete'),
    })
    if (!ok) return
    error.value = await editor.commit((map) => { dropService(map, service.id) })
    if (!error.value) editing.value = null
  }

  return { editing, error, edit, add, apply, remove, close: () => { editing.value = null }, confirming: dialog.isOpen }
}
