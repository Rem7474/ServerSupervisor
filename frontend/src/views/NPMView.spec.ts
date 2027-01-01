import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { setLocale } from '../i18n'

vi.mock('vue-router', () => ({
  useRoute: () => ({ path: '/', query: {} }),
  useRouter: () => ({ replace: vi.fn() }),
}))

const { listAllProxyHosts } = vi.hoisted(() => ({ listAllProxyHosts: vi.fn() }))

vi.mock('../api/npm', () => ({
  npmApi: { listAllProxyHosts, setNPMEnabled: vi.fn(), updateProxyHost: vi.fn() },
}))

import NPMView from './NPMView.vue'
import { npmApi } from '../api/npm'
import { signIn } from '../shared/auth/testing'
import { onPhone, openRowMenu } from '../shared/ui/testing'

beforeEach(() => { signIn('admin') })

const mountOpts = {
  global: {
    stubs: { 'router-link': { props: ['to'], template: '<a :href="to"><slot /></a>' } },
  },
}

function host(overrides: Record<string, unknown> = {}) {
  return {
    id: 'h1', connection_name: 'main', domain_names: ['a.example.com'],
    forward_host: '10.0.0.1', forward_port: 8080, npm_enabled: true,
    uptime_monitoring_enabled: true, ssl_monitoring_enabled: true, ssl_enabled: true,
    ...overrides,
  }
}

