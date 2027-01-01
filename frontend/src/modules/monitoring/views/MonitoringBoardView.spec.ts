import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import { setLocale } from '../../../i18n'
import { queryClient } from '../../../shared/data/queryClient'
import type { SSLCertificate, UptimeBoard, UptimeBoardProbe, UptimeProbe } from '../../../types/generated'

const api = vi.hoisted(() => ({ board: vi.fn(), certificates: vi.fn() }))
vi.mock('../api', () => ({ monitoringApi: api }))

import MonitoringBoardView from './MonitoringBoardView.vue'

const probe = (o: Partial<UptimeProbe>, figures: Partial<UptimeBoardProbe> = {}): UptimeBoardProbe => ({
  probe: {
    id: 'web', name: 'Web', type: 'http', target: 'https://web.example', interval_sec: 60, timeout_sec: 10, expected_status: 200, expected_body_regex: '',
    follow_redirects: true, verify_tls: true, enabled: true, last_status: 'up', last_latency_ms: 42, consecutive_failures: 0, created_at: '', updated_at: '', slo_target: 99.9, ...o,
  },
  slots: [undefined, 100, 50],
  days: [100, 97],
  ...figures,
})
const board = (o: Partial<UptimeBoard>): UptimeBoard => ({
  generated_at: '2026-12-26T12:10:00Z', slot_start: '2026-12-26T11:00:00Z', slot_minutes: 30, probes: [], outages: [], ...o,
})
const cert: SSLCertificate = {
  id: 'mail', name: 'Mail', host: 'mail.example', port: 993, enabled: true, days_remaining: 12, valid_to: '2027-01-07T00:00:00Z', created_at: '', updated_at: '',
}

async function open(url = '/monitoring/board') {
  const stub = { template: '<div />' }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: ['/monitoring', '/monitoring/board', '/monitoring/probes/:id', '/monitoring/ssl/:id'].map((path) => ({ path, component: stub })),
  })
  await router.push(url)
  const w = mount(MonitoringBoardView, { global: { plugins: [router] } })
  await flushPromises()
  const names = () => w.findAll('[data-test=tile] .fw-medium').map((n) => n.text())
  return { w, router, names }
}

beforeEach(() => {
  setLocale('fr')
  queryClient.clear()
  vi.resetAllMocks()
  api.board.mockResolvedValue({ data: board({}) })
  api.certificates.mockResolvedValue({ data: { certificates: null } })
})

describe('MonitoringBoardView', () => {
  it('marks a switched-off probe or certificate and shows no days for it', async () => {
    api.board.mockResolvedValue({ data: board({
      probes: [probe({ enabled: false, npm_proxy_host_id: 'h' }), probe({ id: 'api', name: 'Api', npm_proxy_host_id: 'i' })],
    }) })
    api.certificates.mockResolvedValue({ data: { certificates: [
      { ...cert, id: 'c-web', npm_proxy_host_id: 'h', days_remaining: 100 },
      { ...cert, id: 'c-api', npm_proxy_host_id: 'i', enabled: false, days_remaining: 3 },
    ] } })
    const { w } = await open()

    const [apiTile, webTile] = w.findAll('[data-test=tile]')
    expect(apiTile!.find('[data-test=probe-paused]').exists()).toBe(false)
    expect(apiTile!.text()).toContain('Suivi coupé')
    expect(apiTile!.text()).not.toContain('3 j')
    expect(webTile!.get('[data-test=probe-paused]').text()).toBe('Suivi coupé')
  })

  it('shows every probe and certificate without any choice to make, the broken ones first', async () => {
    api.board.mockResolvedValue({ data: board({
      probes: [
        probe({}, { uptime_percent_24h: 99.5, avg_latency_ms_24h: 41.6 }),
        probe({ id: 'db', name: 'Base', last_status: 'down', last_error: 'connection refused' }, { down_since: new Date(Date.now() - 7_200_000).toISOString() }),
      ],
      outages: [
        { probe_id: 'db', started_at: '2026-12-26T10:00:00Z' },
        { probe_id: 'web', started_at: '2026-12-25T10:00:00Z', resolved_at: '2026-12-25T10:12:00Z' },
      ],
    }) })
    api.certificates.mockResolvedValue({ data: { certificates: [cert] } })
    const { w, names } = await open()

    expect(names()).toEqual(['Base', 'Mail', 'Web'])
    expect(w.findAll('[data-test=count]').map((c) => c.text())).toEqual(['1 en panne', '1 à surveiller', '1 OK'])
    const [base, mail, web] = w.findAll('[data-test=tile]')
    expect(base!.attributes('href')).toBe('/monitoring/probes/db')
    expect(base!.get('[data-test=problem]').text()).toMatch(/2 ?h.*connection refused/)
    expect(mail!.attributes('href')).toBe('/monitoring/ssl/mail')
    expect(mail!.get('[data-test=problem]').text()).toBe('Le certificat expire dans 12 jours')
    expect(web!.text()).toContain('42 ms')
    expect(web!.text()).toContain('99,5 %')
    expect(w.findAll('[data-test=outage]').map((o) => o.text())).toEqual([expect.stringMatching(/Base.*En cours/), expect.stringMatching(/Web.*12/)])
  })

  it('keeps period, size and search in the address', async () => {
    api.board.mockResolvedValue({ data: board({ probes: [probe({}), probe({ id: 'db', name: 'Base', target: '10.0.0.1:5432' })] }) })
    const { w, router, names } = await open()
    const bar = () => w.findAll('[data-test=tile] [role=img]')[0]!.findAll('span').map((s) => [s.classes().find((c) => c.startsWith('bg-')), s.attributes('title')])
    expect(bar()).toEqual([
      ['bg-secondary-lt', expect.stringContaining('aucune vérification')],
      ['bg-success', expect.stringContaining('100 %')],
      ['bg-danger', expect.stringContaining('50 %')],
    ])

    const click = async (label: string) => {
      await w.findAll('button').find((b) => b.text() === label)!.trigger('click')
      await flushPromises()
    }
    await click('90 jours')
    expect(bar()).toEqual([['bg-success', '25 déc. 2026 · 100 %'], ['bg-warning', '26 déc. 2026 · 97 %']])
    await click('Compact')
    expect(w.find('dl').exists()).toBe(false)
    await w.get('input').setValue('5432')
    await flushPromises()
    expect(names()).toEqual(['Base'])
    expect(router.currentRoute.value.query).toEqual({ period: '90d', density: 'compact', q: '5432' })

    await w.get('input').setValue('nothing like it')
    expect(w.text()).toContain('Aucun résultat')
  })

  it('says so when a refresh fails, and keeps what it had', async () => {
    api.board.mockResolvedValue({ data: board({ probes: [probe({})] }) })
    const { w, names } = await open()
    expect(w.find('[role=alert]').exists()).toBe(false)
    api.board.mockRejectedValue(new Error('down'))
    await queryClient.refetchQueries()
    await flushPromises()
    expect(w.get('[role=alert]').text()).toContain('pas pu être actualisées')
    expect(names()).toEqual(['Web'])
  })

  it('says when nothing is monitored', async () => {
    const { w } = await open()
    expect(w.text()).toContain("Rien n'est surveillé")
  })
})
