import { describe, it, expect, beforeEach, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: vi.fn() }),
}))

const {
  getIPInventory,
  getAllContainers,
  getProxmoxNodes,
  getUptimeProbes,
  getSSLCertificates,
  getAllScheduledTasks,
  getRunbooks,
  getReleaseTrackers,
  getGitWebhooks,
  getNotifications,
} = vi.hoisted(() => ({
  getIPInventory: vi.fn().mockResolvedValue({ data: { proxmox_guests: [], npm_hosts: [] } }),
  getAllContainers: vi.fn().mockResolvedValue({ data: { containers: [] } }),
  getProxmoxNodes: vi.fn().mockResolvedValue({ data: [] }),
  getUptimeProbes: vi.fn().mockResolvedValue({ data: { probes: [] } }),
  getSSLCertificates: vi.fn().mockResolvedValue({ data: { certificates: [] } }),
  getAllScheduledTasks: vi.fn().mockResolvedValue({ data: [] }),
  getRunbooks: vi.fn().mockResolvedValue({ data: [] }),
  getReleaseTrackers: vi.fn().mockResolvedValue({ data: { trackers: [] } }),
  getGitWebhooks: vi.fn().mockResolvedValue({ data: { webhooks: [] } }),
  getNotifications: vi.fn().mockResolvedValue({ data: { notifications: [] } }),
}))

vi.mock('../shared/data/features', () => ({
  useFeatures: () => ({ has: () => true }),
}))

// Two modules whose results come at different times.
vi.mock('../app/registry', async (original) => ({
  ...await original<typeof import('../app/registry')>(),
  moduleSearches: ['ups', 'inventory'].map((id, i) => ({
    id,
    label: `${id}.title`,
    items: async () => {
      await new Promise((resolve) => { setTimeout(resolve, i) })
      return [{ key: '1', label: `shared-${id}`, to: `/${id}` }]
    },
  })),
}))

vi.mock('../api', () => ({
  default: {
    getIPInventory,
    getAllContainers,
    getProxmoxNodes,
    getUptimeProbes,
    getSSLCertificates,
    getAllScheduledTasks,
    getRunbooks,
    getReleaseTrackers,
    getGitWebhooks,
    getNotifications,
  },
}))

import { useHostsStore } from '../stores/hosts'
import { useAlertRulesStore } from '../stores/alertRules'
import { useCommandPalette, resetCommandPaletteCacheForTests } from './useCommandPalette'
import type { PaletteResult } from './useCommandPalette'
import { setLocale } from '../i18n'
import { signIn } from '../shared/auth/testing'

function mountPalette(role: 'admin' | 'viewer') {
  setActivePinia(createPinia())
  signIn(role)

  let api!: ReturnType<typeof useCommandPalette>
  mount({
    setup() {
      api = useCommandPalette()
      return () => null
    },
  })
  return api
}

beforeEach(() => {
  setLocale('fr')
})

describe('useCommandPalette — nav results', () => {
  it('translates nav labels through the active locale', () => {
    const { query, results } = mountPalette('admin')
    query.value = ''
    const dashboard = results.value.find((r: PaletteResult) => r.to === '/')
    expect(dashboard?.label).toBe('Dashboard')
    expect(dashboard?.sublabel).toBe('Centre de contrôle')

    setLocale('en')
    const dashboardEn = results.value.find((r: PaletteResult) => r.to === '/')
    expect(dashboardEn?.sublabel).toBe('Control center')
  })

  it('excludes admin-only nav sections for a non-admin user', () => {
    const { query, results } = mountPalette('viewer')
    query.value = ''
    expect(results.value.some((r: PaletteResult) => r.to === '/settings')).toBe(false)
  })

  it('filters results by the current query, matching either the item or its section', () => {
    const { query, results } = mountPalette('admin')
    query.value = 'docker'
    expect(results.value.some((r: PaletteResult) => r.to === '/docker')).toBe(true)
    expect(results.value.some((r: PaletteResult) => r.to === '/')).toBe(false)
  })

  it('uses a stable, non-French group key for nav results', () => {
    const { query, results } = mountPalette('admin')
    query.value = ''
    const dashboard = results.value.find((r: PaletteResult) => r.to === '/')
    expect(dashboard?.group).toBe('navigation')
  })
})

