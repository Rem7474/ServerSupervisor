import { beforeEach, describe, expect, it, vi } from 'vitest'

const api = vi.hoisted(() => ({
  getExposureSummary: vi.fn(),
  getPveFirewallOverview: vi.fn(),
  getNetworkPolicyCompliance: vi.fn(),
  getNetworkPolicy: vi.fn(),
}))
vi.mock('../api', () => ({ default: api }))

import { useSecurityPosture } from './useSecurityPosture'
import { signIn } from '../shared/auth/testing'

beforeEach(() => { signIn('admin') })

beforeEach(() => {
  api.getExposureSummary.mockReset().mockResolvedValue({ data: { critical: 1, high: 2, medium: 0, low: 3 } })
  api.getPveFirewallOverview.mockReset().mockResolvedValue({
    data: [
      { connection_id: 'c', name: 'lab', scopes: [{ access_status: 'forbidden' }, { access_status: 'ok' }], findings: [{ severity: 'high' }, { severity: 'low' }] },
      { connection_id: 'd', name: 'prod', scopes: [{ access_status: 'error' }], findings: [{ severity: 'high' }] },
    ],
  })
  api.getNetworkPolicyCompliance.mockReset().mockResolvedValue({ data: { open: 4, configured: true, findings: [] } })
  api.getNetworkPolicy.mockReset().mockResolvedValue({ data: { zones: [], flows: [{ status: 'pending' }, { status: 'active' }, { status: 'pending' }] } })
})

describe('useSecurityPosture', () => {
  it('aggregates each source and counts what needs attention', async () => {
    const p = useSecurityPosture()
    await p.load()
    expect(p.exposureTotal.value).toBe(6)
    expect(p.firewall.value).toEqual({ counts: { high: 2, medium: 0, low: 1 }, unreadable: 2 })
    expect(p.policy.value).toEqual({ open: 4, configured: true, pendingFlows: 2 })
    // critical+high exposure (3) + high firewall (2) + open policy deviations (4)
    expect(p.attention.value).toBe(9)
    expect(p.loading.value).toBe(false)
  })

  it('reports a failing source as unavailable without hiding the others', async () => {
    api.getPveFirewallOverview.mockRejectedValue(new Error('x'))
    api.getNetworkPolicy.mockRejectedValue(new Error('x'))
    const p = useSecurityPosture()
    await p.load()
    expect(p.firewall.value).toBeNull()
    expect(p.policy.value).toBeNull()
    expect(p.exposure.value).not.toBeNull()
    expect(p.attention.value).toBe(3)
  })
})
