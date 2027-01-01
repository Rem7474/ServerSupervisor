import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, shallowMount, flushPromises } from '@vue/test-utils'
import { setLocale } from '../../i18n'

const { getUptimeProbe, getUptimeHistory, getUptimeStats, getUptimeHistoryBuckets } = vi.hoisted(() => ({
  getUptimeProbe: vi.fn(),
  getUptimeHistory: vi.fn(),
  getUptimeStats: vi.fn(),
  getUptimeHistoryBuckets: vi.fn(),
}))

vi.mock('vue-router', () => ({
  useRoute: () => ({ params: { id: 'probe-1' } }),
}))

vi.mock('../../api', () => ({
  default: { getUptimeProbe, getUptimeHistory, getUptimeStats, getUptimeHistoryBuckets },
  getApiErrorMessage: (e: unknown) => String(e),
  isApiAbort: () => false,
}))

vi.mock('../../modules/monitoring/public', () => ({
  useDownSince: () => ({ value: { 'probe-1': '2026-01-01T10:00:00Z' } }),
}))

import UptimeDetailSection from './UptimeDetailSection.vue'

describe('UptimeDetailSection — autoRefresh when mounted without override props', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    setLocale('fr')
    getUptimeProbe.mockResolvedValue({ data: { id: 'probe-1', enabled: true, last_status: 'up', consecutive_failures: 0 } })
    getUptimeHistory.mockResolvedValue({ data: { results: [] } })
    getUptimeStats.mockResolvedValue({ data: { uptime_percent: 100, successful_checks: 1, total_checks: 1, avg_latency_ms: 10, p95_latency_ms: 10 } })
    getUptimeHistoryBuckets.mockResolvedValue({ data: { buckets: [] } })
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.clearAllMocks()
  })

  // Regression test: UptimeProbeDetailView.vue (the standalone
  // /monitoring/probes/:id route) mounts this component with neither
  // hideRefreshBar nor autoRefresh bound at all — not even `undefined`
  // explicitly. Vue casts an unbound optional `boolean` prop to `false`
  // (not `undefined`), which used to be misread as "an active override
  // pinned to false", permanently freezing auto-refresh off outside of
  // MonitoringHostDetailView's merged-bar case.
  it('still auto-refreshes on its own timer when no autoRefresh/hideRefreshBar prop is passed', async () => {
    const wrapper = mount(UptimeDetailSection, {
      props: { probeId: 'probe-1' },
    })

    await flushPromises()
    expect(getUptimeProbe).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-test="refresh-bar"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('Auto (30s)')
    expect(wrapper.text()).not.toContain('Pause')

    await vi.advanceTimersByTimeAsync(30_000)
    await flushPromises()

    expect(getUptimeProbe).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })
})

