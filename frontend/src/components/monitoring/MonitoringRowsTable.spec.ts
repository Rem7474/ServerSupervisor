import { describe, it, expect, beforeEach, afterEach } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import { setLocale } from '../../i18n'
import MonitoringRowsTable from './MonitoringRowsTable.vue'
import type { MonitoringRow } from '../../utils/monitoringRows'
import type { UptimeProbe } from '../../types/uptime'
import type { SSLCertificate } from '../../types/ssl'

const RouterLinkStub = { props: ['to'], template: '<a class="rl" :href="to"><slot /></a>' }

function mkProbe(over: Partial<UptimeProbe> = {}): UptimeProbe {
  return {
    id: 'p1', name: 'API', type: 'http', target: 'https://api.example.com', interval_sec: 60, timeout_sec: 10,
    expected_status: 200, expected_body_regex: '', follow_redirects: true, verify_tls: true, enabled: true,
    last_status: 'up', consecutive_failures: 0, created_at: '', updated_at: '', ...over,
  } as UptimeProbe
}
function mkCert(over: Partial<SSLCertificate> = {}): SSLCertificate {
  return {
    id: 'c1', name: 'API', host: 'api.example.com', port: 443, enabled: true, days_remaining: 30,
    created_at: '', updated_at: '', ...over,
  } as SSLCertificate
}

const footer = (currentPage: number, totalPages: number, total: number) => ({
  currentPage, totalPages, pageSize: 25, shown: Math.min(25, total), total, hasMore: currentPage < totalPages,
})

function mountTable(rows: MonitoringRow[], props: Record<string, unknown> = {}) {
  return mount(MonitoringRowsTable, {
    props: {
      rows,
      sort: { col: 'name', dir: 'asc' },
      probeStats: {},
      probeHistory: {},
      checkingProbeId: null,
      checkingCertId: null,
      isAdmin: true,
      footer: footer(1, 1, rows.length),
      filteredCount: rows.length,
      probeBadge: () => 'bg-green-lt',
      probeStatusLabel: () => 'UP',
      uptimeBadgeClass: () => 'bg-green-lt',
      certLabel: (c: SSLCertificate) => (c.enabled ? `${c.days_remaining}j` : 'Suivi coupé'),
      certBadge: () => 'bg-blue-lt',
      ...props,
    },
    global: { stubs: { 'router-link': RouterLinkStub, RouterLink: RouterLinkStub } },
  })
}

// Opens the "⋮" menu of the first row: it is drawn in the page body.
async function openMenu(w: ReturnType<typeof mountTable>): Promise<HTMLButtonElement[]> {
  await w.get('[data-test="row-actions"]').trigger('click')
  return Array.from(document.body.querySelectorAll<HTMLButtonElement>('[role="menuitem"]'))
}
const names = (items: HTMLButtonElement[]) => items.map((i) => i.textContent?.trim())

const rowWith = (row: Partial<MonitoringRow>): MonitoringRow =>
  ({ id: 'r', name: 'X', domains: [], probes: row.probe ? [row.probe] : [], certs: row.cert ? [row.cert] : [], ...row })
const probeRow = () => rowWith({ id: 'r1', name: 'API', probe: mkProbe() })
const certRow = () => rowWith({ id: 'r2', name: 'Cert', cert: mkCert() })
const mergedRow = () => rowWith({
  id: 'r3', name: 'Merged', npmProxyHostId: 'npm-9', domains: ['Merged', 'alias.example.com'], probe: mkProbe({ id: 'p9' }), cert: mkCert({ id: 'c9' }),
})

