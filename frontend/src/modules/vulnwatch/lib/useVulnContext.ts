import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getApiErrorMessage } from '../../../api/client'
import { useContextQuery, useSaveContext } from '../queries'

export const CONTEXT_MAX = 20_000

/**
 * The context the owner writes. What is being typed is kept apart from what was
 * read, so that a refresh in the background never replaces it.
 */
export function useVulnContext() {
  const { t } = useI18n()
  const query = useContextQuery()
  const save = useSaveContext()

  /** Null while nothing was typed: the saved text is then shown. */
  const draft = ref<{ body: string; version: number } | null>(null)
  const conflict = ref(false)
  const failure = ref('')
  const saved = ref(false)

  const context = computed(() => query.data.value)
  const body = computed(() => draft.value?.body ?? context.value?.body ?? '')
  const dirty = computed(() => !!draft.value && draft.value.body !== context.value?.body)
  const loadError = computed(() => (query.error.value ? getApiErrorMessage(query.error.value, t('vulnwatch.contextLoadError')) : ''))

  function edit(text: string): void {
    // The version is the one read when typing began: a later one is a conflict.
    draft.value = { body: text, version: draft.value?.version ?? context.value?.version ?? 0 }
    saved.value = false
  }

  async function submit(): Promise<void> {
    if (!draft.value || save.isPending.value) return
    failure.value = ''
    try {
      await save.mutateAsync({ ...draft.value })
      draft.value = null
      saved.value = true
    } catch (e: unknown) {
      if ((e as { response?: { status?: number } }).response?.status === 409) conflict.value = true
      else failure.value = getApiErrorMessage(e, t('vulnwatch.contextSaveError'))
    }
  }

  /** Drops what was typed for the version saved meanwhile. */
  async function reload(): Promise<void> {
    const read = await query.refetch()
    if (read.isError) return
    draft.value = null
    conflict.value = false
  }

  return {
    context, body, dirty, conflict, failure, saved, loadError, loading: query.isPending, saving: save.isPending,
    edit, submit, reload,
  }
}
