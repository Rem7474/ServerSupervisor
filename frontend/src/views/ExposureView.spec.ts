import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { setLocale } from '../i18n'
import { useAuthStore } from '../stores/auth'

const api = vi.hoisted(() => ({
  getExposureFindings: vi.fn(),
  getExposureSummary: vi.fn(),
  ackExposureFinding: vi.fn(),
  unackExposureFinding: vi.fn(),
}))
vi.mock('../api', () => ({ default: api }))

import ExposureView from './ExposureView.vue'

const f = {
  id: 3, host_id: 'h1', host_name: 'srv', rule_key: 'ssh_password_auth', subject: 'sshd', severity: 'medium',
  evidence: {}, first_seen: '2026-01-01T00:00:00Z', last_seen: '2026-01-01T00:00:00Z',
}

function mountView(role = 'admin') {
  setActivePinia(createPinia())
  useAuthStore().role = role
  return mount(ExposureView, { global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } } })
}

beforeEach(() => {
  setLocale('fr')
  vi.clearAllMocks()
  api.getExposureFindings.mockResolvedValue({ data: [f] })
  api.getExposureSummary.mockResolvedValue({ data: { critical: 1, high: 0, medium: 1, low: 0 } })
})

describe('ExposureView', () => {
  it('loads findings and the summary on mount', async () => {
    const w = mountView()
    await flushPromises()
    expect(api.getExposureFindings).toHaveBeenCalledWith({ severity: undefined, status: 'open' })
    expect(w.find('[data-test="kpi-critical"]').text()).toContain('1')
    expect(w.find('[data-test="finding-3"]').exists()).toBe(true)
  })

  it('filters by severity when a KPI is clicked, and clears it on a second click', async () => {
    const w = mountView()
    await flushPromises()
    await w.find('[data-test="kpi-critical"]').trigger('click')
    expect(api.getExposureFindings).toHaveBeenLastCalledWith({ severity: 'critical', status: 'open' })
    await w.find('[data-test="kpi-critical"]').trigger('click')
    expect(api.getExposureFindings).toHaveBeenLastCalledWith({ severity: undefined, status: 'open' })
  })

  it('acknowledges with a reason then refreshes findings and summary', async () => {
    api.ackExposureFinding.mockResolvedValue({})
    const w = mountView()
    await flushPromises()
    await w.find('[data-test="ack-open"]').trigger('click')
    await w.find('[data-test="ack-reason"]').setValue('accepté')
    await w.find('[data-test="ack-form-3"] form').trigger('submit')
    await flushPromises()
    expect(api.ackExposureFinding).toHaveBeenCalledWith(3, 'accepté')
    expect(api.getExposureFindings).toHaveBeenCalledTimes(2)
    expect(api.getExposureSummary).toHaveBeenCalledTimes(2)
  })

  it('hides acknowledgement from viewers', async () => {
    const w = mountView('viewer')
    await flushPromises()
    expect(w.find('[data-test="ack-open"]').exists()).toBe(false)
  })

  it('surfaces a load error', async () => {
    api.getExposureFindings.mockRejectedValue({ response: { data: {} } })
    const w = mountView()
    await flushPromises()
    expect(w.find('.alert-danger').exists()).toBe(true)
  })

  it('shows the error and keeps the summary stale when acknowledgement fails', async () => {
    api.ackExposureFinding.mockRejectedValue({ response: { data: { error: 'nope' } } })
    const w = mountView()
    await flushPromises()
    await w.find('[data-test="ack-open"]').trigger('click')
    await w.find('[data-test="ack-reason"]').setValue('x')
    await w.find('[data-test="ack-form-3"] form').trigger('submit')
    await flushPromises()
    expect(w.find('.alert-danger').exists()).toBe(true)
    expect(api.getExposureSummary).toHaveBeenCalledTimes(1)
  })
})