describe('NPMView', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setLocale('fr')
    listAllProxyHosts.mockResolvedValue({ data: { proxy_hosts: [] } })
  })

  it('renders the translated header and empty state', async () => {
    const wrapper = mount(NPMView, mountOpts)
    await flushPromises()

    expect(wrapper.text()).toContain('Dashboard')
    expect(wrapper.text()).toContain('Nginx Proxy Manager')
    expect(wrapper.text()).toContain('Proxy Hosts NPM')
    expect(wrapper.text()).toContain('Tous les proxy hosts')
    expect(wrapper.text()).toContain('Aucun proxy host trouvé')
    expect(wrapper.text()).toContain('Paramètres → Intégrations')
  })

  it('does not send an account to settings it cannot open', async () => {
    signIn('viewer')
    const wrapper = mount(NPMView, mountOpts)
    await flushPromises()

    expect(wrapper.text()).toContain('Aucun proxy host trouvé')
    expect(wrapper.text()).not.toContain('Configurez une connexion NPM')
    expect(wrapper.find('a[href^="/settings"]').exists()).toBe(false)
  })

  it('renders the translated table headers and expiring-certificate banner', async () => {
    listAllProxyHosts.mockResolvedValue({
      data: { proxy_hosts: [host({ ssl_certificate_id: 'c1', ssl_days_remaining: 5 })] },
    })
    const wrapper = mount(NPMView, mountOpts)
    await flushPromises()

    expect(wrapper.text()).toContain('1 certificat expirant sous 30 jours')
    expect(wrapper.text()).toContain('Connexion')
    expect(wrapper.text()).toContain('Domaine')
    expect(wrapper.text()).toContain('Actif NPM')
    expect(wrapper.text()).toContain('5j')
  })

  it('pluralizes the expiring-certificates banner for 2+ certs', async () => {
    listAllProxyHosts.mockResolvedValue({
      data: {
        proxy_hosts: [
          host({ id: 'h1', ssl_certificate_id: 'c1', ssl_days_remaining: 5 }),
          host({ id: 'h2', ssl_certificate_id: 'c2', ssl_days_remaining: 10 }),
        ],
      },
    })
    const wrapper = mount(NPMView, mountOpts)
    await flushPromises()
    expect(wrapper.text()).toContain('2 certificats expirant sous 30 jours')
  })

  it('translates to English when the locale is switched', async () => {
    setLocale('en')
    const wrapper = mount(NPMView, mountOpts)
    await flushPromises()

    expect(wrapper.text()).toContain('NPM Proxy Hosts')
    expect(wrapper.text()).toContain('All proxy hosts')
    expect(wrapper.text()).toContain('No proxy host found')
  })

  it('filters the table by domain, forward target or connection, and says when nothing matches', async () => {
    listAllProxyHosts.mockResolvedValue({ data: { proxy_hosts: [
      host({ id: 'a', domain_names: ['coder.example.com'], forward_host: '10.0.0.5', forward_port: 8080 }),
      host({ id: 'b', domain_names: ['wiki.example.com'], forward_host: '10.0.0.6', forward_port: 3000, connection_name: 'edge' }),
    ] } })
    const w = mount(NPMView, mountOpts)
    await flushPromises()
    expect(w.findAll('tbody tr')).toHaveLength(2)
    const input = w.find('input[type="text"]')
    await input.setValue('CODER')
    expect(w.findAll('tbody tr')).toHaveLength(1)
    expect(w.text()).toContain('coder.example.com')
    await input.setValue('10.0.0.6:3000')
    expect(w.findAll('tbody tr')).toHaveLength(1)
    expect(w.text()).toContain('wiki.example.com')
    await input.setValue('edge')
    expect(w.findAll('tbody tr')).toHaveLength(1)
    await input.setValue('nothing-here')
    expect(w.findAll('tbody tr')).toHaveLength(0)
    expect(w.text()).toContain('Aucun proxy host ne correspond')
  })

  it('says once on a phone why hosts without a probe are flagged', async () => {
    vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener: vi.fn(), removeEventListener: vi.fn() }))
    listAllProxyHosts.mockResolvedValue({ data: { proxy_hosts: [
      host({ id: 'a', uptime_monitoring_enabled: false }),
      host({ id: 'b', domain_names: ['b.example.com'], uptime_monitoring_enabled: false }),
      host({ id: 'c', domain_names: ['c.example.com'] }),
    ] } })
    const w = mount(NPMView, mountOpts)
    await flushPromises()
    expect(w.findAll('tbody .badge').filter((b) => b.text() === 'Sans sonde')).toHaveLength(2)
    expect(w.text().split('une panne ne serait pas détectée')).toHaveLength(2)
    vi.unstubAllGlobals()
  })

  it('puts the switches of a proxy host in its phone menu, and what they read on the row', async () => {
    onPhone()
    listAllProxyHosts.mockResolvedValue({ data: { proxy_hosts: [
      host({ uptime_monitoring_enabled: false, ssl_certificate_id: 's1', ssl_days_remaining: 12 }),
      host({ id: 'h2', domain_names: ['off.example.com'], npm_enabled: false }),
      host({ id: 'h3', domain_names: ['plain.example.com'], ssl_enabled: false, ssl_monitoring_enabled: false }),
    ] } })
    const w = mount(NPMView, mountOpts)
    await flushPromises()
    expect(w.get('tbody a[href="/monitoring/ssl/s1"]').text()).toBe('SSL 12 j')
    expect(w.text()).toContain('Désactivé dans NPM')

    const menu = await openRowMenu(w, 'a.example.com')
    expect([...menu.keys()]).toEqual(['Surveiller la disponibilité', 'Ne plus surveiller le certificat', 'Désactiver dans NPM'])
    menu.get('Surveiller la disponibilité')!.click()
    await flushPromises()
    expect(npmApi.updateProxyHost).toHaveBeenCalledWith('h1', expect.objectContaining({ uptime_monitoring_enabled: true }))

    const off = [...(await openRowMenu(w, 'off.example.com')).values()]
    expect(off.map((e) => e.disabled)).toEqual([true, true, false])
    off[2]!.click()
    await flushPromises()
    expect(npmApi.setNPMEnabled).toHaveBeenCalledWith('h2', true)

    expect([...(await openRowMenu(w, 'plain.example.com')).values()].map((e) => e.disabled)).toEqual([false, true, false])
    w.unmount()
    vi.unstubAllGlobals()
  })

  it('presents nothing of a switched-off tracking as current', async () => {
    listAllProxyHosts.mockResolvedValue({ data: { proxy_hosts: [
      host({ uptime_monitoring_enabled: false, uptime_probe_id: 'p1', uptime_status: 'down', ssl_monitoring_enabled: false, ssl_certificate_id: 'c1', ssl_days_remaining: 5 }),
    ] } })
    const w = mount(NPMView, mountOpts)
    await flushPromises()

    expect(w.text()).not.toContain('expirant sous 30 jours')
    expect(w.text()).not.toContain('down')
    expect(w.text()).not.toContain('5j')
    expect(w.get('[data-test="uptime-paused"]').text()).toBe('Suivi coupé')
    expect(w.get('[data-test="ssl-paused"]').text()).toBe('Suivi coupé')
  })

  it('shows no badge on a phone for a switched-off tracking', async () => {
    onPhone()
    listAllProxyHosts.mockResolvedValue({ data: { proxy_hosts: [
      host({ uptime_monitoring_enabled: false, uptime_probe_id: 'p1', uptime_status: 'down', ssl_monitoring_enabled: false, ssl_certificate_id: 'c1', ssl_days_remaining: 5 }),
    ] } })
    const w = mount(NPMView, mountOpts)
    await flushPromises()

    expect(w.find('tbody a[href="/monitoring/probes/p1"]').exists()).toBe(false)
    expect(w.find('tbody a[href="/monitoring/ssl/c1"]').exists()).toBe(false)
    w.unmount()
    vi.unstubAllGlobals()
  })

  it('links every domain to its page, monitored or not', async () => {
    listAllProxyHosts.mockResolvedValue({ data: { proxy_hosts: [host({ uptime_monitoring_enabled: false, ssl_monitoring_enabled: false })] } })
    const w = mount(NPMView, mountOpts)
    await flushPromises()
    expect(w.get('tbody a[href="/monitoring/host/h1"]').text()).toBe('a.example.com')
  })

  it('shows no search bar while there is no proxy host at all', async () => {
    const w = mount(NPMView, mountOpts)
    await flushPromises()
    expect(w.find('input[type="text"]').exists()).toBe(false)
  })

  it('links the uptime badge to the uptime probe rather than the SSL certificate', async () => {
    listAllProxyHosts.mockResolvedValue({
      data: { proxy_hosts: [host({ uptime_probe_id: 'p1', uptime_status: 'up', ssl_certificate_id: undefined })] },
    })
    const w = mount(NPMView, mountOpts)
    await flushPromises()
    expect(w.find('a[href="/monitoring/probes/p1"]').exists()).toBe(true)
    expect(w.find('a[href*="/monitoring/ssl/"]').exists()).toBe(false)
  })
})
