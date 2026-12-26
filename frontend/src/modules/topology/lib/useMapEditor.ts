import { computed, ref, shallowRef, watch, type Ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getApiErrorMessage } from '../../../api/client'
import type { NetworkTopologyConfig } from '../../../types/generated'
import { can } from '../../../shared/auth'
import { useSaveMapConfig } from '../queries'
import { defaultPortSetting, parseConfig, serializeConfig, type ManualService, type MapConfig, type PortSetting } from './config'

const isConflict = (error: unknown): boolean =>
  (error as { response?: { data?: { i18nKey?: string } } }).response?.data?.i18nKey === 'TOPOLOGY_CHANGED'

/**
 * A draft of the map: nothing leaves the page before "Save". The draft keeps the
 * version it was made from, so that the server can refuse to undo somebody
 * else's change.
 */
export function useMapEditor(stored: Ref<NetworkTopologyConfig | undefined>, reload: () => Promise<{ data?: NetworkTopologyConfig; isError: boolean }>) {
  const { t } = useI18n()
  const saving = useSaveMapConfig()
  const base = shallowRef<NetworkTopologyConfig>()
  const draft = ref<MapConfig>(parseConfig(undefined))
  const error = ref('')
  const conflict = ref(false)
  const saved = ref(false)

  function start(config: NetworkTopologyConfig | undefined): void {
    base.value = config
    draft.value = parseConfig(config)
    error.value = ''
    conflict.value = false
  }
  const written = (map: MapConfig, config: NetworkTopologyConfig): string => JSON.stringify(serializeConfig(map, config))
  const dirty = computed(() => Boolean(base.value) && written(draft.value, base.value!) !== written(parseConfig(base.value), base.value!))
  // What is being written is not replaced by what arrives.
  watch(stored, (config) => { if (!dirty.value) start(config) }, { immediate: true })
  watch(dirty, (isDirty) => { if (isDirty) saved.value = false })

  const editable = computed(() => can('network.layout') && Boolean(base.value))

  async function save(): Promise<void> {
    if (!editable.value || !dirty.value || !base.value || saving.isPending.value) return
    error.value = ''
    conflict.value = false
    try {
      start(await saving.mutateAsync(serializeConfig(draft.value, base.value)))
      saved.value = true
    } catch (e) {
      conflict.value = isConflict(e)
      error.value = getApiErrorMessage(e, t('topology.saveError'))
    }
  }
  async function takeStored(): Promise<void> {
    // A failed read still gives the last version known: the draft is worth more.
    const { data, isError } = await reload()
    if (data && !isError) start(data)
    else error.value = t('topology.takeStoredError')
  }

  const portSetting = (hostId: string, port: number): PortSetting => draft.value.ports[hostId]?.[port] ?? defaultPortSetting()
  function setPort(hostId: string, port: number, setting: PortSetting): void {
    draft.value.ports[hostId] = { ...draft.value.ports[hostId], [port]: setting }
  }
  function setService(service: ManualService): void {
    const index = draft.value.services.findIndex((s) => s.id === service.id)
    if (index < 0) draft.value.services.push(service)
    else draft.value.services[index] = service
  }
  function removeService(id: string): void {
    draft.value.services = draft.value.services.filter((s) => s.id !== id)
  }

  return {
    draft, dirty, editable, error, conflict, saved, saving: saving.isPending,
    save, reset: () => { start(stored.value) }, takeStored, portSetting, setPort, setService, removeService,
  }
}

export type MapEditor = ReturnType<typeof useMapEditor>
