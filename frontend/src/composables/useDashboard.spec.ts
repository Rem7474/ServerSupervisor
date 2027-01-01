import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { ref } from 'vue'

vi.mock('vue-router', () => ({
  useRoute: () => ({ path: '/', query: {} }),
  useRouter: () => ({ replace: vi.fn() }),
}))

const {
  getAptCVESummary, getMetricsSummary, getProxmoxNodeMetrics,
  getProxmoxSummary, getSettings, sendAptCommand, getDashboardInit,
  wsEventsOn, wsEventsOff,
} = vi.hoisted(() => ({
  getAptCVESummary: vi.fn(),
  getMetricsSummary: vi.fn(),
  getProxmoxNodeMetrics: vi.fn(),
  getProxmoxSummary: vi.fn(),
  getSettings: vi.fn(),
  sendAptCommand: vi.fn(),
  getDashboardInit: vi.fn().mockRejectedValue(new Error('not wired')),
  wsEventsOn: vi.fn(),
  wsEventsOff: vi.fn(),
}))

vi.mock('../api', () => ({
  default: {
    getAptCVESummary, getMetricsSummary, getProxmoxNodeMetrics,
    getProxmoxSummary, getSettings, sendAptCommand, getDashboardInit,
  },
}))

// The real WebSocket connection/auth gating is irrelevant to the summary
// chart logic under test here — stub it out the same way a plain data
// object would satisfy the composable's destructuring.
vi.mock('./useWebSocket', () => ({
  useWebSocket: () => ({
    wsStatus: ref('connected'), wsError: ref(''), retryCount: ref(0),
    dataStaleAlert: ref(false), reconnect: vi.fn(),
  }),
  wsEvents: { on: wsEventsOn, off: wsEventsOff },
}))

import { useDashboard } from './useDashboard'
import { useConfirmDialog } from './useConfirmDialog'
import { useHostsStore } from '../stores/hosts'
import { setLocale } from '../i18n'
import { signIn } from '../shared/auth/testing'
import { useGlobalToast } from './useGlobalToast'

function mountUseDashboard() {
  let api!: ReturnType<typeof useDashboard>
  const wrapper = mount({
    setup() {
      api = useDashboard()
      return () => null
    },
  })
  return { wrapper, api: api! }
}

