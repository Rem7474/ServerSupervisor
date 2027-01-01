import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { setLocale } from '../i18n'
import { signIn } from '../shared/auth/testing'
import { useConfirmDialog } from '../composables/useConfirmDialog'

const api = vi.hoisted(() => ({
  getNetworkPolicy: vi.fn(),
  getNetworkPolicyCompliance: vi.fn(),
  getNetworkPolicyNPM: vi.fn(),
  getIPInventory: vi.fn(),
  getHosts: vi.fn(),
  addNetworkZoneMember: vi.fn(),
  removeNetworkZoneMember: vi.fn(),
  createNetworkFlow: vi.fn(),
  approveNetworkFlow: vi.fn(),
  deleteNetworkFlow: vi.fn(),
  ackNetworkPolicyFinding: vi.fn(),
  unackNetworkPolicyFinding: vi.fn(),
  syncNetworkPolicyNPM: vi.fn(),
}))

vi.mock('../api', () => ({
  default: api,
  getApiErrorMessage: (e: unknown, fallback?: string) => (e instanceof Error ? e.message : fallback || String(e)),
}))

import NetworkPolicyView from './NetworkPolicyView.vue'
import { onPhone, openRowMenu } from '../shared/ui/testing'

const mountOpts = { global: { stubs: { 'router-link': { props: ['to'], template: '<a :href="to"><slot /></a>' } } } }

const zone = (key: string, label: string, members: unknown[] = [], extra = {}) =>
  ({ id: `z-${key}`, key, label, description: '', color: '#2fb344', npm_allowed: false, sort: 1, members, ...extra })
const flow = (id: string, over = {}) => ({
  id, src_kind: 'zone', src_ref: 'apps', dst_kind: 'zone', dst_ref: 'admin', proto: 'tcp', ports: '8080',
  reason: 'agents', owner: '', enabled: true, status: 'active', origin: 'manual', created_by: 'a',
  created_at: '', updated_at: '', ...over,
})
const finding = (over = {}) => ({
  code: 'listener_not_in_policy', severity: 'high', subject: 'h1:tcp/5432', host_id: 'h1', host_name: 'wiki',
  zone: 'apps', detail: { proto: 'tcp', port: 5432, process: 'postgres' }, ...over,
})

function seed(opts: { flows?: unknown[]; findings?: unknown[]; configured?: boolean; npm?: unknown } = {}) {
  api.getNetworkPolicy.mockResolvedValue({
    data: { zones: [zone('apps', 'Applications', [{ id: 'm1', kind: 'cidr', ref: '10.0.0.0/24' }], { npm_allowed: true }), zone('admin', 'Administration')], flows: opts.flows ?? [] },
  })
  const findings = opts.findings ?? []
  api.getNetworkPolicyCompliance.mockResolvedValue({
    data: { at: '', findings, open: findings.filter((f) => !(f as { ack?: unknown }).ack).length, configured: opts.configured ?? true },
  })
  api.getNetworkPolicyNPM.mockResolvedValue({ data: { last_sync: opts.npm ?? null } })
  api.getIPInventory.mockResolvedValue({ data: { proxmox_guests: [], npm_hosts: [] } })
}

