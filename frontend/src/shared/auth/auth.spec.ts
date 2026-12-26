import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useAuthStore } from '../../stores/auth'
import { ACTIONS } from './actions'
import { accessFor, serverActions } from './testing'

const getProfile = vi.hoisted(() => vi.fn())
vi.mock('../../api', () => ({ default: { getProfile } }))

beforeEach(() => {
  localStorage.clear()
  setActivePinia(createPinia())
  getProfile.mockReset()
  vi.resetModules()
})

const load = async () => await import('./index')

it('knows exactly the actions of the server', () => {
  expect([...ACTIONS].sort()).toEqual(serverActions.map((a) => a.name).sort())
})

describe('can', () => {
  it('grants nothing before the server has answered', async () => {
    const { can } = await load()
    useAuthStore().setAuth({ role: 'admin' }, 'a')
    expect(can('hosts.manage')).toBe(false)
  })

  it('follows the list of the server', async () => {
    const { can } = await load()
    useAuthStore().setAccess('operator', accessFor('operator'))
    expect(can('docker.run', { hostId: 'any' })).toBe(true)
    expect(can('hosts.manage')).toBe(false)
  })

  it('limits an action to the hosts that carry it', async () => {
    const { can } = await load()
    useAuthStore().setAccess('operator', { actions: ['commands.read'], restricted: true, hosts: { web: ['docker.run'], db: [] } })
    expect(can('docker.run', { hostId: 'web' })).toBe(true)
    expect(can('docker.run', { hostId: 'db' })).toBe(false)
    expect(can('docker.run', { hostId: 'unknown' })).toBe(false)
    expect(can('docker.run')).toBe(true)
    expect(can('apt.run')).toBe(false)
  })
})

describe('ensureAccess', () => {
  it('waits for the server when nothing is known, then keeps the answer', async () => {
    const { can, ensureAccess } = await load()
    getProfile.mockResolvedValue({ data: { role: 'admin', access: accessFor('admin') } })
    useAuthStore().setAuth({ role: 'admin' }, 'a')
    await ensureAccess()
    expect(can('hosts.manage')).toBe(true)
    await ensureAccess()
    expect(getProfile).toHaveBeenCalledTimes(1)

    setActivePinia(createPinia())
    expect(useAuthStore().access?.actions).toContain('hosts.manage')
  })

  it('uses the last known rights at once and corrects them, role included', async () => {
    const { can, ensureAccess } = await load()
    useAuthStore().setAccess('admin', accessFor('admin'))
    let answer: (value: unknown) => void = () => {}
    getProfile.mockReturnValue(new Promise((resolve) => { answer = resolve }))
    await ensureAccess()
    expect(can('hosts.manage')).toBe(true)
    answer({ data: { role: 'viewer', access: accessFor('viewer') } })
    await vi.waitFor(() => expect(can('hosts.manage')).toBe(false))
    expect(useAuthStore().role).toBe('viewer')
  })

  it('asks again for the next account, and after a failure', async () => {
    const { ensureAccess } = await load()
    const auth = useAuthStore()
    getProfile.mockRejectedValueOnce(new Error('down'))
    auth.setAuth({ role: 'admin' }, 'a')
    await ensureAccess()
    expect(auth.access).toBeNull()
    getProfile.mockResolvedValue({ data: { role: 'viewer', access: accessFor('viewer') } })
    await ensureAccess()
    expect(auth.access?.actions).toEqual([])
    auth.logout()
    expect(auth.access).toBeNull()
    auth.setAuth({ role: 'viewer' }, 'b')
    await ensureAccess()
    expect(getProfile).toHaveBeenCalledTimes(3)
  })
})
