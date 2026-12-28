import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { useConfirmDialog } from '../../../composables/useConfirmDialog'
import { useUPS, useUPSLive, useUPSWrites } from '../queries'
import { failure, upsLabel } from './ups'

/** The UPS of the address, followed live. */
export function useUPSDetail() {
  const { t } = useI18n()
  const route = useRoute()
  const router = useRouter()
  const dialog = useConfirmDialog()
  const id = computed(() => String(route.params.id))
  const query = useUPS(id)
  useUPSLive()
  const { remove } = useUPSWrites()
  const ups = query.data
  const actionError = ref('')
  const error = computed(() => actionError.value || failure(query.error.value, 'ups.loadError'))

  async function forget(): Promise<void> {
    if (!ups.value || !await dialog.confirm({
      title: t('ups.forgetTitle'),
      message: t('ups.forgetMessage', { name: upsLabel(ups.value) }),
      okLabel: t('ups.forget'),
      variant: 'danger',
      destructive: true,
    })) return
    try {
      await remove.mutateAsync(id.value)
      await router.push('/ups')
    } catch (e: unknown) {
      actionError.value = failure(e, 'ups.actionError')
    }
  }

  return { id, ups, loading: query.isPending, error, forget }
}