describe('NetworkPolicyView', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setLocale('fr')
    setActivePinia(createPinia())
    api.getHosts.mockResolvedValue({ data: [{ id: 'h1', name: 'wiki' }] })
    for (const k of ['addNetworkZoneMember', 'removeNetworkZoneMember', 'createNetworkFlow', 'approveNetworkFlow',
      'deleteNetworkFlow', 'ackNetworkPolicyFinding', 'unackNetworkPolicyFinding', 'syncNetworkPolicyNPM'] as const) {
      api[k].mockResolvedValue({ data: {} })
    }
    signIn('admin')
  })

  it('lists zones with their members and the NPM badge', async () => {
    seed()
    const w = mount(NetworkPolicyView, mountOpts)
    await flushPromises()
    expect(w.find('[data-test="zone-apps"]').text()).toContain('10.0.0.0/24')
    expect(w.find('[data-test="zone-apps"]').text()).toContain('NPM autorisé')
    expect(w.find('[data-test="zone-admin"]').text()).toContain('Aucun membre')
  })

  it('adds a member to a zone, then reloads', async () => {
    seed()
    const w = mount(NetworkPolicyView, mountOpts)
    await flushPromises()
    const card = w.find('[data-test="zone-admin"]')
    await card.find('input').setValue('10.0.9.0/24')
    await card.find('form').trigger('submit')
    await flushPromises()
    expect(api.addNetworkZoneMember).toHaveBeenCalledWith('admin', 'cidr', '10.0.9.0/24')
    expect(api.getNetworkPolicy).toHaveBeenCalledTimes(2)
  })

  it('names an address flow endpoint after its agent host or Proxmox guest', async () => {
    api.getHosts.mockResolvedValue({ data: [{ id: 'h1', name: 'wiki', ip_address: '192.168.1.100' }] })
    seed({ flows: [flow('f1', { src_kind: 'ip', src_ref: '192.168.1.100', dst_kind: 'ip', dst_ref: '192.168.1.212', origin: 'npm' }),
      flow('f2', { src_kind: 'ip', src_ref: '192.168.1.100', dst_kind: 'ip', dst_ref: '192.168.1.250' })] })
    api.getIPInventory.mockResolvedValue({ data: { proxmox_guests: [{ guest_id: 'g1', name: 'coder-ct', ip_addresses: ['192.168.1.212'] }], npm_hosts: [] } })
    const w = mount(NetworkPolicyView, mountOpts)
    await flushPromises()
    await w.find('[data-test="tab-flows"]').trigger('click')
    expect(w.find('[data-test="flow-f1"]').text()).toContain('192.168.1.100 · wiki')
    expect(w.find('[data-test="flow-f1"]').text()).toContain('192.168.1.212 · coder-ct')
    // Each name links to its own page and says where it comes from.
    const links = w.find('[data-test="flow-f1"]').findAll('a')
    expect(links.map((l) => l.attributes('href'))).toEqual(['/hosts/h1', '/proxmox/guests/g1'])
    expect(links.map((l) => l.attributes('title'))).toEqual(['Hôte ServerSupervisor', 'Invité Proxmox'])
    expect(w.find('[data-test="flow-f2"]').findAll('a')).toHaveLength(1) // only its source is known
    // An address nobody owns stays bare.
    expect(w.find('[data-test="flow-f2"]').text()).toContain('192.168.1.250')
    expect(w.find('[data-test="flow-f2"]').text()).not.toContain('192.168.1.250 ·')
  })

  it('keeps bare addresses when the IP inventory cannot be read', async () => {
    seed({ flows: [flow('f1', { dst_kind: 'ip', dst_ref: '192.168.1.212' })] })
    api.getIPInventory.mockRejectedValue(new Error('down'))
    const w = mount(NetworkPolicyView, mountOpts)
    await flushPromises()
    await w.find('[data-test="tab-flows"]').trigger('click')
    expect(w.find('[data-test="flow-f1"]').text()).toContain('192.168.1.212')
    expect(w.find('[data-test="flow-f1"]').text()).not.toContain('·')
  })

  it('hides every write control from a non-admin', async () => {
    signIn('viewer')
    seed({ flows: [flow('f1', { status: 'pending' })] })
    const w = mount(NetworkPolicyView, mountOpts)
    await flushPromises()
    expect(w.find('[data-test="zone-apps"] form').exists()).toBe(false)
    await w.find('[data-test="tab-flows"]').trigger('click')
    expect(w.find('[data-test="sync-npm"]').exists()).toBe(false)
    expect(w.find('[data-test="flow-f1"]').text()).not.toContain('Approuver')
  })

  it('shows a pending banner, approves a flow, and deletes one after confirmation', async () => {
    seed({ flows: [flow('f1', { status: 'pending', origin: 'npm' }), flow('f2')] })
    const w = mount(NetworkPolicyView, mountOpts)
    await flushPromises()
    expect(w.find('[data-test="pending-banner"]').text()).toContain('1 flux en attente')
    await w.find('[data-test="pending-banner"] button').trigger('click')
    const row = w.find('[data-test="flow-f1"]')
    expect(row.text()).toContain('Applications')
    expect(row.text()).toContain('tcp/8080')
    await row.find('button.btn-primary').trigger('click')
    await flushPromises()
    expect(api.approveNetworkFlow).toHaveBeenCalledWith('f1')

    const dialog = useConfirmDialog()
    await w.find('[data-test="flow-f2"] button[aria-label]').trigger('click')
    expect(api.deleteNetworkFlow).not.toHaveBeenCalled()
    dialog.onConfirm()
    await flushPromises()
    expect(api.deleteNetworkFlow).toHaveBeenCalledWith('f2')
  })

  it('does not delete a flow when the confirmation is cancelled', async () => {
    seed({ flows: [flow('f2')] })
    const w = mount(NetworkPolicyView, mountOpts)
    await flushPromises()
    await w.find('[data-test="tab-flows"]').trigger('click')
    await w.find('[data-test="flow-f2"] button[aria-label]').trigger('click')
    useConfirmDialog().onCancel()
    await flushPromises()
    expect(api.deleteNetworkFlow).not.toHaveBeenCalled()
  })

  it('creates a flow with a mandatory reason and syncs NPM', async () => {
    seed({ npm: { at: '2026-12-14T10:00:00Z', created: 2, updated: 0, removed: 1, pending: 1, unresolved: ['x.example.org'] } })
    const w = mount(NetworkPolicyView, mountOpts)
    await flushPromises()
    await w.find('[data-test="tab-flows"]').trigger('click')
    expect(w.find('[data-test="npm-status"]').text()).toContain('x.example.org')
    await w.find('[data-test="sync-npm"]').trigger('click')
    await flushPromises()
    expect(api.syncNetworkPolicyNPM).toHaveBeenCalled()

    await w.findAll('button').find((b) => b.text().includes('Nouveau flux'))!.trigger('click')
    const form = w.find('[data-test="flow-form"]')
    expect(form.find('button[type="submit"]').attributes('disabled')).toBeDefined()
    await form.find('input[placeholder="80,443,8000:8100"]').setValue('8080')
    await form.find('input[required]').setValue('agents vers SS')
    await form.trigger('submit')
    await flushPromises()
    expect(api.createNetworkFlow).toHaveBeenCalledWith(expect.objectContaining({
      src_ref: 'apps', dst_ref: 'admin', proto: 'tcp', ports: '8080', reason: 'agents vers SS',
    }))
  })

  it('shows an explanation, not findings, while no zone has a member', async () => {
    seed({ configured: false })
    const w = mount(NetworkPolicyView, mountOpts)
    await flushPromises()
    await w.find('[data-test="tab-compliance"]').trigger('click')
    expect(w.text()).toContain('Politique non définie')
  })

  it('lists findings, requires a reason to accept one, and can withdraw it', async () => {
    seed({ findings: [finding(), finding({ code: 'host_without_zone', severity: 'low', subject: 'h2', host_name: 'stray', zone: undefined, detail: { address: '192.168.77.9' }, ack: { acked_by: 'bob', reason: 'invité' } })] })
    const w = mount(NetworkPolicyView, mountOpts)
    await flushPromises()
    expect(w.find('[data-test="tab-compliance"]').text()).toContain('1')
    await w.find('[data-test="tab-compliance"]').trigger('click')
    expect(w.find('[data-test="finding-h1:tcp/5432"]').text()).toContain('tcp/5432 ouvert (postgres)')
    expect(w.find('[data-test="finding-h2"]').text()).toContain('Accepté par bob : invité')

    await w.find('[data-test="finding-h1:tcp/5432"] button').trigger('click')
    const submit = w.find('form button[type="submit"]')
    expect(submit.attributes('disabled')).toBeDefined()
    await w.find('form input').setValue('port de la base, voulu')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(api.ackNetworkPolicyFinding).toHaveBeenCalledWith('listener_not_in_policy', 'h1:tcp/5432', 'port de la base, voulu')

    await w.find('[data-test="finding-h2"] button').trigger('click')
    await flushPromises()
    expect(api.unackNetworkPolicyFinding).toHaveBeenCalledWith('host_without_zone', 'h2')
  })

  it('describes the enforcement findings with the guest and the denied flow', async () => {
    seed({ findings: [
      finding({ code: 'zone_member_unfiltered', severity: 'medium', subject: 'h3', host_name: 'wiki', detail: { guest: 'pve/100' } }),
      finding({ code: 'flow_declared_not_enforced', severity: 'medium', subject: 'f1:h3:tcp/8080', host_name: 'wiki', detail: { src: '192.168.1.200', proto: 'tcp', port: 8080 } }),
    ] })
    const w = mount(NetworkPolicyView, mountOpts)
    await flushPromises()
    await w.find('[data-test="tab-compliance"]').trigger('click')
    expect(w.find('[data-test="finding-h3"]').text()).toContain('pve/100')
    expect(w.find('[data-test="finding-f1:h3:tcp/8080"]').text()).toContain('192.168.1.200')
    expect(w.find('[data-test="finding-f1:h3:tcp/8080"]').text()).toContain('tcp/8080')
  })

  it('shows the error when loading fails', async () => {
    api.getNetworkPolicy.mockRejectedValue(new Error('boom'))
    api.getNetworkPolicyCompliance.mockResolvedValue({ data: {} })
    api.getNetworkPolicyNPM.mockResolvedValue({ data: {} })
    const w = mount(NetworkPolicyView, mountOpts)
    await flushPromises()
    expect(w.find('[role="alert"]').text()).toContain('boom')
  })
})

