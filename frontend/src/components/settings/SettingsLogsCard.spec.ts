import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import api from '../../api'
import { useConfirmDialog } from '../../composables/useConfirmDialog'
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
  it('says who can enable logs when the server has them disabled', async () => {
    mocked.getLogsStatus.mockRejectedValue({ response: { status: 404 } })
    const w = mountCard()
    await flushPromises()
    expect(w.text()).toContain('Ask the person who runs it')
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

  it('deletes a custom rule only after the confirmation is accepted', async () => {
    mocked.deleteLogDetectionRule.mockResolvedValue({} as never)
    const w = mountCard()
    await flushPromises()
    const dialog = useConfirmDialog()
    await w.find('.btn-ghost-danger').trigger('click')
    dialog.onCancel()
    await flushPromises()
    expect(mocked.deleteLogDetectionRule).not.toHaveBeenCalled()
    await w.find('.btn-ghost-danger').trigger('click')
    dialog.onConfirm()
    await flushPromises()
    expect(mocked.deleteLogDetectionRule).toHaveBeenCalledWith('oom')
  })

  it('opens the creation form, and saves it with the typed values', async () => {
    mocked.createLogDetectionRule.mockResolvedValue({ data: rules[1] } as never)
    const w = mountCard()
    await flushPromises()
    await w.find('.btn-primary').trigger('click')
    const inputs = w.findAll('input')
    await inputs[0].setValue('my_rule')
    await inputs[1].setValue('My rule')
    await inputs[3].setValue('"error"')
    const primaries = w.findAll('button.btn-primary')
    await primaries[primaries.length - 1].trigger('click')
    await flushPromises()
    expect(mocked.createLogDetectionRule).toHaveBeenCalledWith(expect.objectContaining({ key: 'my_rule', name: 'My rule', query: '"error"' }))
  })

  it('opens a rule in edit mode with its key locked in place', async () => {
    const w = mountCard()
    await flushPromises()
    await w.findAll('tbody tr')[1].findAll('button')[1].trigger('click')
    const key = w.findAll('input')[0].element as HTMLInputElement
    expect(key.value).toBe('oom')
  })
})
