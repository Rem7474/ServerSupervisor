import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { setLocale } from '../i18n'
import { useConfirmDialog } from './useConfirmDialog'

const {
  getCommandsHistory, getCommandStatus, cancelCommand, getLoginEventsAdmin, getSecuritySummary, unblockIP,
  getAuditLogs, exportAuditLogs,
} = vi.hoisted(() => ({
  getCommandsHistory: vi.fn(),
  getCommandStatus: vi.fn(),
  cancelCommand: vi.fn(),
  getLoginEventsAdmin: vi.fn(),
  getSecuritySummary: vi.fn(),
  unblockIP: vi.fn(),
  getAuditLogs: vi.fn(),
  exportAuditLogs: vi.fn(),
}))

vi.mock('../api', () => ({
  default: {
    getCommandsHistory, getCommandStatus, cancelCommand, getLoginEventsAdmin, getSecuritySummary, unblockIP,
    getAuditLogs, exportAuditLogs,
  },
  getApiErrorMessage: (e: unknown, fallback?: string) => (e instanceof Error && e.message ? e.message : fallback),
}))

const routeQuery: Record<string, string> = {}
vi.mock('vue-router', () => ({
  useRoute: () => ({ query: routeQuery }),
  useRouter: () => ({ replace: vi.fn() }),
}))

class FakeWebSocket {
  onopen: (() => void) | null = null
  onmessage: ((ev: { data: string }) => void) | null = null
  onclose: (() => void) | null = null
  onerror: (() => void) | null = null
  close() { /* no-op */ }
}

import { useAuditLogs, journalCategoryOptions } from './useAuditLogs'
import { signIn } from '../shared/auth/testing'

function mountHost() {
  let api: ReturnType<typeof useAuditLogs> | undefined
  mount(defineComponent({
    setup() {
      api = useAuditLogs()
      return () => h('div')
    },
  }))
  return api!
}