describe('useCommandPalette — guest results', () => {
  // proxmoxGuestIPs/ipInventoryLoaded are module-level singletons in
  // useCommandPalette.ts (shared across every useCommandPalette() call —
  // see the file's own comment on why), so a second test in this file
  // calling open() would hit ensureIPInventoryLoaded's already-loaded guard
  // and never see a re-mocked getIPInventory response. Every guest/NPM
  // fixture this describe block needs is therefore seeded from the one
  // fetch below and asserted in a single test.
  it('finds a Proxmox guest by name/VMID/IP/associated domain, deep-links to its page, and enriches the sublabel', async () => {
    getIPInventory.mockResolvedValue({
      data: {
        proxmox_guests: [
          { guest_id: 'g1', name: 'web-01', node: 'pve1', guest_type: 'lxc', vmid: 101, status: 'running', ip_addresses: ['10.0.0.5'] },
          { guest_id: 'g2', name: 'db-01', node: 'pve2', guest_type: 'vm', vmid: 202, status: 'stopped', ip_addresses: [], host_id: 'h1', host_name: 'srv-db' },
        ],
        npm_hosts: [
          { proxy_host_id: 1, domain_names: ['app.example.com'], forward_host: '10.0.0.5', forward_port: 443, matched_type: 'proxmox_guest', matched_id: 'g1' },
        ],
      },
    })
    const { query, results, open } = mountPalette('admin')
    open()
    await flushPromises()

    for (const q of ['web-01', '101', '10.0.0.5', 'app.example.com']) {
      query.value = q
      const guest = results.value.find((r: PaletteResult) => r.key === 'guest:g1')
      expect(guest, `query "${q}" should match the guest`).toBeDefined()
      expect(guest?.group).toBe('guests')
      expect(guest?.label).toBe('web-01')
      expect(guest?.sublabel).toBe('pve1 · En cours · app.example.com')
      expect(guest?.to).toBe('/proxmox/guests/g1')
    }

    query.value = 'db-01'
    const linkedGuest = results.value.find((r: PaletteResult) => r.key === 'guest:g2')
    expect(linkedGuest?.sublabel).toContain('→ srv-db')
  })
})

describe('useCommandPalette — module results', () => {
  it('keeps the results of every module, whatever the order they load in', async () => {
    const palette = mountPalette('admin')
    palette.open()
    palette.query.value = 'shared-'
    await vi.waitFor(() => {
      expect(palette.results.value.map((r) => r.label)).toEqual(['shared-ups', 'shared-inventory'])
    })
  })
})

describe('useCommandPalette — alert results', () => {
  it('translates the disabled-rule sublabel through the active locale', () => {
    const { query, results } = mountPalette('admin')
    const alertRulesStore = useAlertRulesStore()
    alertRulesStore.rules = [
      { id: '1', name: 'CPU haut', metric: 'cpu_percent', enabled: false } as never,
    ]
    query.value = 'cpu'
    const rule = results.value.find((r: PaletteResult) => r.key === 'alert-rule:1')
    expect(rule?.group).toBe('alerts')
    expect(rule?.sublabel).toBe('Désactivée')

    setLocale('en')
    const ruleEn = results.value.find((r: PaletteResult) => r.key === 'alert-rule:1')
    expect(ruleEn?.sublabel).toBe('Disabled')
  })
})

