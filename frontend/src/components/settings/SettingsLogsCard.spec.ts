import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import api from '../../api'
import SettingsLogsCard from './SettingsLogsCard.vue'

vi.mock('../../api', () => ({
  default: {
    getLogsStatus: vi.fn(),
    getLogDetectionRules: vi.fn(),
    createLogDetectionRule: vi.fn(),
    updateLogDetectionRule: vi.fn(),
    deleteLogDetectionRule: vi.fn(),
  },
}))
const mocked = vi.mocked(api, true)
const base = { description: '', query: 'q', window_seconds: 300, enabled: true, created_at: '', updated_at: '' }
const rules = [
  { ...base, key: 'ssh_root_login', name: 'SSH root', builtin: true },
  { ...base, key: 'oom', name: 'OOM', builtin: false },
]
const mountCard = (admin = true) => mount(SettingsLogsCard, {
  props: { authIsAdmin: admin },
  global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } },
})

beforeEach(() => {
  vi.clearAllMocks()
  mocked.getLogsStatus.mockResolvedValue({ data: { hosts: [], rejected: {}, healthy: true } } as never)
  mocked.getLogDetectionRules.mockResolvedValue({ data: rules } as never)
})

describe('SettingsLogsCard', () => {
  it('explains how to enable logs when the server has them disabled', async () => {
    mocked.getLogsStatus.mockRejectedValue({ response: { status: 404 } })
    const w = mountCard()
    await flushPromises()
    expect(w.text()).toContain('LOGS_ENABLED')
    expect(w.find('table').exists()).toBe(false)
  })

  it('lets only custom rules be deleted, built-ins can just be disabled', async () => {
    const w = mountCard()
    await flushPromises()
    const rows = w.findAll('tbody tr')
    expect(rows).toHaveLength(2)
    expect(rows[0].find('.btn-ghost-danger').exists()).toBe(false)
    expect(rows[1].find('.btn-ghost-danger').exists()).toBe(true)
  })

  it('hides every action for a non-admin', async () => {
    const w = mountCard(false)
    await flushPromises()
    expect(w.findAll('button')).toHaveLength(0)
  })

  it('disables a rule through the toggle button', async () => {
    mocked.updateLogDetectionRule.mockResolvedValue({ data: rules[0] } as never)
    const w = mountCard()
    await flushPromises()
    await w.findAll('tbody tr')[0].findAll('button')[0].trigger('click')
    expect(mocked.updateLogDetectionRule).toHaveBeenCalledWith('ssh_root_login', expect.objectContaining({ enabled: false }))
  })
})
