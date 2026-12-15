import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'

const scopeApi = vi.fn()
const overviewApi = vi.fn()
vi.mock('../api', () => ({
  default: {
    getPveFirewallScope: (...a: unknown[]) => scopeApi(...a),
    getPveFirewallOverview: (...a: unknown[]) => overviewApi(...a),
  },
}))

import { usePveFirewallForScope } from './usePveFirewallForScope'

const overview = {
  data: [{
    connection_id: 'c1', name: 'lab', scopes: [],
    findings: [
      { code: 'guest_firewall_inactive', severity: 'medium', scope_kind: 'lxc', scope_ref: 'pve1/101' },
      { code: 'guest_firewall_inactive', severity: 'medium', scope_kind: 'lxc', scope_ref: 'pve1/102' },
      { code: 'pve_firewall_disabled', severity: 'high', scope_kind: 'cluster', scope_ref: 'cluster' },
    ],
  }],
}

function setup() {
  return { s: usePveFirewallForScope(ref('c1'), ref('lxc' as const), ref('pve1/101')) }
}

beforeEach(() => {
  scopeApi.mockReset().mockResolvedValue({ data: { kind: 'lxc', ref: 'pve1/101', enabled: false, snapshot: { rules: [] } } })
  overviewApi.mockReset().mockResolvedValue(overview)
})

describe('usePveFirewallForScope', () => {
  it('keeps only the findings raised on exactly this scope', async () => {
    const { s } = setup()
    await s.load()
    expect(overviewApi).toHaveBeenCalledWith('c1')
    expect(s.scopeFindings.value.map((f) => f.scope_ref)).toEqual(['pve1/101'])
    expect(s.detail.value?.enabled).toBe(false)
    expect(s.notRecorded.value).toBe(false)
  })

  it('treats a 404 scope as "not recorded", not as an error', async () => {
    scopeApi.mockRejectedValue({ response: { status: 404 } })
    const { s } = setup()
    await s.load()
    expect(s.error.value).toBe('')
    expect(s.notRecorded.value).toBe(true)
  })

  it('reports other failures and clears stale data', async () => {
    const { s } = setup()
    await s.load()
    scopeApi.mockRejectedValue({ response: { status: 500 } })
    await s.load()
    expect(s.error.value).toBeTruthy()
    expect(s.detail.value).toBeNull()
    expect(s.scopeFindings.value).toEqual([])
  })
})
