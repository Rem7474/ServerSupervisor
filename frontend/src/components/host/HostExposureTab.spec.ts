import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { setLocale } from '../../i18n'
import { useAuthStore } from '../../stores/auth'

const { getHostExposure, getHostExposureFindings, getHostExposureSurface, ackExposureFinding } = vi.hoisted(() => ({
  getHostExposure: vi.fn(),
  getHostExposureFindings: vi.fn(),
  getHostExposureSurface: vi.fn(),
  ackExposureFinding: vi.fn(),
}))
vi.mock('../../api', () => ({
  default: { getHostExposure, getHostExposureFindings, getHostExposureSurface, ackExposureFinding },
}))

import HostExposureTab from './HostExposureTab.vue'

const exposure = {
  host_id: 'h1',
  ip_address: '10.0.0.1',
  since: new Date().toISOString(),
  domains: [{
    proxy_host_id: 'p1', connection_id: 'c1', connection_name: 'main', domain_name: 'app.example.com',
    forward_port: 443, ssl_enabled: true, npm_enabled: true, requests: 10, bytes: 1024,
    errors_4xx: 0, errors_5xx: 0, suspicious_requests: 0, blocked_requests: 0,
  }],
  total_requests: 10,
  total_suspicious_requests: 0,
  total_blocked_requests: 0,
}

beforeEach(() => {
  setLocale('fr')
  vi.clearAllMocks()
  vi.useFakeTimers()
  setActivePinia(createPinia())
  useAuthStore().role = 'operator'
  getHostExposureFindings.mockResolvedValue({ data: [] })
  getHostExposureSurface.mockResolvedValue({ data: { listeners: [], truncated: false } })
})

async function openDomains(wrapper: ReturnType<typeof mount>): Promise<void> {
  await wrapper.find('[data-test="section-domains"]').trigger('click')
}

afterEach(() => {
  vi.useRealTimers()
})

describe('HostExposureTab', () => {
  it('loads exposure data on mount and emits the domain count', async () => {
    getHostExposure.mockResolvedValue({ data: exposure })
    const wrapper = mount(HostExposureTab, { props: { hostId: 'h1' } })
    await flushPromises()

    expect(getHostExposure).toHaveBeenCalledWith('h1', '24h')
    expect(wrapper.emitted('loaded')?.[0]).toEqual([1])
  })

  it('shows the loading spinner while the request is in flight', async () => {
    let resolveFn: (v: unknown) => void = () => {}
    getHostExposure.mockReturnValue(new Promise((resolve) => { resolveFn = resolve }))
    const wrapper = mount(HostExposureTab, { props: { hostId: 'h1' } })
    await openDomains(wrapper)

    expect(wrapper.find('.spinner-border').exists()).toBe(true)
    resolveFn({ data: exposure })
    await flushPromises()
    expect(wrapper.find('.spinner-border').exists()).toBe(false)
  })

  it('does not emit "loaded" and keeps exposure null when the request fails', async () => {
    getHostExposure.mockRejectedValue({ response: { data: {} } })
    const wrapper = mount(HostExposureTab, { props: { hostId: 'h1' } })
    await flushPromises()
    await openDomains(wrapper)

    expect(wrapper.emitted('loaded')).toBeFalsy()
    expect(wrapper.find('.spinner-border').exists()).toBe(false)
  })

  it('reloads with the new period when a period button is clicked', async () => {
    getHostExposure.mockResolvedValue({ data: exposure })
    const wrapper = mount(HostExposureTab, { props: { hostId: 'h1' } })
    await flushPromises()
    await openDomains(wrapper)

    const sevenDayButton = wrapper.findAll('button').find((b) => b.text() === '7j')
    await sevenDayButton!.trigger('click')
    await flushPromises()

    expect(getHostExposure).toHaveBeenLastCalledWith('h1', '168h')
  })

  it('auto-refreshes on the timer while autoRefresh stays enabled', async () => {
    getHostExposure.mockResolvedValue({ data: exposure })
    mount(HostExposureTab, { props: { hostId: 'h1' } })
    await flushPromises()
    expect(getHostExposure).toHaveBeenCalledTimes(1)

    await vi.advanceTimersByTimeAsync(60_000)
    expect(getHostExposure).toHaveBeenCalledTimes(2)
  })

  it('stops the refresh timer on unmount', async () => {
    getHostExposure.mockResolvedValue({ data: exposure })
    const wrapper = mount(HostExposureTab, { props: { hostId: 'h1' } })
    await flushPromises()
    wrapper.unmount()

    await vi.advanceTimersByTimeAsync(120_000)
    expect(getHostExposure).toHaveBeenCalledTimes(1)
  })

  it('opens on the findings section and acknowledges with a reason, then reloads', async () => {
    getHostExposure.mockResolvedValue({ data: exposure })
    getHostExposureFindings.mockResolvedValue({ data: [{
      id: 9, host_id: 'h1', rule_key: 'ssh_password_auth', subject: 'sshd', severity: 'medium', evidence: {},
      first_seen: '2026-01-01T00:00:00Z', last_seen: '2026-01-01T00:00:00Z',
    }] })
    ackExposureFinding.mockResolvedValue({})
    const wrapper = mount(HostExposureTab, { props: { hostId: 'h1' } })
    await flushPromises()

    expect(getHostExposureFindings).toHaveBeenCalledWith('h1', { severity: undefined, status: 'open' })
    expect(wrapper.find('[data-test="finding-9"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="section-findings"] .badge').text()).toBe('1')

    await wrapper.find('[data-test="ack-open"]').trigger('click')
    await wrapper.find('[data-test="ack-reason"]').setValue('politique interne')
    await wrapper.find('[data-test="ack-form-9"] form').trigger('submit')
    await flushPromises()

    expect(ackExposureFinding).toHaveBeenCalledWith(9, 'politique interne')
    expect(getHostExposureFindings).toHaveBeenCalledTimes(2)
  })

  it('shows the reported surface in its own section and an error when it fails', async () => {
    getHostExposure.mockResolvedValue({ data: exposure })
    getHostExposureSurface.mockResolvedValue({ data: {
      listeners: [{ proto: 'tcp', bind_ip: '0.0.0.0', port: 80, scope: 'any' }], truncated: false,
      collected_at: '2026-01-01T00:00:00Z',
    } })
    const wrapper = mount(HostExposureTab, { props: { hostId: 'h1' } })
    await flushPromises()
    await wrapper.find('[data-test="section-surface"]').trigger('click')
    expect(wrapper.findAll('[data-test="listener-row"]')).toHaveLength(1)

    getHostExposureSurface.mockRejectedValue({ response: { data: {} } })
    const failing = mount(HostExposureTab, { props: { hostId: 'h2' } })
    await flushPromises()
    await failing.find('[data-test="section-surface"]').trigger('click')
    expect(failing.find('.alert-danger').exists()).toBe(true)
  })
})
