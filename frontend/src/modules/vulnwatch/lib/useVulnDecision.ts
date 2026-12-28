import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getApiErrorMessage } from '../../../api/client'
import { useConfirmDialog } from '../../../composables/useConfirmDialog'
import dayjs from '../../../utils/dayjs'
import type { Vulnerability } from '../../../types/generated'
import { useItemWrites } from '../queries'

export const REASON_MAX = 500
export const COMMENT_MAX = 2000

/** The risk the owner accepts on one line, and their comment. */
export function useVulnDecision(item: () => Vulnerability) {
  const { t } = useI18n()
  const { confirm } = useConfirmDialog()
  const writes = useItemWrites()
  const today = dayjs().format('YYYY-MM-DD')

  /** Null while the form is closed. Its priority is the one shown when it opened. */
  const form = ref<{ reason: string; reviewOn: string; priority: string } | null>(null)
  const failure = ref('')

  function open(): void {
    const { decision, priority } = item()
    const reviewOn = decision?.review_on ?? ''
    failure.value = ''
    form.value = { reason: decision?.reason ?? '', reviewOn: reviewOn >= today ? reviewOn : '', priority }
  }

  function cancel(): void {
    form.value = null
    failure.value = ''
  }

  async function submit(): Promise<void> {
    if (!form.value?.reason.trim() || writes.accept.isPending.value) return
    const { reason, reviewOn, priority } = form.value
    failure.value = ''
    try {
      await writes.accept.mutateAsync({ id: item().id, update: { reason: reason.trim().replace(/\s+/g, ' '), priority, review_on: reviewOn || undefined } })
      form.value = null
    } catch (e: unknown) {
      failure.value = getApiErrorMessage(e, t('vulnwatch.decisionError'))
      // The line was read again: what is shown now is what the next try accepts.
      if (form.value) form.value.priority = item().priority
    }
  }

  async function revoke(): Promise<void> {
    const ok = await confirm({
      title: t('vulnwatch.revokeTitle'),
      message: t('vulnwatch.revokeMessage', { product: item().product }),
      okLabel: t('vulnwatch.revoke'),
    })
    if (!ok) return
    failure.value = ''
    try {
      await writes.revoke.mutateAsync(item().id)
      form.value = null
    } catch (e: unknown) {
      failure.value = getApiErrorMessage(e, t('vulnwatch.decisionError'))
    }
  }

  /** Null while nothing was typed: the saved comment is then shown. */
  const draft = ref<string | null>(null)
  const comment = computed(() => draft.value ?? item().owner_comment)
  const commentDirty = computed(() => draft.value !== null && draft.value !== item().owner_comment)
  const commentFailure = ref('')

  async function saveComment(): Promise<void> {
    if (!commentDirty.value || writes.comment.isPending.value) return
    commentFailure.value = ''
    try {
      await writes.comment.mutateAsync({ id: item().id, text: comment.value })
      draft.value = null
    } catch (e: unknown) {
      commentFailure.value = getApiErrorMessage(e, t('vulnwatch.commentError'))
    }
  }

  return {
    today, form, failure, open, cancel, submit, revoke, saving: writes.accept.isPending,
    draft, comment, commentDirty, commentFailure, saveComment, savingComment: writes.comment.isPending,
  }
}