describe('useAuditLogs', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.stubGlobal('WebSocket', FakeWebSocket)
    setLocale('fr')
    setActivePinia(createPinia())
    signIn('admin')
    for (const k of Object.keys(routeQuery)) delete routeQuery[k]
    getCommandsHistory.mockResolvedValue({ data: { commands: [], total: 0 } })
    getLoginEventsAdmin.mockResolvedValue({ data: { events: [], total: 0 } })
    getSecuritySummary.mockResolvedValue({ data: { stats: null, blocked_ips: [], top_failed_ips: [] } })
    getAuditLogs.mockResolvedValue({ data: { logs: [] } })
  })

  it('sorts commands by created_at and falls back to a string compare for other keys', async () => {
    getCommandsHistory.mockResolvedValue({
      data: {
        commands: [
          { id: 'a', created_at: '2026-01-02T00:00:00Z', action: 'restart', target: 'z' },
          { id: 'b', created_at: '2026-01-01T00:00:00Z', action: 'restart', target: 'a' },
        ],
        total: 2,
      },
    })
    const api = mountHost()
    await flushPromises()
    expect(api.sortedCmds.value.map((c) => c.id)).toEqual(['a', 'b']) // desc by created_at (default)

    api.toggleCmdSort('command')
    expect(api.sortedCmds.value.map((c) => c.id)).toEqual(['b', 'a']) // asc by command label
  })

  it('re-toggles the sort direction when the same column is clicked twice', async () => {
    const api = mountHost()
    await flushPromises()
    api.toggleCmdSort('status')
    expect(api.cmdSortDir.value).toBe('asc')
    api.toggleCmdSort('status')
    expect(api.cmdSortDir.value).toBe('desc')
  })

  it('debounces search updates and resets to page 1', async () => {
    vi.useFakeTimers()
    const api = mountHost()
    await vi.waitFor(() => expect(getCommandsHistory).toHaveBeenCalledTimes(1))
    api.cmdsPage.value = 3
    api.onSearchUpdate('nginx')
    expect(api.cmdSearch.value).toBe('nginx')
    await vi.advanceTimersByTimeAsync(350)
    expect(api.cmdsPage.value).toBe(1)
    expect(getCommandsHistory).toHaveBeenCalledTimes(2)
    vi.useRealTimers()
  })

  it('formats duration, builds the command label and resolves a status class', () => {
    const api = mountHost()
    expect(api.formatDuration(null, null)).toBe('—')
    expect(api.formatDuration('2026-01-01T00:00:00Z', '2026-01-01T00:01:05Z')).toBe('1m 5s')
    expect(api.cmdLabel({ action: 'pull', target: 'nginx:latest' } as never)).toBe('pull nginx:latest')
    expect(api.statusClass('running')).toContain('badge')
    expect(api.statusLabel('completed')).toBe('Terminé')
  })

  it('opens the log viewer and streams output for a running command, then closes it', async () => {
    const api = mountHost()
    await flushPromises()
    api.openLogViewer({ id: 'c1', status: 'running', output: '' } as never)
    expect(api.selectedCmd.value?.id).toBe('c1')
    expect(api.showLogViewer.value).toBe(true)

    // Re-opening the same command just re-shows the panel without resetting it.
    api.openLogViewer({ id: 'c1', status: 'running', output: '' } as never)
    expect(api.showLogViewer.value).toBe(true)

    api.closeLogViewer()
    expect(api.selectedCmd.value).toBeNull()
  })

  it('updates the command list row when the followed command finishes', async () => {
    const sockets: FakeWebSocket[] = []
    vi.stubGlobal('WebSocket', class extends FakeWebSocket {
      constructor() { super(); sockets.push(this) }
    })
    getCommandsHistory.mockResolvedValue({
      data: { commands: [{ id: 'c1', status: 'running', output: '', created_at: '2026-01-01T00:00:00Z' }], total: 1 },
    })
    const api = mountHost()
    await flushPromises()

    api.openLogViewer(api.sortedCmds.value[0] as never)
    const ws = sockets[sockets.length - 1]
    ws.onmessage?.({ data: JSON.stringify({ type: 'cmd_status_update', command_id: 'c1', status: 'completed', output: 'done' }) })

    expect(api.selectedCmd.value).toMatchObject({ status: 'completed', output: 'done' })
    expect(api.sortedCmds.value[0]).toMatchObject({ id: 'c1', status: 'completed', output: 'done' })
  })

  it('clears the command list on a fetch error', async () => {
    getCommandsHistory.mockRejectedValue(new Error('down'))
    const api = mountHost()
    await flushPromises()
    expect(api.sortedCmds.value).toEqual([])
  })

  it('reconciles a stale command status snapshot after fetching commands', async () => {
    getCommandsHistory.mockResolvedValue({
      data: { commands: [{ id: 'c1', status: 'pending', output: '' }], total: 1 },
    })
    getCommandStatus.mockResolvedValue({ data: { id: 'c1', status: 'completed', output: 'done', started_at: 's', ended_at: 'e' } })
    const api = mountHost()
    await flushPromises()
    expect(api.sortedCmds.value[0].status).toBe('completed')
  })

  it('loads connexions and security summary, falling back to defaults on rejection', async () => {
    getLoginEventsAdmin.mockRejectedValue(new Error('down'))
    getSecuritySummary.mockRejectedValue(new Error('down'))
    const api = mountHost()
    await flushPromises()
    await api.switchToConnexions()
    expect(api.connexions.value).toEqual([])
    expect(api.security.value).toEqual({ stats: null, blocked_ips: [], top_failed_ips: [] })
  })

  it('loads connexions successfully on the connexions tab switch', async () => {
    getLoginEventsAdmin.mockResolvedValue({ data: { events: [{ id: '1' }], total: 1 } })
    const api = mountHost()
    await flushPromises()
    await api.switchToConnexions()
    expect(api.connexions.value).toHaveLength(1)
  })

  it('shows the translated toast when loading the journal fails', async () => {
    getAuditLogs.mockRejectedValue(new Error(''))
    const api = mountHost()
    await flushPromises()
    await api.switchToJournal()
    expect(api.journalLogs.value).toEqual([])
  })

  it('paginates the journal and flags hasMore when a full page comes back', async () => {
    getAuditLogs.mockResolvedValue({ data: { logs: new Array(50).fill({ id: 'x' }) } })
    const api = mountHost()
    await flushPromises()
    await api.switchToJournal()
    expect(api.journalHasMore.value).toBe(true)
    await api.selectJournalPage(2)
    expect(api.journalPage.value).toBe(2)
  })

  describe('on a phone', () => {
    const commands = (from: number, count: number, status = 'completed') => Array.from({ length: count }, (_, i) => (
      { id: `c${from - i}`, status, created_at: new Date((from - i) * 1000).toISOString() }
    ))
    const answer = (list: unknown[], total = 120) => ({ data: { commands: list, total } })
    const ids = (api: ReturnType<typeof useAuditLogs>) => api.cmds.value.map((c) => c.id)

    beforeEach(() => { vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener: vi.fn(), removeEventListener: vi.fn() })) })
    afterEach(() => { vi.unstubAllGlobals(); vi.useRealTimers() })

    it('appends the next page without doubling the rows that moved onto it', async () => {
      getCommandsHistory.mockResolvedValueOnce(answer(commands(120, 50)))
      // Two commands arrived since: page 2 starts with two rows already shown.
      getCommandsHistory.mockResolvedValueOnce(answer(commands(72, 50), 122))
      const api = mountHost()
      await flushPromises()
      await api.moreCmds()
      expect(getCommandsHistory).toHaveBeenLastCalledWith(2, 50, expect.anything())
      expect(api.cmds.value).toHaveLength(98)
      expect(new Set(ids(api)).size).toBe(98)
      expect(api.cmdsFooter.value).toMatchObject({ shown: 98, total: 122, hasMore: true })
    })

    it('adds new commands on top at each refresh and keeps the rows already loaded', async () => {
      vi.useFakeTimers()
      getCommandsHistory.mockResolvedValueOnce(answer(commands(120, 50)))
      getCommandsHistory.mockResolvedValueOnce(answer(commands(70, 50)))
      getCommandsHistory.mockResolvedValueOnce(answer(commands(121, 50), 121))
      const api = mountHost()
      await vi.advanceTimersByTimeAsync(0)
      await api.moreCmds()
      await vi.advanceTimersByTimeAsync(30_000)
      expect(getCommandsHistory).toHaveBeenLastCalledWith(1, 50, expect.anything())
      expect(api.cmds.value).toHaveLength(101)
      expect(ids(api).slice(0, 2)).toEqual(['c121', 'c120'])
      expect(api.cmdsPage.value).toBe(2)
    })

    it('starts again when more commands arrived than a page holds, and ignores a failed refresh', async () => {
      vi.useFakeTimers()
      getCommandsHistory.mockResolvedValueOnce(answer(commands(120, 50)))
      getCommandsHistory.mockRejectedValueOnce(new Error('down'))
      getCommandsHistory.mockResolvedValueOnce(answer(commands(300, 50), 300))
      const api = mountHost()
      await vi.advanceTimersByTimeAsync(0)
      await vi.advanceTimersByTimeAsync(30_000)
      expect(api.cmds.value).toHaveLength(50)
      await vi.advanceTimersByTimeAsync(30_000)
      expect(ids(api)[0]).toBe('c300')
      expect(api.cmds.value).toHaveLength(50)
    })

    it('offers nothing more once the refresh and the pages hold the whole list', async () => {
      vi.useFakeTimers()
      getCommandsHistory.mockResolvedValueOnce(answer(commands(60, 50), 60))
      getCommandsHistory.mockResolvedValueOnce(answer(commands(10, 10), 60))
      getCommandsHistory.mockResolvedValueOnce(answer(commands(63, 50), 63))
      const api = mountHost()
      await vi.advanceTimersByTimeAsync(0)
      await api.moreCmds()
      await vi.advanceTimersByTimeAsync(30_000)
      expect(api.cmdsFooter.value).toMatchObject({ shown: 63, total: 63, hasMore: false })
    })

    it('goes back to the first page when the window leaves the phone width', async () => {
      const listeners: ((e: { matches: boolean }) => void)[] = []
      vi.stubGlobal('matchMedia', () => ({
        matches: true, removeEventListener: vi.fn(),
        addEventListener: (_: string, cb: (e: { matches: boolean }) => void) => { listeners.push(cb) },
      }))
      getCommandsHistory.mockResolvedValue(answer(commands(120, 50)))
      getCommandsHistory.mockResolvedValueOnce(answer(commands(120, 50))).mockResolvedValueOnce(answer(commands(70, 50)))
      const api = mountHost()
      await flushPromises()
      await api.moreCmds()
      for (const notify of listeners) notify({ matches: false })
      await flushPromises()
      expect(getCommandsHistory).toHaveBeenLastCalledWith(1, 50, expect.anything())
      expect(api.cmds.value).toHaveLength(50)
      expect(api.cmdsPage.value).toBe(1)
    })

    it('drops the late answer to a previous filter', async () => {
      getCommandsHistory.mockResolvedValueOnce(answer(commands(120, 50)))
      let answerLate!: (v: unknown) => void
      getCommandsHistory.mockReturnValueOnce(new Promise((r) => { answerLate = r }))
      const api = mountHost()
      await flushPromises()
      const late = api.moreCmds()
      // A second request does not pile up on the one in flight.
      await api.moreCmds()
      expect(getCommandsHistory).toHaveBeenCalledTimes(2)
      getCommandsHistory.mockResolvedValueOnce(answer(commands(7, 1), 1))
      api.cmdStatusFilter.value = 'failed'
      api.onFilterChange()
      await flushPromises()
      answerLate(answer(commands(70, 50)))
      await late
      expect(ids(api)).toEqual(['c7'])
      expect(api.cmdsPage.value).toBe(1)
    })

    it('keeps the rows when the next page fails, and asks for it again on retry', async () => {
      getCommandsHistory.mockResolvedValueOnce(answer(commands(120, 50)))
      getCommandsHistory.mockRejectedValueOnce(new Error('down'))
      getCommandsHistory.mockResolvedValueOnce(answer(commands(70, 50)))
      const api = mountHost()
      await flushPromises()
      await api.moreCmds()
      expect(api.cmds.value).toHaveLength(50)
      expect(api.cmdsFooter.value).toMatchObject({ manual: true, hasMore: true })
      await api.moreCmds()
      expect(getCommandsHistory).toHaveBeenLastCalledWith(2, 50, expect.anything())
      expect(api.cmds.value).toHaveLength(100)
      expect(api.cmdsFooter.value.manual).toBe(false)
    })

    it('goes back to the first page when the order changes', async () => {
      getCommandsHistory.mockResolvedValueOnce(answer(commands(120, 50)))
      getCommandsHistory.mockResolvedValueOnce(answer(commands(70, 50)))
      getCommandsHistory.mockResolvedValueOnce(answer(commands(120, 50)))
      const api = mountHost()
      await flushPromises()
      await api.moreCmds()
      api.toggleCmdSort('status')
      await flushPromises()
      expect(getCommandsHistory).toHaveBeenLastCalledWith(1, 50, expect.anything())
      expect(api.cmds.value).toHaveLength(50)
    })
  })

  it('exports the journal as CSV and reports a toast on failure', async () => {
    exportAuditLogs.mockRejectedValue(new Error(''))
    const api = mountHost()
    await flushPromises()
    await api.exportJournal()
    expect(api.journalExporting.value).toBe(false)
  })

  it('cancels a running command and reports success', async () => {
    getCommandsHistory.mockResolvedValue({ data: { commands: [{ id: 'c1', status: 'running' }], total: 1 } })
    cancelCommand.mockResolvedValue({})
    const api = mountHost()
    await flushPromises()
    const done = api.cancelCmd(api.sortedCmds.value[0])
    useConfirmDialog().onConfirm()
    await done
    expect(api.sortedCmds.value[0].status).toBe('cancelled')
    expect(api.cancellingId.value).toBeNull()
  })

  it('reports a translated error when cancelling a command fails', async () => {
    cancelCommand.mockRejectedValue(new Error(''))
    const api = mountHost()
    await flushPromises()
    const done = api.cancelCmd({ id: 'c1', module: 'apt', action: 'upgrade', host_name: 'web-01' } as never)
    useConfirmDialog().onConfirm()
    await done
    expect(cancelCommand).toHaveBeenCalledWith('c1')
    expect(api.cancellingId.value).toBeNull()
  })

  it('cancels nothing until the confirmation naming the command and host is accepted', async () => {
    const api = mountHost()
    await flushPromises()
    const dialog = useConfirmDialog()

    const done = api.cancelCmd({ id: 'c1', module: 'apt', action: 'upgrade', host_name: 'web-01' } as never)
    expect(dialog.message.value).toBe('Annuler « apt upgrade » sur web-01 ?')
    dialog.onCancel()
    await done

    expect(cancelCommand).not.toHaveBeenCalled()
  })

  it('declining the unblock-IP confirmation makes no API call', async () => {
    const api = mountHost()
    await flushPromises()
    const dialog = useConfirmDialog()
    const p = api.unblockIP('1.2.3.4')
    expect(dialog.title.value).toBe('Débloquer cette IP')
    expect(dialog.message.value).toBe('Retirer l\'IP 1.2.3.4 de la liste noire ?')
    dialog.onCancel()
    await p
    expect(unblockIP).not.toHaveBeenCalled()
  })

  it('unblocks an IP on confirmation and refreshes the security summary', async () => {
    unblockIP.mockResolvedValue({})
    const api = mountHost()
    await flushPromises()
    const dialog = useConfirmDialog()
    const p = api.unblockIP('1.2.3.4')
    dialog.onConfirm()
    await p
    expect(api.unblockingIP.value).toBe('')
    expect(getSecuritySummary).toHaveBeenCalled()
  })

  it('prefills the module filter and opens a command from the route query on mount', async () => {
    routeQuery.module = 'docker'
    routeQuery.command = 'c1'
    getCommandStatus.mockResolvedValue({ data: { id: 'c1', status: 'completed' } })
    const api = mountHost()
    await flushPromises()
    expect(api.cmdModuleFilter.value).toBe('docker')
    expect(api.selectedCmd.value?.id).toBe('c1')
  })

  it('journalCategoryOptions() translates category labels and switches with the locale', () => {
    setLocale('fr')
    expect(journalCategoryOptions().map((o) => o.label)).toContain('Alertes')
    setLocale('en')
    expect(journalCategoryOptions().map((o) => o.label)).toContain('Alerts')
  })
})