describe('UptimeDetailSection — heartbeat bar and latency chart', () => {
  beforeEach(() => {
    setLocale('fr')
    getUptimeProbe.mockResolvedValue({ data: { id: 'probe-1', enabled: true, last_status: 'down', consecutive_failures: 3 } })
    getUptimeHistory.mockResolvedValue({ data: { results: [] } })
    getUptimeStats.mockResolvedValue({ data: { uptime_percent: 98.5, successful_checks: 9, total_checks: 10, avg_latency_ms: 42, p95_latency_ms: 80 } })
    getUptimeHistoryBuckets.mockResolvedValue({
      data: {
        buckets: [
          { bucket_start: '2026-08-24T10:00:00Z', total_checks: 0, up_checks: 0, down_checks: 0, avg_latency_ms: 0 },
          { bucket_start: '2026-08-24T11:00:00Z', total_checks: 5, up_checks: 5, down_checks: 0, avg_latency_ms: 30 },
          { bucket_start: '2026-08-24T12:00:00Z', total_checks: 5, up_checks: 2, down_checks: 3, avg_latency_ms: 55 },
        ],
      },
    })
  })

  afterEach(() => {
    vi.clearAllMocks()
  })

  // shallowMount stubs the async ApexChart child (real ApexCharts SVG
  // rendering needs a real browser — see frontend/CLAUDE.md's browser-mode
  // note) while still exercising this component's own buildChartOptions()/
  // bucketColorClass()/bucketTitle() logic, which runs independently of
  // whether the chart itself renders.
  it('builds the latency chart series from buckets and colors/labels the heartbeat bar per bucket', async () => {
    const wrapper = shallowMount(UptimeDetailSection, {
      props: { probeId: 'probe-1' },
    })
    await flushPromises()
    await flushPromises()

    // DOWN status + consecutive failures.
    expect(wrapper.text()).toContain('DOWN')
    expect(wrapper.text()).toContain('98.50%')
    expect(wrapper.text()).toContain('9 OK / 10 checks')

    const buckets = wrapper.findAll('.tracking > div')
    expect(buckets).toHaveLength(3)
    // No checks at all -> neutral.
    expect(buckets[0].classes()).toContain('bg-secondary-lt')
    expect(buckets[0].attributes('title')).toContain('aucun check')
    // All checks succeeded -> success color.
    expect(buckets[1].classes()).toContain('bg-success')

    // A finger has no hover: the tapped block is written out.
    await buckets[1].trigger('click')
    expect(wrapper.find('[data-test="picked-bucket"]').text()).toBe(buckets[1].attributes('title'))
    expect(buckets[1].attributes('title')).toContain('5 OK')
    // At least one failure in the bucket -> danger color, even though some succeeded.
    expect(buckets[2].classes()).toContain('bg-danger')
    expect(buckets[2].attributes('title')).toContain('3 KO / 5')

    // The chart placeholder (stubbed) replaces the loading skeleton once
    // chartData/chartOptions are both populated.
    expect(wrapper.find('[data-test="latency-chart"]').html()).not.toContain('loading-skeleton')
  })

  it('plots the latency on a time axis whose labels follow the selected window', async () => {
    const wrapper = shallowMount(UptimeDetailSection, {
      props: { probeId: 'probe-1' },
      global: {
        stubs: { ApexChart: { name: 'ApexChart', props: ['options', 'series'], template: '<div />' } },
      },
    })
    await flushPromises()
    await flushPromises()

    const chart = wrapper.findComponent({ name: 'ApexChart' })
    const { xaxis, tooltip } = chart.props('options')
    const at = new Date('2026-08-24T11:00:00Z').getTime()

    expect(xaxis.type).toBe('datetime')
    expect(chart.props('series')[0].data[0].y).toBeNull()
    expect(chart.props('series')[0].data[1]).toEqual({ x: at, y: 30 })
    // Short windows: the time of day, without the seconds that made the labels collide.
    expect(xaxis.labels.formatter(at)).toMatch(/^\d{2}:\d{2}$/)
    expect(tooltip.x.formatter(at)).toMatch(/^\d{2}:\d{2}:\d{2}$/)

    await wrapper.findAll('button').find((b) => b.text() === '7j')?.trigger('click')
    await flushPromises()

    expect(getUptimeHistoryBuckets).toHaveBeenLastCalledWith('probe-1', 168, expect.anything())
    expect(xaxis.labels.formatter(at)).toMatch(/^\d{2}\/\d{2}$/)
    expect(tooltip.x.formatter(at)).toMatch(/^\d{2}\/\d{2}.+\d{2}:\d{2}$/)
  })
})

describe('UptimeDetailSection — error state', () => {
  beforeEach(() => {
    setLocale('fr')
  })

  it('shows the error alert instead of the KPI cards when the fetch fails', async () => {
    getUptimeProbe.mockRejectedValue(new Error('boom'))
    getUptimeHistory.mockResolvedValue({ data: { results: [] } })
    getUptimeStats.mockResolvedValue({ data: null })
    getUptimeHistoryBuckets.mockResolvedValue({ data: { buckets: [] } })

    const wrapper = mount(UptimeDetailSection, { props: { probeId: 'probe-1' } })
    await flushPromises()

    expect(wrapper.find('.alert-danger').exists()).toBe(true)
    expect(wrapper.text()).toContain('boom')
    vi.clearAllMocks()
  })
})

