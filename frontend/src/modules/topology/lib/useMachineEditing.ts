import { ref, type Ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useConfirmDialog } from '../../../composables/useConfirmDialog'
import { defaultPortSetting, dropService, newService, writePort, writeService, type ManualService, type AccessOverride } from './config'
import { portSettings, type ProxyBase, type TopologyMachine, type TopologyRoute } from './topology'
import type { MapEditor } from './useMapEditor'

/** A port of the machine, or a port added by hand: what the dialog edits. */
export type RouteForm = ManualService & { enabled: boolean }

/** How the proxy leads to the port being edited. */
export interface Served {
  domains: string[]
  internet: boolean
  auth: boolean
  /** One per proxy host: what is set applies to each. */
  hosts: ProxyBase[]
  /** An exception is stored: what a route shows is not what one of its domains would show on its own. */
  manual: { internet: boolean; auth: boolean }
}

export interface Editing {
  title: string
  isPort: boolean
  value: RouteForm
  served?: Served
  /** Already stored: there is something to delete. */
  removable?: boolean
}

/** What was changed in the access to the domains of the proxy. */
export type ProxyAccess = AccessOverride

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

  /** How the proxy leads to a port: all its domains, or those of one route. */
  function servedOf(port: number, only?: TopologyRoute): Served | undefined {
    const routes = (only?.npm ? [only] : machine.value.routes).filter((r) => r.port === port && r.npm)
    const first = routes[0]
    // Route by route: two domains of one port may differ without anybody having said anything.
    const saidByHand = (field: 'internet' | 'auth') => routes.some((r) => r.npm!.some((h) => h[field] !== r[field]))
    return first && {
      manual: { internet: saidByHand('internet'), auth: saidByHand('auth') },
      domains: routes.flatMap((r) => r.domains), internet: first.internet, auth: first.auth, hosts: routes.flatMap((r) => r.npm!),
    }
  }

  function edit(port: number, route?: TopologyRoute): void {
    const served = servedOf(port, route)
    const service = serviceAt(port)
    if (service) {
      open({ title: t('topology.editNamed', { name: service.name }), isPort: false, value: { ...service, enabled: true }, served, removable: true })
      return
    }
    const setting = portSettings(editor.current.value, machine.value)[port] ?? defaultPortSetting()
    open({ title: t('topology.editPort', { port }), isPort: true, value: { id: '', tags: '', hostId: machine.value.settingKeys[0]!, internalPort: port, ...setting }, served })
  }

  function add(): void {
    open({ title: t('topology.addPort'), isPort: false, value: { ...newService(machine.value.settingKeys[0]), linkToProxy: false, enabled: true } })
  }

  async function apply(value: RouteForm, proxyAccess?: ProxyAccess): Promise<void> {
    const { isPort, served } = editing.value!
    const { enabled, ...service } = value
    const number = Number(value.internalPort)
    error.value = await editor.commit((map) => {
      const stored = portSettings(map, machine.value)[number]
      const access = { ...stored?.access }
      if (served && proxyAccess) {
        for (const host of served.hosts) {
          const key = host.domain.toLowerCase()
          const override = { ...access[key] }
          for (const field of ['internet', 'auth'] as const) {
            const said = proxyAccess[field]
            if (said === undefined) continue
            // Only what differs is kept: the rest goes on following what is detected.
            if (said === host[field]) delete override[field]
            else override[field] = said
          }
          if (Object.keys(override).length) access[key] = override
          else delete access[key]
        }
      }
      if (isPort) {
        const { id: _id, tags: _tags, hostId: _host, internalPort: _port, access: _access, ...setting } = service as typeof service & { access?: unknown }
        writePort(map, machine.value.settingKeys, number, { ...setting, enabled, ...(Object.keys(access).length && { access }) })
      } else {
        writeService(map, service)
        if (served && proxyAccess) writePort(map, machine.value.settingKeys, number, { ...defaultPortSetting(), ...stored, access: Object.keys(access).length ? access : undefined })
      }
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
