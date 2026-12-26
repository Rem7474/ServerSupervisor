import { beforeEach, describe, expect, it, vi } from 'vitest'

const evaluateApi = vi.fn()
const changesApi = vi.fn()
vi.mock('../api', () => ({
  default: {
    evaluatePveFirewall: (...a: unknown[]) => evaluateApi(...a),
    getPveFirewallChanges: (...a: unknown[]) => changesApi(...a),
  },
}))

import { usePveFirewallEvaluate } from './usePveFirewallEvaluate'
import { usePveFirewallChanges } from './usePveFirewallChanges'

beforeEach(() => { evaluateApi.mockReset(); changesApi.mockReset() })

describe('usePveFirewallEvaluate', () => {
  it('sends the query and exposes the verdict, clearing the previous one on failure', async () => {
    evaluateApi.mockResolvedValueOnce({ data: { guest: 'n/1', query: {}, verdict: { result: 'denied', rule: 'DROP in' } } })
    const e = usePveFirewallEvaluate()
    const q = { connection_id: 'c', guest: 'n/1', src: '1.2.3.4', proto: 'tcp', dport: 22 }
    await e.evaluate(q)
    expect(evaluateApi).toHaveBeenCalledWith(q)
    expect(e.result.value?.verdict.result).toBe('denied')
    evaluateApi.mockRejectedValueOnce(new Error('x'))
    await e.evaluate(q)
    expect(e.result.value).toBeNull()
    expect(e.error.value).toBeTruthy()
  })
})

describe('usePveFirewallChanges', () => {
  it('does not call the API without a connection', async () => {
    const c = usePveFirewallChanges()
    await c.load('')
    expect(changesApi).not.toHaveBeenCalled()
    expect(c.changes.value).toEqual([])
  })

  it('ignores a slow answer superseded by a newer load', async () => {
    let resolveFirst!: (v: unknown) => void
    changesApi.mockReturnValueOnce(new Promise((r) => { resolveFirst = r }))
    changesApi.mockResolvedValueOnce({ data: [{ id: 2 }] })
    const c = usePveFirewallChanges()
    const first = c.load('a')
    await c.load('b')
    resolveFirst({ data: [{ id: 1 }] })
    await first
    expect(c.changes.value).toEqual([{ id: 2 }])
  })
})