describe('NetworkPolicyView — phone', () => {
  afterEach(() => { vi.unstubAllGlobals() })

  it('approves from the row and deletes from the menu, both ends of the flow named', async () => {
    vi.clearAllMocks()
    setLocale('fr')
    setActivePinia(createPinia())
    signIn('admin')
    onPhone()
    api.getHosts.mockResolvedValue({ data: [] })
    api.approveNetworkFlow.mockResolvedValue({ data: {} })
    api.deleteNetworkFlow.mockResolvedValue({ data: {} })
    seed({ flows: [flow('f1', { status: 'pending', origin: 'npm' })] })
    const w = mount(NetworkPolicyView, mountOpts)
    await flushPromises()
    await w.find('[data-test="tab-flows"]').trigger('click')
    const row = w.get('[data-test="flow-f1"]')
    expect(row.text()).toMatch(/Applications\s*→\s*Administration/)
    await row.findAll('button').find((b) => b.text() === 'Approuver')!.trigger('click')
    await flushPromises()
    expect(api.approveNetworkFlow).toHaveBeenCalledWith('f1')

    const menu = await openRowMenu(w, 'Applications → Administration')
    expect(menu.has('Approuver')).toBe(false)
    ;[...menu.values()][0]!.click()
    await flushPromises()
    expect(api.deleteNetworkFlow).not.toHaveBeenCalled()
    useConfirmDialog().onConfirm()
    await flushPromises()
    expect(api.deleteNetworkFlow).toHaveBeenCalledWith('f1')
    w.unmount()
  })
})
