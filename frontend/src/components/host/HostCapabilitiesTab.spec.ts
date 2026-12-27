import { describe, it, expect, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { setLocale } from '../../i18n'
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
})
