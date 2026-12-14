import { describe, it, expect, vi } from 'vitest'

const { get, post, put, del } = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn(), del: vi.fn() }))

vi.mock('./client', () => ({ api: { get, post, put, delete: del } }))

import { logsApi } from './logs'

describe('api/logs', () => {
  it('passes the query as params to the host and global log reads', () => {
    logsApi.getHostLogs('h1', { q: 'ssh' })
    expect(get).toHaveBeenCalledWith('/v1/hosts/h1/logs', { params: { q: 'ssh' } })
    logsApi.searchLogs()
    expect(get).toHaveBeenCalledWith('/v1/logs/search', { params: {} })
    logsApi.getLogHits({ q: 'x' })
    expect(get).toHaveBeenCalledWith('/v1/logs/hits', { params: { q: 'x' } })
    logsApi.getLogsStatus()
    expect(get).toHaveBeenCalledWith('/v1/logs/status')
  })

  it('escapes the rule key in update and delete paths', () => {
    const rule = { key: 'a/b', name: 'n', description: '', query: 'q', window_seconds: 60, enabled: true }
    logsApi.updateLogDetectionRule('a/b', rule)
    expect(put).toHaveBeenCalledWith('/v1/log-detection-rules/a%2Fb', rule)
    logsApi.deleteLogDetectionRule('a/b')
    expect(del).toHaveBeenCalledWith('/v1/log-detection-rules/a%2Fb')
  })

  it('lists and creates rules on the collection path', () => {
    logsApi.getLogDetectionRules()
    expect(get).toHaveBeenCalledWith('/v1/log-detection-rules')
    const rule = { key: 'k', name: 'n', description: '', query: 'q', window_seconds: 60, enabled: true }
    logsApi.createLogDetectionRule(rule)
    expect(post).toHaveBeenCalledWith('/v1/log-detection-rules', rule)
  })
})