describe('useCommandPalette — Block 1 extended entities', () => {
  it('says a switched-off probe or certificate is off instead of giving its last readings', async () => {
    resetCommandPaletteCacheForTests()
    setLocale('fr')
    getUptimeProbes.mockResolvedValue({
      data: { probes: [{ id: 'p1', name: 'Boutique', target: 'shop.example.com', last_status: 'down', enabled: false }] },
    })
    getSSLCertificates.mockResolvedValue({
      data: { certificates: [{ id: 'c1', name: 'Boutique', host: 'shop.example.com', port: 443, days_remaining: 4, enabled: false }] },
    })
    const { query, results, open } = mountPalette('admin')
    open()
    await flushPromises()

    query.value = 'boutique'
    expect(results.value.find((r: PaletteResult) => r.key === 'probe:p1')?.sublabel).toBe('shop.example.com · Suivi coupé')
    expect(results.value.find((r: PaletteResult) => r.key === 'ssl:c1')?.sublabel).toBe('shop.example.com · SSL Suivi coupé')

    query.value = 'expired'
    expect(results.value.find((r: PaletteResult) => r.key === 'ssl:c1')).toBeUndefined()
    query.value = 'down'
    expect(results.value.find((r: PaletteResult) => r.key === 'probe:p1')).toBeUndefined()
  })

  it('searches Proxmox nodes, uptime probes, SSL certs, runbooks, tasks, trackers, webhooks, active incidents, and host tags', async () => {
    resetCommandPaletteCacheForTests()
    getProxmoxNodes.mockResolvedValue({
      data: [{ id: 'n1', node_name: 'pve-node-01', cluster_name: 'demo-cluster', ip_address: '10.0.20.1', status: 'online' }],
    })
    getUptimeProbes.mockResolvedValue({
      data: { probes: [{ id: 'p1', name: 'API interne', target: '10.0.10.21:8000', last_status: 'down', enabled: true }, { id: 'p2', name: 'shop.example.com', target: 'https://shop.example.com', last_status: 'up', enabled: true, npm_proxy_host_id: 'n9', npm_proxy_host_domain: 'shop.example.com', npm_domain: 'shop.example.com', npm_proxy_host_domains: ['shop.example.com', 'www.shop.test'] }, { id: 'p3', name: 'www.shop.test', target: 'https://www.shop.test', last_status: 'down', enabled: true, npm_proxy_host_id: 'n9', npm_proxy_host_domain: 'shop.example.com', npm_domain: 'www.shop.test', npm_proxy_host_domains: ['shop.example.com', 'www.shop.test'] }] },
    })
    getSSLCertificates.mockResolvedValue({
      data: { certificates: [{ id: 'c1', name: 'Certificat API', host: 'api.example.com', port: 443, days_remaining: 4, enabled: true }, { id: 'c2', name: 'shop.example.com', host: 'shop.example.com', port: 443, days_remaining: 60, enabled: false, npm_proxy_host_id: 'n9', npm_proxy_host_domain: 'shop.example.com', npm_domain: 'shop.example.com', npm_proxy_host_domains: ['shop.example.com', 'www.shop.test'] }] },
    })
    getRunbooks.mockResolvedValue({
      data: [{ id: 'rb1', name: 'Redémarrage pile web', description: 'Redémarre nginx' }],
    })
    getAllScheduledTasks.mockResolvedValue({
      data: [{ id: 't1', name: 'Backup nocturne', host_name: 'db-01', module: 'restic', action: 'backup' }],
    })
    getReleaseTrackers.mockResolvedValue({
      data: { trackers: [{ id: 'rt1', name: 'Postgres Tracker', docker_image: 'postgres:16', last_release_tag: '16.4' }] },
    })
    getGitWebhooks.mockResolvedValue({
      data: { webhooks: [{ id: 'wh1', name: 'Deploy Frontend', provider: 'github', repo_filter: 'acme/web', host_name: 'web-01' }] },
    })
    getNotifications.mockResolvedValue({
      data: { notifications: [{ id: 'inc1', type: 'alert_incident', rule_name: 'CPU élevé', host_name: 'app-02', severity: 'crit', resolved_at: null }] },
    })

    const { query, results, open } = mountPalette('admin')
    const hostsStore = useHostsStore()
    hostsStore.hosts = [
      { id: 'h1', name: 'app-02', tags: ['production', 'app'] } as never,
      { id: 'h2', name: 'db-01', tags: ['production'] } as never,
    ]
    open()
    await flushPromises()

    // Active incident surfaces even on empty query
    expect(results.value.find((r: PaletteResult) => r.key === 'incident:inc1')?.to).toBe('/alerts?tab=warroom')

    // Proxmox node
    query.value = 'pve-node-01'
    expect(results.value.find((r: PaletteResult) => r.key === 'node:n1')?.to).toBe('/proxmox/nodes/n1')

    // Uptime probe & SSL cert
    query.value = 'api'
    expect(results.value.find((r: PaletteResult) => r.key === 'probe:p1')?.to).toBe('/monitoring/probes/p1')
    expect(results.value.find((r: PaletteResult) => r.key === 'ssl:c1')?.to).toBe('/monitoring/ssl/c1')

    // The probe and the certificate of a domain are one result, leading to its page
    query.value = 'shop.example.com'
    const shop = results.value.filter((r: PaletteResult) => r.group === 'probes')
    expect(shop.map((r) => [r.label, r.sublabel, r.to])).toEqual([
      ['shop.example.com', 'UP · SSL Suivi coupé', '/monitoring/host/n9?domain=shop.example.com'],
    ])
    // The other domain of the proxy host is a result of its own
    query.value = 'shop.test'
    expect(results.value.filter((r: PaletteResult) => r.group === 'probes').map((r) => [r.label, r.sublabel, r.to])).toEqual([
      ['www.shop.test', 'DOWN', '/monitoring/host/n9?domain=www.shop.test'],
    ])

    // Runbook & Scheduled task
    query.value = 'redémarrage'
    expect(results.value.find((r: PaletteResult) => r.key === 'runbook:rb1')?.to).toBe('/runbooks')
    query.value = 'restic'
    expect(results.value.find((r: PaletteResult) => r.key === 'task:t1')?.to).toBe('/scheduled-tasks')

    // Release tracker & Git webhook
    query.value = 'postgres'
    expect(results.value.find((r: PaletteResult) => r.key === 'tracker:rt1')?.to).toBe('/release-trackers/rt1')
    query.value = 'acme/web'
    expect(results.value.find((r: PaletteResult) => r.key === 'webhook:wh1')?.to).toBe('/git-webhooks/wh1')

    // Host tag (with or without # prefix)
    query.value = '#prod'
    const tagRes = results.value.find((r: PaletteResult) => r.key === 'tag:production')
    expect(tagRes?.to).toBe('/?tag=production')
    expect(tagRes?.sublabel).toBe('2 hôtes')
  })
})
