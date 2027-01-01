import { describe, it, expect, beforeEach, vi, afterEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { setLocale } from '../../i18n'
import ExposureFindingsTable from './ExposureFindingsTable.vue'
import type { ExposureFinding } from '../../types/generated'
import { onPhone, openRowMenu } from '../../shared/ui/testing'

const finding = (over: Partial<ExposureFinding> = {}): ExposureFinding => ({
  id: 7, host_id: 'h1', host_name: 'srv', rule_key: 'sensitive_port_exposed', subject: 'tcp/5432',
  severity: 'high', evidence: { proto: 'tcp', port: 5432, bind_ip: '0.0.0.0' },
  first_seen: '2026-01-01T00:00:00Z', last_seen: '2026-01-02T00:00:00Z', ...over,
})

const mountTable = (props: { findings: ExposureFinding[]; showHost?: boolean; canAck?: boolean; busy?: boolean; resetKey?: string }) =>
  mount(ExposureFindingsTable, { props, global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } } })

beforeEach(() => setLocale('fr'))

describe('ExposureFindingsTable', () => {
  it('shows the empty state without findings', () => {
    const w = mountTable({ findings: [] })
    expect(w.find('[data-test="no-findings"]').exists()).toBe(true)
  })

  it('renders the rule title, evidence and the host column only when asked', () => {
    const w = mountTable({ findings: [finding()], showHost: true })
    expect(w.text()).toContain('Port sensible exposé')
    expect(w.text()).toContain('tcp/5432')
    expect(w.text()).toContain('srv')
    expect(mountTable({ findings: [finding()] }).text()).not.toContain('srv')
  })

  it('does not offer acknowledgement when the user cannot manage', () => {
    const w = mountTable({ findings: [finding()], canAck: false })
    expect(w.find('[data-test="ack-open"]').exists()).toBe(false)
  })

  it('requires a non-blank reason before emitting ack', async () => {
    const w = mountTable({ findings: [finding()], canAck: true })
    await w.find('[data-test="ack-open"]').trigger('click')
    const confirm = w.find('[data-test="ack-confirm"]')
    expect(confirm.attributes('disabled')).toBeDefined()
    await w.find('[data-test="ack-reason"]').setValue('  bastion interne ')
    expect(w.find('[data-test="ack-confirm"]').attributes('disabled')).toBeUndefined()
    await w.find(`[data-test="ack-form-7"] form`).trigger('submit')
    expect(w.emitted('ack')?.[0]).toEqual([7, 'bastion interne'])
    expect(w.find('[data-test="ack-form-7"]').exists()).toBe(false)
  })

  it('shows who acknowledged and offers re-arming, not acknowledging', async () => {
    const w = mountTable({
      findings: [finding({ acknowledged_at: '2026-01-03T00:00:00Z', acknowledged_by: 'alice', ack_reason: 'ok' })],
      canAck: true,
    })
    expect(w.find('[data-test="ack-info"]').text()).toContain('alice')
    expect(w.find('[data-test="ack-open"]').exists()).toBe(false)
    await w.find('[data-test="unack"]').trigger('click')
    expect(w.emitted('unack')?.[0]).toEqual([7])
  })

  it('offers no action on a resolved finding', () => {
    const w = mountTable({ findings: [finding({ resolved_at: '2026-01-04T00:00:00Z' })], canAck: true })
    expect(w.find('[data-test="ack-open"]').exists()).toBe(false)
    expect(w.text()).toContain('Résolu')
  })

  it('falls back to the raw key for an unknown rule', () => {
    expect(mountTable({ findings: [finding({ rule_key: 'future_rule' })] }).text()).toContain('future_rule')
  })

  it('shows what the Proxmox firewall does to the listener, only when known', () => {
    const denied = mountTable({ findings: [finding({ evidence: { proto: 'tcp', port: 5432, pve_firewall: 'denied' } })] })
    expect(denied.find('[data-test="pve-firewall"]').text()).toContain('Filtré')
    const allowed = mountTable({ findings: [finding({ evidence: { proto: 'tcp', port: 22, pve_firewall: 'allowed' } })] })
    expect(allowed.find('[data-test="pve-firewall"]').text()).toContain('Autorisé')
    for (const v of ['unknown', 'unfiltered']) {
      const w = mountTable({ findings: [finding({ evidence: { pve_firewall: v } })] })
      expect(w.find('[data-test="pve-firewall"]').exists()).toBe(false)
    }
  })

  it('links a new_listener finding to the host logs around its first appearance', () => {
    const RouterLinkProbe = { props: ['to'], template: '<a :data-to="JSON.stringify(to)"><slot /></a>' }
    const w = mount(ExposureFindingsTable, {
      props: { findings: [finding({ rule_key: 'new_listener', first_seen: '2026-01-01T12:00:00Z' })] },
      global: { stubs: { RouterLink: RouterLinkProbe } },
    })
    const to = JSON.parse(w.get('[data-test="finding-logs"]').attributes('data-to') ?? '{}')
    expect(to.path).toBe('/logs')
    expect(to.query.host_id).toBe('h1')
    expect(to.query.start).toBe('2026-01-01T11:50:00.000Z')
    expect(to.query.end).toBe('2026-01-01T12:10:00.000Z')
  })

  it('offers no logs link on other findings', () => {
    expect(mountTable({ findings: [finding()] }).find('[data-test="finding-logs"]').exists()).toBe(false)
  })
})

describe('ExposureFindingsTable — phone', () => {
  beforeEach(onPhone)
  afterEach(() => { vi.unstubAllGlobals() })

  it('acknowledges from the menu, with the same mandatory reason', async () => {
    const w = mountTable({ findings: [finding()], canAck: true })
    const menu = await openRowMenu(w, 'Port sensible exposé tcp/5432')
    expect([...menu.keys()]).toEqual(['Acquitter'])
    menu.get('Acquitter')!.click()
    await w.vm.$nextTick()
    expect(w.get('[data-test="ack-confirm"]').attributes('disabled')).toBeDefined()
    w.unmount()
  })

  it('re-arms an acknowledged finding, and offers nothing without the right', async () => {
    const acknowledged = finding({ acknowledged_at: '2026-01-03T00:00:00Z', acknowledged_by: 'alice', ack_reason: 'ok' })
    const w = mountTable({ findings: [acknowledged], canAck: true })
    const menu = await openRowMenu(w, 'Port sensible exposé tcp/5432')
    menu.get('Réarmer')!.click()
    expect(w.emitted('unack')?.[0]).toEqual([7])
    w.unmount()
    expect(mountTable({ findings: [acknowledged] }).find('[data-test="row-actions"]').exists()).toBe(false)
  })

  it('keeps the loaded rows when the findings are read again, not when the filters change', async () => {
    onPhone()
    const findings = Array.from({ length: 60 }, (_, i) => finding({ id: i + 1 }))
    const w = mountTable({ findings })
    const shown = () => w.findAll('tr[data-test^="finding-"]').length
    await w.get('[data-test="list-more"]').trigger('click')
    // An acknowledgement reloads the list: the reader stays where they were.
    await w.setProps({ findings: findings.map((f) => ({ ...f })) })
    expect(shown()).toBe(50)
    await w.setProps({ resetKey: 'resolved|' })
    expect(shown()).toBe(25)
    vi.unstubAllGlobals()
  })
})
