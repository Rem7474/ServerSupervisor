import { describe, it, expect, beforeEach, vi } from 'vitest'
import { mount, flushPromises, RouterLinkStub } from '@vue/test-utils'
import { setLocale } from '../../i18n'
import { signIn } from '../../shared/auth/testing'
import HostCapabilitiesTab from './HostCapabilitiesTab.vue'

beforeEach(() => {
  setLocale('fr')
})

describe('HostCapabilitiesTab', () => {
  it('displays enabled, disabled, degraded, and unavailable capabilities and emits navigation/update events', async () => {
    const wrapper = mount(HostCapabilitiesTab, {
      props: {
        collectors: {
          docker: true,
          apt: true,
          smart: false,
          cpu_temp: true,
          web_logs: false,
          systemd: true,
          journal: true,
          restic: false,
          network_flows: false,
          exposure: false,
          network_discovery: false,
          network_scan: false,
        },
        diagnostics: [
          { collector: 'docker', severity: 'warning', message: 'Socket Docker lent' },
        ],
        agentVersion: '10.5.0',
        latestAgentVersion: '12.3.0',
        isUpToDate: false,
        canUpdateAgent: true,
      },
    })

    expect(wrapper.find('[data-test="capability-status-apt"]').text()).toBe('Activé')
    expect(wrapper.find('[data-test="capability-status-docker"]').text()).toBe('Dégradé')
    expect(wrapper.find('[data-test="capability-docker"]').text()).toContain('Socket Docker lent')
    expect(wrapper.find('[data-test="capability-status-restic"]').text()).toBe('Désactivé')
    expect(wrapper.find('[data-test="capability-restic"]').text()).toContain('collect_restic: true')
    expect(wrapper.find('[data-test="capability-status-exposure"]').text()).toBe('Non disponible')
    expect(wrapper.find('[data-test="capability-exposure"]').text()).toContain('12.3.0')

    await wrapper.find('[data-test="capability-open-docker"]').trigger('click')
    expect(wrapper.emitted('go-tab')?.[0]).toEqual(['docker'])

    await wrapper.find('[data-test="capabilities-update-agent"]').trigger('click')
    expect(wrapper.emitted('update-agent')).toHaveLength(1)
  })

  it('lists the modules, telling how to use one that is not, and always lets its tab be opened', async () => {
    const module = { category: 'modules' as const, configKey: '', diagnostics: [] }
    const wrapper = mount(HostCapabilitiesTab, {
      props: {
        modules: [
          { ...module, key: 'ups', labelKey: 'ups.hostTab', descriptionKey: 'ups.capabilityDesc', hintKey: 'ups.hostNoneHint', tabTarget: 'ups', status: 'disabled' },
        ],
      },
    })
    const row = wrapper.find('[data-test="capability-ups"]')
    expect(row.text()).toContain("L'association se fait depuis la page de l'onduleur.")
    expect(row.text()).not.toContain('Intégré')
    await wrapper.find('[data-test="capability-open-ups"]').trigger('click')
    expect(wrapper.emitted('go-tab')?.[0]).toEqual(['ups'])
  })

  it('shows an information in muted text without degrading the capability', () => {
    const wrapper = mount(HostCapabilitiesTab, {
      props: {
        collectors: { network_flows: true },
        diagnostics: [{ collector: 'network_flows', severity: 'info', message: 'Compteurs absents' }],
      },
    })

    expect(wrapper.find('[data-test="capability-status-network_flows"]').text()).toBe('Activé')
    expect(wrapper.find('[data-test="capability-network_flows"]').text()).toContain('Compteurs absents')
    expect(wrapper.find('[data-test="capability-network_flows"] .text-warning').exists()).toBe(false)
  })

  it('gives the line to copy for each option that is off, and how to apply it', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('navigator', { ...navigator, clipboard: { writeText } })
    const wrapper = mount(HostCapabilitiesTab, {
      props: { collectors: { smart: false, custom_tasks: false, apt: true } },
    })

    expect(wrapper.find('[data-test="capabilities-how-to"]').text()).toContain('/etc/serversupervisor/agent.yaml')
    await wrapper.find('[data-test="capability-copy-smart"]').trigger('click')
    expect(writeText).toHaveBeenLastCalledWith('collect_smart: true')
    await flushPromises()
    expect(wrapper.find('[data-test="capability-copy-smart"]').attributes('aria-label')).toBe('Copié')

    await wrapper.find('[data-test="capabilities-copy-restart"]').trigger('click')
    expect(writeText).toHaveBeenLastCalledWith('systemctl restart serversupervisor-agent')

    // Declared in its own file: no agent.yaml line to copy.
    const tasks = wrapper.find('[data-test="capability-custom_tasks"]')
    expect(tasks.text()).toContain('tasks.yaml')
    expect(tasks.find('[data-test="capability-copy-custom_tasks"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="capability-copy-apt"]').exists()).toBe(false)
    vi.unstubAllGlobals()
  })

  it('does not claim a copy the browser refused', async () => {
    vi.stubGlobal('navigator', { ...navigator, clipboard: { writeText: vi.fn().mockRejectedValue(new Error('denied')) } })
    const wrapper = mount(HostCapabilitiesTab, { props: { collectors: { smart: false } } })

    const button = wrapper.find('[data-test="capability-copy-smart"]')
    await button.trigger('click')
    await flushPromises()

    expect(button.attributes('aria-label')).toBe('Copier')
    vi.unstubAllGlobals()
  })

  it.each([
    ['admin', true],
    ['viewer', false],
  ] as const)('links web logs and CrowdSec to their screens on this host (%s)', (role, linked) => {
    signIn(role)
    const wrapper = mount(HostCapabilitiesTab, {
      props: { hostId: 'h1', collectors: { web_logs: true, crowdsec: true } },
      global: { stubs: { RouterLink: RouterLinkStub } },
    })

    const links = wrapper.findAllComponents(RouterLinkStub)
    expect(links.map((l) => l.props('to'))).toEqual(linked
      ? [{ path: '/traffic', query: { host_id: 'h1' } }, { path: '/security/threats', query: { host_id: 'h1' } }]
      : [])
  })
})
