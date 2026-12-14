import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { setLocale } from '../../i18n'

const { getExposureSummary } = vi.hoisted(() => ({ getExposureSummary: vi.fn() }))
vi.mock('../../api', () => ({ default: { getExposureSummary } }))

import DashboardExposure from './DashboardExposure.vue'

const mountCard = () => mount(DashboardExposure, { global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } } })

beforeEach(() => {
  setLocale('fr')
  vi.clearAllMocks()
})

describe('DashboardExposure', () => {
  it('stays hidden when nothing is exposed', async () => {
    getExposureSummary.mockResolvedValue({ data: { critical: 0, high: 0, medium: 0, low: 0 } })
    const w = mountCard()
    await flushPromises()
    expect(w.find('[data-test="dashboard-exposure"]').exists()).toBe(false)
  })

  it('lists only the severities that have open findings', async () => {
    getExposureSummary.mockResolvedValue({ data: { critical: 2, high: 0, medium: 1, low: 0 } })
    const w = mountCard()
    await flushPromises()
    expect(w.find('[data-test="dash-critical"]').text()).toContain('2')
    expect(w.find('[data-test="dash-medium"]').exists()).toBe(true)
    expect(w.find('[data-test="dash-high"]').exists()).toBe(false)
  })

  it('stays hidden when the summary request fails', async () => {
    getExposureSummary.mockRejectedValue(new Error('down'))
    const w = mountCard()
    await flushPromises()
    expect(w.find('[data-test="dashboard-exposure"]').exists()).toBe(false)
  })
})
