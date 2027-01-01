import { beforeEach, describe, expect, it, vi } from 'vitest'

const getOverview = vi.fn()
const getGuests = vi.fn()
const getScope = vi.fn()
vi.mock('../api', () => ({
  default: {
    getPveFirewallOverview: (...a: unknown[]) => getOverview(...a),
    getProxmoxGuests: (...a: unknown[]) => getGuests(...a),
    getPveFirewallScope: (...a: unknown[]) => getScope(...a),
  },
}))

import { usePveFirewall } from './usePveFirewall'
import { usePveFirewallScope } from './usePveFirewallScope'

const overview = [
  {
    connection_id: 'c1', name: 'lab',
    scopes: [
      { kind: 'cluster', ref: 'cluster', access_status: 'ok', enabled: true, fetched_at: '', changed_at: '' },
      { kind: 'lxc', ref: 'pve1/101', access_status: 'forbidden', fetched_at: '', changed_at: '' },
    ],
    findings: [
      { code: 'guest_firewall_inactive', severity: 'medium', scope_kind: 'lxc', scope_ref: 'pve1/101' },
      { code: 'pve_firewall_disabled', severity: 'high', scope_kind: 'cluster', scope_ref: 'cluster' },
    ],
  },
  {
    connection_id: 'c2', name: 'prod', scopes: [],
    findings: [{ code: 'pve_rule_unused_ipset', severity: 'low', scope_kind: 'node', scope_ref: 'n2' }],
  },
]

beforeEach(() => {
  getOverview.mockReset().mockResolvedValue({ data: overview })
  getGuests.mockReset().mockResolvedValue({ data: [{ connection_id: 'c1', node_name: 'pve1', vmid: 101, name: 'web' }] })
  getScope.mockReset()
})

describe('usePveFirewall', () => {
  it('sorts findings by severity and names guests', async () => {
    const fw = usePveFirewall()
    await fw.load()
    expect(fw.findings.value.map((f) => f.severity)).toEqual(['high', 'medium', 'low'])
    expect(fw.findings.value[1].scopeLabel).toBe('web (pve1/101)')
    expect(fw.counts.value).toEqual({ high: 1, medium: 1, low: 1 })
  })

  it('names the cluster scope, which has no ref of its own', async () => {
    getOverview.mockResolvedValue({ data: [{
      connection_id: 'c1', name: 'lab', scopes: [],
      findings: [{ code: 'pve_firewall_disabled', severity: 'high', scope_kind: 'cluster', scope_ref: '' }],
    }] })
    const fw = usePveFirewall()
    await fw.load()
    expect(fw.findings.value[0].scopeLabel).toBe('Cluster')
  })

  it('filters by connection and severity', async () => {
    const fw = usePveFirewall()
    await fw.load()
    fw.connectionFilter.value = 'c1'
    expect(fw.findings.value).toHaveLength(2)
    fw.severityFilter.value = 'medium'
    expect(fw.findings.value.map((f) => f.code)).toEqual(['guest_firewall_inactive'])
    expect(fw.counts.value.low).toBe(0)
  })

  it('lists scopes the token could not read', async () => {
    const fw = usePveFirewall()
    await fw.load()
    expect(fw.unreadableScopes.value.map((s) => s.ref)).toEqual(['pve1/101'])
  })

  it('keeps the raw ref when guests cannot be loaded', async () => {
    getGuests.mockRejectedValue(new Error('x'))
    const fw = usePveFirewall()
    await fw.load()
    expect(fw.findings.value[1].scopeLabel).toBe('pve1/101')
    expect(fw.error.value).toBe('')
  })

  it('reports an overview failure', async () => {
    getOverview.mockRejectedValue(new Error('boom'))
    const fw = usePveFirewall('fallback')
    await fw.load()
    expect(fw.error.value).toBeTruthy()
    expect(fw.loading.value).toBe(false)
  })
})

describe('usePveFirewallScope', () => {
  it('loads a scope and clears it on failure', async () => {
    getScope.mockResolvedValueOnce({ data: { kind: 'lxc', ref: 'pve1/101', snapshot: { rules: [] } } })
    const s = usePveFirewallScope()
    await s.load('c1', 'lxc', 'pve1/101')
    expect(getScope).toHaveBeenCalledWith('c1', 'lxc', 'pve1/101')
    expect(s.detail.value?.ref).toBe('pve1/101')
    getScope.mockRejectedValueOnce(new Error('nope'))
    await s.load('c1', 'lxc', 'pve1/101')
    expect(s.detail.value).toBeNull()
    expect(s.error.value).toBeTruthy()
  })
})
