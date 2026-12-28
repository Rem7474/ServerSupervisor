import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getApiErrorMessage } from '../../../api/client'
import { useConfirmDialog } from '../../../composables/useConfirmDialog'
import { useQueryParam } from '../../../shared/lib/useQueryParam'
import type { Vulnerability } from '../../../types/generated'
import { useItemWrites } from '../queries'

/** The line whose detail is open (?item=), and its removal. */
export function useVulnDetail(items: () => Vulnerability[]) {
  const { t } = useI18n()
  const { confirm } = useConfirmDialog()
  const { remove } = useItemWrites()
  const id = useQueryParam<string>('item', '')
  const item = computed(() => items().find((v) => String(v.id) === id.value))
  const failure = ref('')
  watch(id, () => { failure.value = '' })

  function show(line: number): void {
    id.value = String(line)
  }

  function close(): void {
    id.value = ''
  }

  async function removeItem(line: Vulnerability): Promise<void> {
    const ok = await confirm({
      title: t('vulnwatch.deleteTitle'),
      message: t('vulnwatch.deleteMessage', { product: line.product, identifier: line.identifiers[0] ?? '' }),
      okLabel: t('common.delete'),
      destructive: true,
    })
    if (!ok) return
    failure.value = ''
    try {
      await remove.mutateAsync(line.id)
      close()
    } catch (e: unknown) {
      failure.value = getApiErrorMessage(e, t('vulnwatch.deleteError'))
    }
  }

  return { id, item, failure, show, close, removeItem, removing: remove.isPending }
}
