import { computed, ref, shallowRef, watch, type Ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getApiErrorMessage } from '../../../api/client'
import type { NetworkTopologyConfig } from '../../../types/generated'
import { can } from '../../../shared/auth'
import { useSaveMapConfig } from '../queries'
import { parseConfig, serializeConfig, type MapConfig } from './config'

const isConflict = (error: unknown): boolean =>
  (error as { response?: { data?: { i18nKey?: string } } }).response?.data?.i18nKey === 'TOPOLOGY_CHANGED'

/**
 * The two ways of changing the map. The configuration tab works on a draft:
 * nothing leaves the page before "Save". A change made from a machine is written
 * at once, on the version last read. Both send that version, so that the server
 * can refuse to undo somebody else's change.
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

  /** The map as saved, which is what the machines show. */
  const current = computed(() => parseConfig(stored.value))
  /** Writing over a map that was only partly read would drop the rest of it. */
  const quickEditable = computed(() => editable.value && !current.value.damaged)

  /** Applies one change to the saved map and writes it. The draft keeps its own changes and gets this one too. */
  async function commit(change: (map: MapConfig) => void): Promise<string> {
    const config = stored.value
    if (!quickEditable.value || !config || saving.isPending.value) return t('topology.saveError')
    const map = parseConfig(config)
    change(map)
    if (written(map, config) === written(parseConfig(config), config)) return ''
    const drafting = dirty.value
    try {
      const next = await saving.mutateAsync(serializeConfig(map, config))
      if (drafting) {
        change(draft.value)
        base.value = next
      } else start(next)
      return ''
    } catch (e) {
      // The next try is made on the version that won.
      if (isConflict(e)) await reload()
      return getApiErrorMessage(e, t('topology.saveError'))
    }
  }

  return {
    draft, current, dirty, editable, quickEditable, error, conflict, saved, saving: saving.isPending,
    save, commit, reset: () => { start(stored.value) }, takeStored,
  }
}

export type MapEditor = ReturnType<typeof useMapEditor>
