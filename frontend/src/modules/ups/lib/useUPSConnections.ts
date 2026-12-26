import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getApiErrorMessage } from '../../../api/client'
import { useConfirmDialog } from '../../../composables/useConfirmDialog'
import type { UPSConnection, UPSConnectionRequest, UPSConnectionTest } from '../../../types/generated'
import { useConnections, useConnectionWrites } from '../queries'
import { connectionReason } from './ups'

const DEFAULT_PORT = 3493
const emptyForm = (): UPSConnectionRequest =>
  ({ name: '', host: '', port: DEFAULT_PORT, username: '', password: '', enabled: true, poll_interval_sec: 10 })

/** The upsd servers: list, form, test and immediate reading. */
export function useUPSConnections() {
  const { t } = useI18n()
  const dialog = useConfirmDialog()
  const query = useConnections()
  const writes = useConnectionWrites()
  const connections = computed(() => query.data.value ?? [])
  const loadError = computed(() => (query.error.value ? getApiErrorMessage(query.error.value, t('ups.connectionsLoadError')) : ''))
  const message = ref<{ ok: boolean; text: string } | null>(null)

  const open = ref(false)
  const editing = ref<UPSConnection | null>(null)
  const form = ref(emptyForm())
  const formError = ref('')
  const tested = ref<UPSConnectionTest | null>(null)

  function openForm(c: UPSConnection | null): void {
    editing.value = c
    form.value = c
      ? { name: c.name, host: c.host, port: c.port, username: c.username, password: '', enabled: c.enabled, poll_interval_sec: c.poll_interval_sec }
      : emptyForm()
    formError.value = ''
    tested.value = null
    message.value = null
    open.value = true
  }

  function close(): void {
    open.value = false
    form.value.password = ''
  }

  async function save(): Promise<void> {
    if (writes.save.isPending.value) return
    formError.value = ''
    try {
      const saved = await writes.save.mutateAsync({ id: editing.value?.id ?? null, body: { ...form.value } })
      message.value = { ok: true, text: t('ups.connectionSaved', { name: saved.name }) }
      close()
    } catch (e: unknown) {
      formError.value = getApiErrorMessage(e, t('ups.actionError'))
    }
  }

  async function test(): Promise<void> {
    formError.value = ''
    tested.value = null
    try {
      tested.value = await writes.test.mutateAsync(form.value)
    } catch (e: unknown) {
      formError.value = getApiErrorMessage(e, t('ups.actionError'))
    }
  }

  async function poll(c: UPSConnection): Promise<void> {
    message.value = null
    try {
      const read = await writes.poll.mutateAsync(c.id)
      message.value = read.last_error_reason
        ? { ok: false, text: `${c.name} : ${connectionReason(read.last_error_reason)}` }
        : { ok: true, text: t('ups.polled', { name: c.name, n: read.ups_count }, read.ups_count) }
    } catch (e: unknown) {
      message.value = { ok: false, text: getApiErrorMessage(e, t('ups.actionError')) }
    }
  }

  async function remove(c: UPSConnection): Promise<void> {
    if (!await dialog.confirm({
      title: t('ups.deleteConnectionTitle'),
      message: t('ups.deleteConnectionMessage', { name: c.name, n: c.ups_count }, c.ups_count),
      okLabel: t('common.delete'),
      variant: 'danger',
      destructive: true,
    })) return
    try {
      await writes.remove.mutateAsync(c.id)
      message.value = { ok: true, text: t('ups.connectionDeleted', { name: c.name }) }
    } catch (e: unknown) {
      message.value = { ok: false, text: getApiErrorMessage(e, t('ups.actionError')) }
    }
  }

  return {
    connections, loading: query.isPending, loadError, message, open, editing, form, formError, tested,
    saving: writes.save.isPending, testing: writes.test.isPending, polling: writes.poll.isPending,
    openForm, close, save, test, poll, remove,
  }
}
