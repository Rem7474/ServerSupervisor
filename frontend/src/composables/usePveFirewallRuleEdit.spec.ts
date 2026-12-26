import { beforeEach, describe, expect, it, vi } from 'vitest'

const createApi = vi.fn()
const updateApi = vi.fn()
const deleteApi = vi.fn()
vi.mock('../api', () => ({
  default: {
    createPveFirewallRule: (...a: unknown[]) => createApi(...a),
    updatePveFirewallRule: (...a: unknown[]) => updateApi(...a),
    deletePveFirewallRule: (...a: unknown[]) => deleteApi(...a),
  },
}))

import { ruleToInput, usePveFirewallRuleEdit } from './usePveFirewallRuleEdit'
import type { PveFirewallRule, PveFirewallTarget } from '../types/pveFirewall'

const target: PveFirewallTarget = { connection_id: 'c1', kind: 'lxc', ref: 'pve1/101' }
const rule = { pos: 2, type: 'in', action: 'DROP', enable: 1, dport: '22', proto: 'tcp', 'icmp-type': 'echo-request' } as unknown as PveFirewallRule

beforeEach(() => { createApi.mockReset(); updateApi.mockReset(); deleteApi.mockReset() })

describe('ruleToInput', () => {
  it('keeps every editable field and defaults the missing ones', () => {
    const input = ruleToInput(rule)
    expect(input).toMatchObject({ type: 'in', action: 'DROP', enable: true, dport: '22', proto: 'tcp', icmp_type: 'echo-request', source: '', comment: '' })
  })

  it('falls back to ACCEPT / in for an unexpected action or direction', () => {
    const input = ruleToInput({ pos: 0, type: 'forward', action: 'NOPE' } as unknown as PveFirewallRule)
    expect(input.type).toBe('in')
    expect(input.action).toBe('ACCEPT')
  })

  it('keeps a security group inclusion as one', () => {
    const input = ruleToInput({ pos: 0, type: 'group', action: 'web', enable: 1 } as PveFirewallRule)
    expect(input).toMatchObject({ type: 'group', action: 'web' })
  })
})

describe('usePveFirewallRuleEdit', () => {
  it('create/update/delete resolve true and clear the error', async () => {
    createApi.mockResolvedValue({}); updateApi.mockResolvedValue({}); deleteApi.mockResolvedValue({})
    const e = usePveFirewallRuleEdit()
    expect(await e.create(target, ruleToInput(rule))).toBe(true)
    expect(await e.update(target, 2, ruleToInput(rule))).toBe(true)
    expect(await e.remove(target, 2, 'r1')).toBe(true)
    expect(createApi).toHaveBeenCalledWith(target, ruleToInput(rule))
    expect(updateApi).toHaveBeenCalledWith(target, 2, ruleToInput(rule))
    expect(deleteApi).toHaveBeenCalledWith(target, 2, 'r1')
    expect(e.error.value).toBe('')
    expect(e.saving.value).toBe(false)
  })

  it('move sends the same rule with move_to shifted by the delta', async () => {
    updateApi.mockResolvedValue({})
    const e = usePveFirewallRuleEdit()
    await e.move(target, rule, -1, 'r1')
    expect(updateApi).toHaveBeenCalledWith(target, 2, { ...ruleToInput(rule), move_to: 1, revision: 'r1' })
  })

  it('exposes the failure and resolves false', async () => {
    deleteApi.mockRejectedValue({ response: { data: { error: 'refused' } } })
    const e = usePveFirewallRuleEdit('fallback')
    expect(await e.remove(target, 2, 'r1')).toBe(false)
    expect(e.error.value).not.toBe('')
    expect(e.conflict.value).toBe(false)
    expect(e.saving.value).toBe(false)
  })
})
