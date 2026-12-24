import { describe, it, expect, vi, beforeEach } from 'vitest'
import { defineComponent } from 'vue'
import { mount } from '@vue/test-utils'
import { setLocale } from '../i18n'

const api = vi.hoisted(() => ({ getClaudeAccess: vi.fn(), revokeClaudeAccess: vi.fn() }))
const confirm = vi.hoisted(() => vi.fn())
vi.mock('../api', () => ({ default: api }))
vi.mock('./useConfirmDialog', () => ({ useConfirmDialog: () => ({ confirm }) }))

import { useClaudeAccess } from './useClaudeAccess'

const grant = { id: 'g1', client_name: 'Claude', username: 'remy' } as never

function setup() {
  let r!: ReturnType<typeof useClaudeAccess>
  mount(defineComponent({ setup() { r = useClaudeAccess(); return () => null } }))
  return r
}

describe('useClaudeAccess', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    setLocale('fr')
    api.getClaudeAccess.mockResolvedValue({ data: { enabled: true, grants: [] } })
  })

  it('revokes only after confirmation, then reads the list again', async () => {
    const r = setup()
    confirm.mockResolvedValueOnce(false)
    await r.revoke(grant)
    expect(api.revokeClaudeAccess).not.toHaveBeenCalled()

    confirm.mockResolvedValueOnce(true)
    await r.revoke(grant)
    expect(api.revokeClaudeAccess).toHaveBeenCalledWith('g1')
    expect(api.getClaudeAccess).toHaveBeenCalledOnce()
    expect(r.success.value).toBe("L'accès de Claude est coupé")
  })

  it('never says an access is cut when the server refused', async () => {
    const r = setup()
    confirm.mockResolvedValue(true)
    api.revokeClaudeAccess.mockRejectedValue(new Error('non'))
    await r.revoke(grant)
    expect(r.success.value).toBe('')
    expect(r.error.value).toBe('non')
  })
})
