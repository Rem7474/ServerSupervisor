import { describe, it, expect, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { setLocale } from '../../i18n'
import ExposureSurfacePanel from './ExposureSurfacePanel.vue'
import type { HostExposureSurface } from '../../types/generated'

const surface: HostExposureSurface = {
  listeners: [
    { proto: 'tcp', bind_ip: '0.0.0.0', port: 22, pid: 10, process: 'sshd', scope: 'any' },
    { proto: 'tcp', bind_ip: '127.0.0.1', port: 5432, scope: 'loopback' },
  ],
  truncated: true,
  docker_daemon: { tcp_hosts: ['tcp://0.0.0.0:2375'], tls_verify: false },
  sshd: { password_auth: true, permit_root_login: 'no', x11_forwarding: false, allow_tcp_forwarding: 'yes' },
  collected_at: '2026-01-01T00:00:00Z',
}

beforeEach(() => setLocale('fr'))

describe('ExposureSurfacePanel', () => {
  it('shows the empty state when the agent never reported', () => {
    const w = mount(ExposureSurfacePanel, { props: { surface: { listeners: [], truncated: false } } })
    expect(w.find('[data-test="no-surface"]').exists()).toBe(true)
  })

  it('shows the error instead of the empty state', () => {
    const w = mount(ExposureSurfacePanel, { props: { surface: null, error: 'boom' } })
    expect(w.text()).toContain('boom')
    expect(w.find('[data-test="no-surface"]').exists()).toBe(false)
  })

  it('flags plain-TCP docker, sshd policy and truncation', () => {
    const w = mount(ExposureSurfacePanel, { props: { surface } })
    expect(w.find('[data-test="docker-daemon"]').text()).toContain('TCP sans TLS')
    expect(w.find('[data-test="sshd"]').text()).toContain('PermitRootLogin')
    expect(w.find('[data-test="truncated"]').exists()).toBe(true)
  })

  it('filters to publicly reachable listeners on demand', async () => {
    const w = mount(ExposureSurfacePanel, { props: { surface } })
    expect(w.findAll('[data-test="listener-row"]')).toHaveLength(2)
    await w.find('[data-test="only-public"]').setValue(true)
    const rows = w.findAll('[data-test="listener-row"]')
    expect(rows).toHaveLength(1)
    expect(rows[0].text()).toContain('tcp/22')
  })

  it('reports an undetected docker daemon and sshd', () => {
    const w = mount(ExposureSurfacePanel, {
      props: { surface: { listeners: [], truncated: false, collected_at: '2026-01-01T00:00:00Z' } },
    })
    expect(w.find('[data-test="docker-daemon"]').text()).toContain('Non détecté')
    expect(w.find('[data-test="sshd"]').text()).toContain('Non détecté')
  })

  it('summarises the host firewall, and says when it is unknown', () => {
    const w = mount(ExposureSurfacePanel, { props: { surface: { ...surface, host_firewall: { backend: 'nftables', input_policy: 'drop', input_rules: 2 } } } })
    const card = w.find('[data-test="host-firewall"]').text()
    expect(card).toContain('Entrée bloquée par défaut')
    expect(card).toContain('2 règles en entrée (nftables)')
    const open = mount(ExposureSurfacePanel, { props: { surface: { ...surface, host_firewall: { backend: 'iptables', input_policy: 'accept', input_rules: 1 } } } })
    expect(open.find('[data-test="host-firewall"]').text()).toContain('Entrée acceptée par défaut')
    const unknown = mount(ExposureSurfacePanel, { props: { surface } })
    expect(unknown.find('[data-test="host-firewall"]').text()).toContain('Non lisible')
  })
})