describe('useDashboard — summary chart series/options', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setActivePinia(createPinia())
    getAptCVESummary.mockResolvedValue({ data: null })
    getProxmoxSummary.mockResolvedValue({ data: {} })
    getSettings.mockResolvedValue({ data: { settings: {} } })
    getMetricsSummary.mockResolvedValue({ data: [] })
    getProxmoxNodeMetrics.mockResolvedValue({ data: [] })
  })

  afterEach(() => {
    vi.clearAllMocks()
  })

  it('builds CPU/RAM series from the agents endpoint by default, clamping a future (clock-skewed) point to now', async () => {
    const now = new Date('2026-08-24T12:00:00.000Z').getTime()
    vi.useFakeTimers()
    vi.setSystemTime(now)

    getMetricsSummary.mockResolvedValue({
      data: [
        { timestamp: new Date(now - 60_000).toISOString(), cpu_avg: 10, memory_avg: 20 },
        { timestamp: new Date(now + 5 * 60_000).toISOString(), cpu_avg: 90, memory_avg: 95 }, // future -> clamped to now
      ],
    })

    const { api } = mountUseDashboard()
    await flushPromises()

    expect(getMetricsSummary).toHaveBeenCalled()
    expect(getProxmoxNodeMetrics).not.toHaveBeenCalled()
    const cpuSeries = api.summaryChartSeries.value?.find((s) => s.name === 'CPU %')
    expect(cpuSeries?.data).toEqual([
      { x: now - 60_000, y: 10 },
      { x: now, y: 90 },
    ])

    vi.useRealTimers()
  })

  it('switches to the Proxmox node-metrics endpoint when chartSource is "proxmox"', async () => {
    const { api } = mountUseDashboard()
    await flushPromises()
    getMetricsSummary.mockClear()
    getProxmoxNodeMetrics.mockClear()
    getProxmoxNodeMetrics.mockResolvedValue({ data: [{ timestamp: new Date().toISOString(), cpu_avg: 5, memory_avg: 6 }] })

    api.chartSource.value = 'proxmox'
    await api.fetchSummary()

    expect(getProxmoxNodeMetrics).toHaveBeenCalled()
    expect(getMetricsSummary).not.toHaveBeenCalled()
    expect(api.summaryChartSeries.value).not.toBeNull()
  })

  it('clears the series (not an error) when the endpoint returns no points', async () => {
    getMetricsSummary.mockResolvedValue({ data: [] })

    const { api } = mountUseDashboard()
    await flushPromises()

    expect(api.summaryChartSeries.value).toBeNull()
  })

  it('clears the series when the fetch itself fails', async () => {
    getMetricsSummary.mockRejectedValue(new Error('network down'))

    const { api } = mountUseDashboard()
    await flushPromises()

    expect(api.summaryChartSeries.value).toBeNull()
    expect(api.summaryLoading.value).toBe(false)
  })

  it('derives the xaxis min/max from the actual series data, not a fixed window', async () => {
    const now = new Date('2026-08-24T12:00:00.000Z').getTime()
    vi.useFakeTimers()
    vi.setSystemTime(now)
    getMetricsSummary.mockResolvedValue({
      data: [
        { timestamp: new Date(now - 3 * 60_000).toISOString(), cpu_avg: 1, memory_avg: 2 },
        { timestamp: new Date(now - 1 * 60_000).toISOString(), cpu_avg: 3, memory_avg: 4 },
      ],
    })

    const { api } = mountUseDashboard()
    await flushPromises()

    expect(api.summaryChartOptions.value.xaxis?.min).toBe(now - 3 * 60_000)
    expect(api.summaryChartOptions.value.xaxis?.max).toBe(now - 1 * 60_000)

    vi.useRealTimers()
  })
})

describe('useDashboard — host table colors', () => {
  it('uses the shared 75/90 thresholds for CPU, RAM and disk', () => {
    const { api } = mountUseDashboard()
    expect(api.cpuColor(72)).toBe('text-success')
    expect(api.cpuColor(76)).toBe('text-warning')
    expect(api.memColor(91)).toBe('text-danger')
    expect(api.diskColor(80)).toBe('text-warning')
  })

  it('keeps CPU/RAM neutral without metrics but colors a real 0 % disk', () => {
    const { api } = mountUseDashboard()
    expect(api.cpuColor(0)).toBe('text-secondary')
    expect(api.memColor(undefined)).toBe('text-secondary')
    expect(api.diskColor(0)).toBe('text-success')
    expect(api.diskColor(null)).toBe('text-secondary')
  })
})

describe('useDashboard — chartSources / cveTimestampText locale', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setActivePinia(createPinia())
    setLocale('fr')
    getAptCVESummary.mockResolvedValue({ data: null })
    getProxmoxSummary.mockResolvedValue({ data: {} })
    getSettings.mockResolvedValue({ data: { settings: {} } })
    getMetricsSummary.mockResolvedValue({ data: [] })
    getProxmoxNodeMetrics.mockResolvedValue({ data: [] })
  })

  afterEach(() => {
    setLocale('fr')
  })

  it('translates the chart source labels through the active locale', () => {
    const { api } = mountUseDashboard()
    expect(api.chartSources.value).toEqual([
      { key: 'agents', label: 'Agents hôtes' },
      { key: 'proxmox', label: 'Nœuds Proxmox' },
    ])

    setLocale('en')
    expect(api.chartSources.value).toEqual([
      { key: 'agents', label: 'Host agents' },
      { key: 'proxmox', label: 'Proxmox nodes' },
    ])
  })

  it('falls back to a translated "never updated" text', () => {
    const { api } = mountUseDashboard()
    expect(api.cveTimestampText.value).toBe('Jamais mis à jour')
    setLocale('en')
    expect(api.cveTimestampText.value).toBe('Never updated')
  })
})

