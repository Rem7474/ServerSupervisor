import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { setLocale } from '../../i18n'
import HostTimelineTab from './HostTimelineTab.vue'

const { getHostTimeline } = vi.hoisted(() => ({ getHostTimeline: vi.fn() }))

vi.mock('../../api', () => ({
  default: { getHostTimeline },
  getApiErrorMessage: (e: unknown) => String(e),
}))

describe('HostTimelineTab', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setLocale('fr')
  })

  it('shows the triggering user for an event that has one', async () => {
    getHostTimeline.mockResolvedValue({
      data: {
        events: [
          { id: 'cmd-1', type: 'command', timestamp: new Date().toISOString(), title: 'apt upgrade', status: 'completed', user: 'bob' },
        ],
      },
    })

    const wrapper = mount(HostTimelineTab, { props: { hostId: 'h1' } })
    await flushPromises()

    expect(wrapper.text()).toContain('bob')
  })

  it('renders a placeholder in the Utilisateur column when the event has none (e.g. an incident)', async () => {
    getHostTimeline.mockResolvedValue({
      data: {
        events: [
          { id: 'inc-1', type: 'incident', timestamp: new Date().toISOString(), title: 'CPU élevé', severity: 'warn' },
        ],
      },
    })

    const wrapper = mount(HostTimelineTab, { props: { hostId: 'h1' } })
    await flushPromises()

    expect(wrapper.find('tbody tr').text()).toContain('—')
  })

  it('shows a translated, colored badge for an active incident and a resolved one', async () => {
    getHostTimeline.mockResolvedValue({
      data: {
        events: [
          { id: 'inc-1', type: 'incident', timestamp: new Date().toISOString(), title: 'CPU élevé', severity: 'warn', status: 'active' },
          { id: 'inc-2', type: 'incident', timestamp: new Date(Date.now() - 1000).toISOString(), title: 'RAM élevée', severity: 'warn', status: 'resolved' },
        ],
      },
    })

    const wrapper = mount(HostTimelineTab, { props: { hostId: 'h1' } })
    await flushPromises()

    const rows = wrapper.findAll('tbody tr')
    expect(rows[0].find('.badge.bg-danger-lt').text()).toBe('Actif')
    expect(rows[1].find('.badge.bg-success-lt').text()).toBe('Terminé')
  })

  it('routes a command event status through the shared execution-state helper', async () => {
    getHostTimeline.mockResolvedValue({
      data: {
        events: [
          { id: 'cmd-1', type: 'command', timestamp: new Date().toISOString(), title: 'apt upgrade', status: 'failed', user: 'bob' },
        ],
      },
    })

    const wrapper = mount(HostTimelineTab, { props: { hostId: 'h1' } })
    await flushPromises()

    expect(wrapper.find('.badge.bg-danger-lt').text()).toBe('Échoué')
  })

  it('renders events as table rows', async () => {
    getHostTimeline.mockResolvedValue({
      data: {
        events: [
          { id: 'cmd-1', type: 'command', timestamp: new Date().toISOString(), title: 'docker restart nginx', module: 'docker', status: 'completed', user: 'bob' },
        ],
      },
    })

    const wrapper = mount(HostTimelineTab, { props: { hostId: 'h1' } })
    await flushPromises()

    expect(wrapper.find('table.card-table').exists()).toBe(true)
    expect(wrapper.find('tbody tr').text()).toContain('docker restart nginx')
  })

  it('emits watch-command with the full event (including action/target/output) so it can be interpreted per type', async () => {
    const ev = {
      id: 'cmd-2',
      type: 'command',
      timestamp: new Date().toISOString(),
      title: 'systemd list',
      module: 'systemd',
      action: 'list',
      target: '',
      output: '[{"name":"nginx.service"}]',
      status: 'completed',
      user: 'bob',
    }
    getHostTimeline.mockResolvedValue({ data: { events: [ev] } })

    const wrapper = mount(HostTimelineTab, { props: { hostId: 'h1' } })
    await flushPromises()

    await wrapper.find('button[title="Voir les logs"]').trigger('click')

    expect(wrapper.emitted('watch-command')?.[0]?.[0]).toMatchObject(ev)
  })

  it('surfaces a load failure as an alert', async () => {
    getHostTimeline.mockRejectedValue(new Error('boom'))

    const wrapper = mount(HostTimelineTab, { props: { hostId: 'h1' } })
    await flushPromises()

    expect(wrapper.find('.alert-danger').text()).toBe('boom')
  })

  it('uses the default badge color for an audit event', async () => {
    getHostTimeline.mockResolvedValue({
      data: {
        events: [{ id: 'audit-1', type: 'audit', timestamp: new Date().toISOString(), title: 'user login' }],
      },
    })

    const wrapper = mount(HostTimelineTab, { props: { hostId: 'h1' } })
    await flushPromises()

    expect(wrapper.find('.avatar').classes()).toContain('bg-secondary')
  })

  it('auto-refreshes on the timer while autoRefresh is on, and stops when toggled off', async () => {
    vi.useFakeTimers()
    getHostTimeline.mockResolvedValue({ data: { events: [] } })

    const wrapper = mount(HostTimelineTab, { props: { hostId: 'h1' } })
    await flushPromises()
    expect(getHostTimeline).toHaveBeenCalledTimes(1)

    await vi.advanceTimersByTimeAsync(60_000)
    expect(getHostTimeline).toHaveBeenCalledTimes(2)

    await wrapper.find('[data-test="refresh-bar"] button').trigger('click')
    await vi.advanceTimersByTimeAsync(60_000)
    expect(getHostTimeline).toHaveBeenCalledTimes(2)

    vi.useRealTimers()
  })

  it('exposes filterCommands() to jump straight to the command-type filter', async () => {
    getHostTimeline.mockResolvedValue({ data: { events: [] } })
    const wrapper = mount(HostTimelineTab, { props: { hostId: 'h1' } })
    await flushPromises()

    ;(wrapper.vm as unknown as { filterCommands: () => void }).filterCommands()
    await flushPromises()

    const commandButton = wrapper.findAll('button').find((b) => b.text() === 'Commandes')
    expect(commandButton?.classes()).toContain('btn-primary')
  })

  it('leaves a raw payload out of the phone card, and keeps a sentence', async () => {
    getHostTimeline.mockResolvedValue({
      data: {
        events: [
          { id: 'a', type: 'audit', timestamp: new Date().toISOString(), title: 'x', detail: '{"packages":1}' },
          { id: 'b', type: 'audit', timestamp: new Date(Date.now() - 1000).toISOString(), title: 'y', detail: 'Paquets mis à jour' },
        ],
      },
    })

    const wrapper = mount(HostTimelineTab, { props: { hostId: 'h1' } })
    await flushPromises()

    const details = wrapper.findAll('[data-test="timeline-phone-detail"]')
    expect(details.map((d) => d.text())).toEqual(['Paquets mis à jour'])
  })

  it('says where the timeline stops once it is full', async () => {
    const event = (i: number) => ({ id: `cmd-${i}`, type: 'command', timestamp: new Date(0).toISOString(), title: 'apt update' })
    getHostTimeline.mockResolvedValue({ data: { events: Array.from({ length: 100 }, (_, i) => event(i)) } })

    const wrapper = mount(HostTimelineTab, { props: { hostId: 'h1' } })
    await flushPromises()

    expect(wrapper.get('[data-test="list-note"]').text()).toBe('Les 100 derniers événements')
  })
})
