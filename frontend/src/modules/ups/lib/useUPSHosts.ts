import { ref } from 'vue'
import { useHostsStore } from '../../../stores/hosts'
import type { UPS } from '../../../types/generated'
import { useUPSWrites } from '../queries'
import { failure } from './ups'

/** The hosts a UPS feeds, and the form that changes them. */
export function useUPSHosts(ups: () => UPS) {
  const store = useHostsStore()
  const { setHosts } = useUPSWrites()
  const editing = ref(false)
  const selected = ref<string[]>([])
  const error = ref('')

  function start(): void {
    selected.value = ups().hosts.map((h) => h.id)
    error.value = ''
    editing.value = true
    void store.fetchHosts()
  }

  async function save(): Promise<void> {
    error.value = ''
    try {
      await setHosts.mutateAsync({ id: ups().id, hostIds: selected.value })
      editing.value = false
    } catch (e: unknown) {
      error.value = failure(e, 'ups.actionError')
    }
  }

  return { store, editing, selected, error, saving: setHosts.isPending, start, save }
}
