import { beforeEach, describe, expect, it, vi } from 'vitest'
import api from '../api'
import { useLogDetection } from './useLogDetection'

vi.mock('../api', () => ({
  default: {
    getLogsStatus: vi.fn(),
    getLogDetectionRules: vi.fn(),
    createLogDetectionRule: vi.fn(),
    updateLogDetectionRule: vi.fn(),
    deleteLogDetectionRule: vi.fn(),
  },
}))

const mocked = vi.mocked(api, true)
const rule = { key: 'ssh_root_login', name: 'SSH root', description: '', query: 'q', window_seconds: 300, enabled: true, builtin: true, created_at: '', updated_at: '' }

beforeEach(() => {
  vi.clearAllMocks()
  mocked.getLogsStatus.mockResolvedValue({ data: { hosts: [{ hostId: 'h', lines: 5, lastSent: '' }, { hostId: 'i', lines: 7, lastSent: '' }], rejected: {}, healthy: true } } as never)
  mocked.getLogDetectionRules.mockResolvedValue({ data: [rule] } as never)
})

describe('useLogDetection', () => {
  it('loads status and rules and totals the ingested lines', async () => {
    const d = useLogDetection()
    await d.load()
    expect(d.rules.value).toHaveLength(1)
    expect(d.totalLines.value).toBe(12)
    expect(d.disabled.value).toBe(false)
  })

  it('reports logs disabled on a 404 instead of an error', async () => {
    mocked.getLogsStatus.mockRejectedValue({ response: { status: 404 } })
    const d = useLogDetection()
    await d.load()
    expect(d.disabled.value).toBe(true)
    expect(d.error.value).toBe('')
  })

  it('toggle sends the rule back with the enabled flag flipped', async () => {
    mocked.updateLogDetectionRule.mockResolvedValue({ data: rule } as never)
    const d = useLogDetection()
    await d.toggle(rule)
    expect(mocked.updateLogDetectionRule).toHaveBeenCalledWith('ssh_root_login', expect.objectContaining({ enabled: false, query: 'q' }))
  })

  it('creates when no rule is being edited and updates otherwise', async () => {
    mocked.createLogDetectionRule.mockResolvedValue({ data: rule } as never)
    mocked.updateLogDetectionRule.mockResolvedValue({ data: rule } as never)
    const d = useLogDetection()
    d.openCreate()
    await d.save()
    expect(mocked.createLogDetectionRule).toHaveBeenCalledTimes(1)
    d.openEdit(rule)
    await d.save()
    expect(mocked.updateLogDetectionRule).toHaveBeenCalledWith('ssh_root_login', expect.objectContaining({ name: 'SSH root' }))
    expect(d.showForm.value).toBe(false)
  })

  it('keeps the form open and shows the error when saving fails', async () => {
    mocked.createLogDetectionRule.mockRejectedValue({ response: { data: { error: 'bad' } } })
    const d = useLogDetection('fallback')
    d.openCreate()
    await d.save()
    expect(d.showForm.value).toBe(true)
    expect(d.error.value).not.toBe('')
  })

  it('removes a rule then reloads', async () => {
    mocked.deleteLogDetectionRule.mockResolvedValue({} as never)
    const d = useLogDetection()
    await d.remove(rule)
    expect(mocked.deleteLogDetectionRule).toHaveBeenCalledWith('ssh_root_login')
    expect(mocked.getLogDetectionRules).toHaveBeenCalled()
  })

  it('surfaces a non-404 load failure as an error, not as disabled', async () => {
    mocked.getLogsStatus.mockRejectedValue({ response: { status: 500, data: { error: 'boom' } } })
    const d = useLogDetection('fallback')
    await d.load()
    expect(d.disabled.value).toBe(false)
    expect(d.error.value).not.toBe('')
  })

  it('reports a failed toggle or removal without reloading', async () => {
    mocked.updateLogDetectionRule.mockRejectedValue({ response: { data: { error: 'nope' } } })
    mocked.deleteLogDetectionRule.mockRejectedValue({ response: { data: { error: 'nope' } } })
    const d = useLogDetection('fallback')
    await d.toggle(rule)
    expect(d.error.value).not.toBe('')
    d.error.value = ''
    await d.remove(rule)
    expect(d.error.value).not.toBe('')
    expect(mocked.getLogDetectionRules).not.toHaveBeenCalled()
  })

  it('cancel closes the form and clears the error', () => {
    const d = useLogDetection()
    d.openCreate()
    d.error.value = 'x'
    d.cancel()
    expect(d.showForm.value).toBe(false)
    expect(d.error.value).toBe('')
  })
})
