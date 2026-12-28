import { computed, ref, watch, type Ref } from 'vue'
import { errorText } from './pullrequests'
import type { GitRepositoryChoice, GitRepositoryOption } from '../../../types/generated'
import { useAccountRepositories, useConnectionWrites } from '../queries'

/** The ticks of the repositories of an account; only what changed is sent. */
export function useRepositoryChoice(accountId: Readonly<Ref<string>>, onSaved: () => void) {
  const query = useAccountRepositories(accountId)
  const { select } = useConnectionWrites()
  const changes = ref(new Map<string, { tracked: boolean; visible: boolean }>())
  const search = ref('')
  const failure = ref('')
  watch(accountId, () => { changes.value = new Map(); search.value = ''; failure.value = '' })

  const all = computed(() => (query.data.value ?? []).map((o: GitRepositoryOption) => {
    const change = changes.value.get(o.full_name)
    return { ...o, tracked: change?.tracked ?? o.tracked, claude_visible: change?.visible ?? o.claude_visible }
  }))
  const shown = computed(() => {
    const wanted = search.value.trim().toLowerCase()
    return wanted ? all.value.filter((o) => o.full_name.toLowerCase().includes(wanted)) : all.value
  })
  const count = computed(() => all.value.filter((o) => o.tracked).length)

  function set(option: GitRepositoryOption, tracked: boolean, visible: boolean): void {
    changes.value.set(option.full_name, { tracked, visible })
  }

  async function save(): Promise<void> {
    const saved = new Map((query.data.value ?? []).map((o) => [o.full_name, o]))
    const repositories: GitRepositoryChoice[] = []
    for (const [name, change] of changes.value) {
      const before = saved.get(name)
      if (!before) continue
      const moved = change.tracked !== before.tracked || (change.tracked && change.visible !== before.claude_visible)
      if (moved) repositories.push({ full_name: name, tracked: change.tracked, claude_visible: change.visible })
    }
    failure.value = ''
    try {
      if (repositories.length) await select.mutateAsync({ id: accountId.value, repositories })
      onSaved()
    } catch (e: unknown) {
      failure.value = errorText(e, 'save')
    }
  }

  return {
    shown, all, count, search, set, save, saving: select.isPending,
    loading: query.isPending,
    loadFailed: query.isError,
    failure: computed(() => failure.value || errorText(query.error.value, 'load')),
  }
}