describe('useDashboard — sendBulkApt', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setActivePinia(createPinia())
    setLocale('fr')
    getAptCVESummary.mockResolvedValue({ data: null })
    getProxmoxSummary.mockResolvedValue({ data: {} })
    getSettings.mockResolvedValue({ data: { settings: {} } })
    getMetricsSummary.mockResolvedValue({ data: [] })
    getProxmoxNodeMetrics.mockResolvedValue({ data: [] })
  })

  afterEach(() => {
    setLocale('fr')
  })

  it('shows a pluralized, translated confirmation listing the selected hostnames before an upgrade', async () => {
    useHostsStore().setHosts([
      { id: 'h1', hostname: 'web-01', status: 'online' } as never,
      { id: 'h2', hostname: 'web-02', status: 'online' } as never,
    ])
    const { api } = mountUseDashboard()
    await flushPromises()
    api.selectedHostIds.value = ['h1', 'h2']

    const applyPromise = api.sendBulkApt('upgrade')
    await flushPromises()

    const confirmDialog = useConfirmDialog()
    expect(confirmDialog.message.value).toContain('Exécuter sur 2 hôtes :')
    expect(confirmDialog.message.value).toContain('web-01, web-02')
    confirmDialog.onCancel()
    await applyPromise
  })

  it('does not prompt for confirmation before a plain "update" (index refresh, non-destructive)', async () => {
    useHostsStore().setHosts([{ id: 'h1', hostname: 'web-01', status: 'online' } as never])
    sendAptCommand.mockResolvedValue({ data: {} })
    const { api } = mountUseDashboard()
    await flushPromises()
    api.selectedHostIds.value = ['h1']

    await api.sendBulkApt('update')

    expect(sendAptCommand).toHaveBeenCalledWith(['h1'], 'update')
  })

  it('says on how many hosts the command went out, offers to follow it and clears the selection', async () => {
    signIn('admin')
    useHostsStore().setHosts([{ id: 'h1', name: 'web-01' } as never, { id: 'h2', name: 'web-02' } as never])
    sendAptCommand.mockResolvedValue({ data: { commands: [{ host_id: 'h1', command_id: 'c1' }, { host_id: 'h2', error: 'x' }] } })
    const { api } = mountUseDashboard()
    await flushPromises()
    api.selectedHostIds.value = ['h1', 'h2']

    await api.sendBulkApt('update')

    expect(useGlobalToast().toasts.slice(-1)[0]).toMatchObject({
      type: 'warning',
      message: 'apt update lancée sur 1 hôte — échec sur : web-02',
      link: { to: '/audit?tab=commands' },
    })
    expect(api.selectedHostIds.value).toEqual([])
  })

  it('shows a translated error dialog when the apt command fails', async () => {
    useHostsStore().setHosts([{ id: 'h1', hostname: 'web-01', status: 'online' } as never])
    sendAptCommand.mockRejectedValue({ response: { data: { error: 'boom' } } })
    const { api } = mountUseDashboard()
    await flushPromises()
    api.selectedHostIds.value = ['h1']

    const applyPromise = api.sendBulkApt('update')
    await flushPromises()

    const confirmDialog = useConfirmDialog()
    expect(confirmDialog.title.value).toBe('Erreur')
    expect(confirmDialog.message.value).toBe('Boom')
    confirmDialog.onConfirm()
    await applyPromise
  })
})

