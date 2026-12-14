import { beforeEach, describe, expect, it, vi } from 'vitest'

const api = vi.hoisted(() => ({
  getHostLogs: vi.fn(),
  searchLogs: vi.fn(),
  getLogHits: vi.fn(),
}))
vi.mock('../api', () => ({ default: api }))

import { useLogs } from './useLogs'

const entry = { time: '2026-12-14T12:00:00Z', message: 'hello', fields: { host_id: 'h1' } }

beforeEach(() => {
  vi.clearAllMocks()
  api.getHostLogs.mockResolvedValue({ data: [entry] })
  api.searchLogs.mockResolvedValue({ data: [entry] })
  api.getLogHits.mockResolvedValue({ data: [{ time: entry.time, count: 4 }] })
})

describe('useLogs', () => {
  it('uses the per-host endpoint when the host is fixed and forwards the filters', async () => {
    const l = useLogs('h1')
    l.filters.value.q = '  failed  '
    l.filters.value.priority = '4'
    l.filters.value.unit = 'ssh.service'
    await l.load()
    const [host, params] = api.getHostLogs.mock.calls[0]
    expect(host).toBe('h1')
    expect(params).toMatchObject({ q: 'failed', unit: 'ssh.service', priority: 4, limit: 500 })
    expect(api.searchLogs).not.toHaveBeenCalled()
    expect(api.getLogHits.mock.calls[0][0]).toMatchObject({ host_id: 'h1', q: 'failed' })
    expect(l.entries.value).toEqual([entry])
    expect(l.hits.value[0].count).toBe(4)
  })

  it('searches across hosts and only scopes by host when one is picked', async () => {
    const l = useLogs()
    await l.load()
    expect(api.searchLogs.mock.calls[0][0].host_id).toBeUndefined()
    l.filters.value.hostId = 'h2'
    await l.load()
    expect(api.searchLogs.mock.calls[1][0].host_id).toBe('h2')
  })

  it('honours a deep-link window until a relative range is picked', async () => {
    const l = useLogs(undefined, { start: '2026-12-14T11:50:00Z', end: '2026-12-14T12:10:00Z' })
    expect(l.customWindow.value).toBe(true)
    await l.load()
    expect(api.searchLogs.mock.calls[0][0]).toMatchObject({ start: '2026-12-14T11:50:00Z', end: '2026-12-14T12:10:00Z' })
    l.setRange('6h')
    expect(l.customWindow.value).toBe(false)
    await l.load()
    expect(api.searchLogs.mock.calls[1][0].start).not.toBe('2026-12-14T11:50:00Z')
  })

  it('reports a 404 as "logs disabled" rather than an error', async () => {
    api.searchLogs.mockRejectedValue({ response: { status: 404 } })
    const l = useLogs(undefined, {}, 'fallback')
    await l.load()
    expect(l.disabled.value).toBe(true)
    expect(l.error.value).toBe('')
    expect(l.entries.value).toEqual([])
  })

  it('surfaces other failures and clears them on the next success', async () => {
    api.searchLogs.mockRejectedValueOnce({ response: { status: 502, data: {} } })
    const l = useLogs(undefined, {}, 'fallback')
    await l.load()
    expect(l.error.value).not.toBe('')
    expect(l.disabled.value).toBe(false)
    await l.load()
    expect(l.error.value).toBe('')
  })
})