describe('MonitoringRowsTable', () => {
  beforeEach(() => setLocale('fr'))
  enableAutoUnmount(afterEach)

  it('renders no body rows for an empty list', () => {
    const w = mountTable([])
    expect(w.findAll('tbody tr')).toHaveLength(0)
  })

  it('names the other domains of an NPM host', () => {
    const w = mountTable([mergedRow(), probeRow()])
    const badges = w.findAll('tbody tr').map((tr) => tr.findAll('.badge').map((b) => b.text()))
    expect(badges[0]).toContain('alias.example.com')
    expect(badges[0]).not.toContain('Merged')
  })

  it('links a row to the host detail when it has an NPM host, else to its probe, else to its cert', () => {
    const w = mountTable([mergedRow(), probeRow(), certRow()])
    const hrefs = w.findAll('a.rl').map(a => a.attributes('href'))
    expect(hrefs).toEqual(['/monitoring/host/npm-9', '/monitoring/probes/p1', '/monitoring/ssl/c1'])
    expect(w.findAll('tbody tr')[0].text()).toContain('NPM')
    expect(w.findAll('tbody tr')[1].text()).not.toContain('NPM')
  })

  it('shows the probe target for probe rows and host:port for cert-only rows', () => {
    const w = mountTable([probeRow(), certRow()])
    const rows = w.findAll('tbody tr')
    expect(rows[0].find('code').text()).toBe('https://api.example.com')
    expect(rows[1].find('code').text()).toBe('api.example.com:443')
  })

  it('shows status, uptime and ssl badges, or dashes when the data is missing', () => {
    const withData = mountTable([mergedRow()], { probeStats: { p9: { uptime_percent: 99.04 } } })
    const text = withData.find('tbody tr').text()
    expect(text).toContain('UP')
    expect(text).toContain('99.0%')
    expect(text).toContain('30j')

    const certOnly = mountTable([certRow()])
    const cells = certOnly.findAll('tbody tr td')
    expect(cells[1].text()).toBe('—') // no probe status on desktop
    expect(cells[2].text()).toBe('—') // availability
    expect(cells[3].text()).toBe('—') // uptime
    const probeOnly = mountTable([probeRow()])
    expect(probeOnly.findAll('tbody tr td')[4].text()).toBe('—') // ssl
  })

  it('says which domain each action of a host with several is about', async () => {
    const second = mkProbe({ id: 'p2', npm_domain: 'example.org' })
    const w = mountTable([rowWith({ probe: second, probes: [mkProbe({ npm_domain: 'example.com' }), second], cert: mkCert({ npm_domain: 'example.com' }) })])
    const items = await openMenu(w)

    expect(names(items)).toEqual(expect.arrayContaining([
      'Modifier la sonde · example.com', 'Modifier la sonde · example.org', 'Supprimer la sonde · example.org', 'Modifier le certificat',
    ]))
    items.find((i) => i.textContent?.includes('Modifier la sonde · example.org'))!.click()
    expect(w.emitted('editProbe')).toEqual([[second]])
  })

  it('gives an expired certificate its state next to the name on a phone', () => {
    const expired = rowWith({ cert: mkCert({ days_remaining: -3 }) })
    const w = mountTable([expired], { certLabel: () => 'Expiré (3j)', certBadge: () => 'bg-red' })
    const state = w.get('td [data-test="cert-state"]')
    expect(state.text()).toBe('Expiré (3j)')
    expect(state.classes()).toContain('bg-red')
    expect(mountTable([mergedRow()]).find('[data-test="cert-state"]').exists()).toBe(false)
  })

  it('renders one tick per history entry, colored by success', () => {
    const w = mountTable([probeRow()], {
      probeHistory: { p1: [
        { id: 1, checked_at: '2026-01-01T10:00:00Z', success: true },
        { id: 2, checked_at: '2026-01-01T10:01:00Z', success: false },
      ] },
    })
    const ticks = w.findAll('.tracking > div')
    expect(ticks).toHaveLength(2)
    expect(ticks[0].classes()).toContain('bg-success')
    expect(ticks[1].classes()).toContain('bg-danger')
  })

  it('dims a row only when everything it has is switched off', () => {
    const dimmed = (row: Partial<MonitoringRow>) =>
      mountTable([rowWith(row)]).find('tbody tr').classes().includes('opacity-60')
    const off = { enabled: false }
    expect(dimmed({ probe: mkProbe(off) })).toBe(true)
    expect(dimmed({ cert: mkCert(off) })).toBe(true)
    expect(dimmed({ probe: mkProbe(off), cert: mkCert(off) })).toBe(true)
    expect(dimmed({ probe: mkProbe(off), cert: mkCert() })).toBe(false)
    expect(dimmed({ probe: mkProbe(), cert: mkCert(off) })).toBe(false)
  })

  it('shows no latency, uptime or history for a switched-off probe', () => {
    const figures = {
      probeStats: { p1: { uptime_percent: 99.5 } },
      probeHistory: { p1: [{ id: 1, checked_at: '2026-01-01T10:00:00Z', success: false }] },
    }
    const text = (enabled: boolean) => mountTable([rowWith({ probe: mkProbe({ enabled, last_latency_ms: 42 }) })], figures)
    expect(text(true).text()).toContain('42 ms')
    expect(text(true).text()).toContain('99.5%')
    expect(text(true).findAll('.tracking-block')).toHaveLength(1)
    expect(text(false).text()).not.toContain('42 ms')
    expect(text(false).text()).not.toContain('99.5%')
    expect(text(false).findAll('.tracking-block')).toHaveLength(0)
  })

  it('shows "Jamais" when never checked and a relative time otherwise', () => {
    const never = mountTable([probeRow()])
    expect(never.findAll('tbody tr td')[5].text()).toBe('Jamais')
    const checked = mountTable([rowWith({ cert: mkCert({ last_checked_at: new Date().toISOString() }) })])
    expect(checked.findAll('tbody tr td')[5].text()).not.toBe('Jamais')
  })

  it('emits toggleSort with the matching column from each sortable header', async () => {
    const w = mountTable([probeRow()])
    const buttons = w.findAll('thead button')
    for (const b of buttons) await b.trigger('click')
    expect(w.emitted('toggleSort')?.map(e => e[0])).toEqual(['name', 'status', 'uptime', 'ssl_days', 'last_checked'])
  })

  it('marks only the active sort column with a direction arrow', () => {
    const w = mountTable([probeRow()], { sort: { col: 'uptime', dir: 'desc' } })
    const headers = w.findAll('thead button').map(b => b.classes())
    expect(headers.filter(h => h.includes('desc') || h.includes('asc'))).toHaveLength(1)
    expect(headers[2]).toContain('desc')
  })

  it('keeps "Vérifier" visible and names every other action in one menu', async () => {
    const row = mergedRow()
    const w = mountTable([row])
    expect(w.findAll('tbody button').map((b) => b.text())).toEqual(['Vérifier', ''])
    await w.findAll('tbody button')[0].trigger('click')

    const labels = ['Modifier la sonde', 'Modifier le certificat', 'Supprimer la sonde', 'Supprimer le certificat']
    for (const label of labels) {
      const items = await openMenu(w)
      expect(names(items)).toEqual(labels)
      items.find((i) => i.textContent?.trim() === label)!.click()
      await w.vm.$nextTick()
    }

    expect(w.emitted('check')![0][0]).toEqual(row)
    expect(w.emitted('editProbe')![0][0]).toEqual(row.probe)
    expect(w.emitted('deleteProbe')![0][0]).toEqual(row.probe)
    expect(w.emitted('editCert')![0][0]).toEqual(row.cert)
    expect(w.emitted('deleteCert')![0][0]).toEqual(row.cert)
  })

  it('only offers the probe actions on a probe-only row', async () => {
    expect(names(await openMenu(mountTable([probeRow()])))).toEqual(['Modifier la sonde', 'Supprimer la sonde'])
  })

  it('only offers the certificate actions on a certificate-only row', async () => {
    expect(names(await openMenu(mountTable([certRow()])))).toEqual(['Modifier le certificat', 'Supprimer le certificat'])
  })

  it('hides every action for a non-admin', () => {
    const w = mountTable([mergedRow()], { isAdmin: false })
    expect(w.findAll('tbody button')).toHaveLength(0)
  })

  it('disables the verify button only for the row currently being checked', () => {
    const probeBusy = mountTable([probeRow()], { checkingProbeId: 'p1' })
    expect(probeBusy.find('tbody button').attributes('disabled')).toBeDefined()
    const certBusy = mountTable([certRow()], { checkingCertId: 'c1' })
    expect(certBusy.find('tbody button').attributes('disabled')).toBeDefined()
    const other = mountTable([probeRow()], { checkingProbeId: 'other' })
    expect(other.find('tbody button').attributes('disabled')).toBeUndefined()
  })

  it('hides the footer for a single page and shows the range + emits selectPage otherwise', async () => {
    expect(mountTable([probeRow()]).find('.card-footer').exists()).toBe(false)

    const w = mountTable([probeRow()], { footer: footer(2, 3, 60), filteredCount: 60 })
    expect(w.find('.card-footer').text()).toContain('26–50 sur 60')
    await w.findAll('.page-link').find(a => a.text() === '3')!.trigger('click')
    expect(w.emitted('selectPage')![0]).toEqual([3])

    const last = mountTable([probeRow()], { footer: footer(3, 3, 60), filteredCount: 60 })
    expect(last.find('.card-footer').text()).toContain('51–60 sur 60')
  })
})

describe('MonitoringRowsTable — ongoing outage', () => {
  it('dates the outage of a down probe only', () => {
    const rows = [
      rowWith({ id: 'r1', probe: mkProbe({ id: 'p1', last_status: 'down' }) }),
      rowWith({ id: 'r2', probe: mkProbe({ id: 'p2' }) }),
    ]
    const since = '2026-01-01T10:00:00Z'
    const wrapper = mountTable(rows, { downSince: { p1: since, p2: since } })
    const notes = wrapper.findAll('[data-test="down-since"]')
    expect(notes).toHaveLength(1)
    expect(notes[0].text()).toContain('En panne depuis le')
  })
})
