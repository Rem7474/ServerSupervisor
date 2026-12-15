import { describe, expect, it, vi } from 'vitest'

const { get } = vi.hoisted(() => ({ get: vi.fn() }))
vi.mock('./client', () => ({ api: { get } }))

import { proxmoxApi } from './proxmox'

describe('proxmox firewall API', () => {
  it('scopes the overview to a connection only when one is given', () => {
    proxmoxApi.getPveFirewallOverview()
    expect(get).toHaveBeenLastCalledWith('/v1/proxmox/firewall', { params: {}, signal: undefined })
    proxmoxApi.getPveFirewallOverview('c1')
    expect(get).toHaveBeenLastCalledWith('/v1/proxmox/firewall', { params: { connection_id: 'c1' }, signal: undefined })
  })

  it('passes scope, changes and evaluation parameters through', () => {
    proxmoxApi.getPveFirewallScope('c1', 'lxc', 'n/1')
    expect(get).toHaveBeenLastCalledWith('/v1/proxmox/firewall/scope', { params: { connection_id: 'c1', kind: 'lxc', ref: 'n/1' }, signal: undefined })
    proxmoxApi.getPveFirewallChanges('c1')
    expect(get).toHaveBeenLastCalledWith('/v1/proxmox/firewall/changes', { params: { connection_id: 'c1', limit: 100 }, signal: undefined })
    const q = { connection_id: 'c1', guest: 'n/1', src: '1.1.1.1', proto: 'tcp', dport: 22 }
    proxmoxApi.evaluatePveFirewall(q)
    expect(get).toHaveBeenLastCalledWith('/v1/proxmox/firewall/evaluate', { params: q, signal: undefined })
  })
})