describe('useDashboard — REST hydration', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setActivePinia(createPinia())
    getAptCVESummary.mockResolvedValue({ data: null })
    getProxmoxSummary.mockResolvedValue({ data: {} })
    getSettings.mockResolvedValue({ data: { settings: {} } })
    getMetricsSummary.mockResolvedValue({ data: [] })
    getProxmoxNodeMetrics.mockResolvedValue({ data: [] })
  })

  it('hydrates dashboard state immediately when getDashboardInit resolves', async () => {
    const mockSnapshot = {
      type: 'dashboard',
      hosts: [{ id: 'host-1', name: 'Server 1', status: 'online' }],
      host_metrics: { 'host-1': { cpu_usage_percent: 42, memory_percent: 50, uptime: 3600 } },
      apt_pending: 3,
      disk_usage: { 'host-1': 55 },
      proxmox_nodes: [{ id: 'pve1', name: 'pve1' }],
      proxmox_links: [],
    }
    getDashboardInit.mockResolvedValueOnce({ data: mockSnapshot })

    const { api } = mountUseDashboard()
    expect(api.loading.value).toBe(true)

    await flushPromises()

    expect(api.loading.value).toBe(false)
    expect(api.hosts.value.length).toBe(1)
    expect(api.hosts.value[0].name).toBe('Server 1')
    expect(api.hostMetrics.value['host-1']?.cpu_usage_percent).toBe(42)
    expect(api.diskUsage.value['host-1']).toBe(55)
    expect(api.proxmoxNodes.value.length).toBe(1)
  })

  it('refreshes dashboard only when the dashboard WebSocket reconnects', async () => {
    mountUseDashboard()
    await flushPromises()
    getMetricsSummary.mockClear()

    const reconnectCall = wsEventsOn.mock.calls.find(([ev]) => ev === 'reconnected')
    expect(reconnectCall).toBeDefined()
    const handler = reconnectCall![1] as (e: { path: string; timestamp: number }) => void

    handler({ path: '/api/v1/ws/notifications', timestamp: Date.now() })
    await flushPromises()
    expect(getMetricsSummary).not.toHaveBeenCalled()

    handler({ path: '/api/v1/ws/dashboard', timestamp: Date.now() })
    await flushPromises()
    expect(getMetricsSummary).toHaveBeenCalledTimes(1)
  })
})

describe('useDashboard — hosts list', () => {
  const realMatchMedia = window.matchMedia
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    getAptCVESummary.mockResolvedValue({ data: null })
    getProxmoxSummary.mockResolvedValue({ data: {} })
    getSettings.mockResolvedValue({ data: { settings: {} } })
    getMetricsSummary.mockResolvedValue({ data: [] })
  })
  afterEach(() => { window.matchMedia = realMatchMedia })

  it('is ready once a snapshot is in, even when no host has recent metrics', async () => {
    getDashboardInit.mockResolvedValueOnce({ data: { hosts: [{ id: 'h1', status: 'offline' }], host_metrics: {} } })
    const { wrapper, api } = mountUseDashboard()
    expect(api.metricsReady.value).toBe(false)
    await flushPromises()
    expect(api.metricsReady.value).toBe(true)
    expect(api.sortedHosts.value).toHaveLength(1)
    wrapper.unmount()
  })

  it('lists offline hosts first on a narrow screen until another order is chosen', async () => {
    window.matchMedia = vi.fn((query: string) => ({ matches: query.includes('max-width'), media: query })) as never
    getDashboardInit.mockResolvedValueOnce({ data: { hosts: [{ id: 'a', name: 'a', status: 'online' }, { id: 'b', name: 'b', status: 'offline' }] } })
    const { wrapper, api } = mountUseDashboard()
    await flushPromises()
    expect(api.sortedHosts.value.map((h) => h.id)).toEqual(['b', 'a'])
    wrapper.unmount()

    localStorage.setItem('dashboard.sortKey', 'name')
    const chosen = mountUseDashboard()
    expect(chosen.api.sortKey.value).toBe('name')
    chosen.wrapper.unmount()
  })
})