describe('UptimeDetailSection — background refresh', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    setLocale('fr')
    getUptimeProbe.mockResolvedValue({ data: { id: 'probe-1', enabled: true, last_status: 'up', consecutive_failures: 0 } })
    getUptimeHistory.mockResolvedValue({ data: { results: [] } })
    getUptimeStats.mockResolvedValue({ data: { uptime_percent: 100, successful_checks: 1, total_checks: 1, avg_latency_ms: 10, p95_latency_ms: 10 } })
    getUptimeHistoryBuckets.mockResolvedValue({ data: { buckets: [] } })
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.clearAllMocks()
  })

  it('keeps the KPIs on screen instead of flashing the skeleton on each auto-refresh', async () => {
    const wrapper = mount(UptimeDetailSection, { props: { probeId: 'probe-1' } })
    await flushPromises()
    expect(wrapper.text()).toContain('UP')

    getUptimeProbe.mockReturnValue(new Promise(() => {}))
    await vi.advanceTimersByTimeAsync(30_000)

    expect(getUptimeProbe).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).toContain('UP')
    const kpiSkeletons = wrapper.findAllComponents({ name: 'LoadingSkeleton' }).filter((c) => c.props('variant') === 'kpi')
    expect(kpiSkeletons).toHaveLength(0)
    wrapper.unmount()
  })
})

describe('UptimeDetailSection — ongoing outage', () => {
  beforeEach(() => {
    setLocale('fr')
    getUptimeHistory.mockResolvedValue({ data: { results: [] } })
    getUptimeStats.mockResolvedValue({ data: null })
    getUptimeHistoryBuckets.mockResolvedValue({ data: { buckets: [] } })
  })

  it('shows a switched-off probe as such, with no outage under way', async () => {
    getUptimeProbe.mockResolvedValue({
      data: { id: 'probe-1', enabled: false, last_status: 'down', consecutive_failures: 7, last_checked_at: '2026-01-01T10:00:00Z' },
    })

    getUptimeStats.mockResolvedValue({ data: { uptime_percent: 0, total_checks: 0, successful_checks: 0, avg_latency_ms: 0, p95_latency_ms: 0 } })
    getUptimeHistoryBuckets.mockResolvedValue({ data: { buckets: [] } })

    const wrapper = mount(UptimeDetailSection, { props: { probeId: 'probe-1' } })
    await flushPromises()

    expect(wrapper.text()).toContain('Suivi coupé')
    expect(wrapper.text()).not.toContain('DOWN')
    expect(wrapper.find('[data-test="down-since"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="last-checked"]').text()).toContain('Dernière vérification')
    expect(wrapper.find('.text-danger').exists()).toBe(false)
    // Nothing measured in the window: no zero figure, no chart left loading.
    expect(wrapper.text()).not.toContain('0.00%')
    expect(wrapper.find('[data-test="latency-chart"]').text()).toContain('Aucun check')
  })

  it('says since when a down probe is down, with its last error', async () => {
    getUptimeProbe.mockResolvedValue({ data: { id: 'probe-1', enabled: true, last_status: 'down', last_error: 'connexion refusée' } })
    const wrapper = shallowMount(UptimeDetailSection, { props: { probeId: 'probe-1' } })
    await flushPromises()

    const since = wrapper.find('[data-test="down-since"]')
    expect(since.text()).toContain('En panne depuis le')
    expect(since.text()).toContain('connexion refusée')
  })

  it('drops the date once the probe answers again', async () => {
    getUptimeProbe.mockResolvedValue({ data: { id: 'probe-1', enabled: true, last_status: 'up' } })
    const wrapper = shallowMount(UptimeDetailSection, { props: { probeId: 'probe-1' } })
    await flushPromises()
    expect(wrapper.find('[data-test="down-since"]').exists()).toBe(false)
  })
})

describe('UptimeDetailSection — recent history', () => {
  it('writes the day once for a period that does not leave it', async () => {
    setLocale('fr')
    getUptimeProbe.mockResolvedValue({ data: { id: 'probe-1', enabled: true, last_status: 'up', consecutive_failures: 0 } })
    getUptimeStats.mockResolvedValue({ data: { uptime_percent: 100 } })
    getUptimeHistoryBuckets.mockResolvedValue({ data: { buckets: [] } })
    const check = (checked_at: string) => ({ checked_at, success: true, status_code: 200, latency_ms: 10, error: '' })
    getUptimeHistory.mockResolvedValue({
      data: { results: [check('2026-03-04T12:05:00'), check('2026-03-04T12:00:00')] },
    })

    const wrapper = mount(UptimeDetailSection, { props: { probeId: 'probe-1' } })
    await flushPromises()

    const period = wrapper.get('tbody td').text()
    expect(period.match(/04\/03\/2026/g)).toHaveLength(1)
    wrapper.unmount()
  })
})
