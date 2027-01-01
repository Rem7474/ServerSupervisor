import { describe, expect, it } from 'vitest'
import type { SSLCertificate, UptimeBoardProbe, UptimeProbe } from '../../../types/generated'
import { buildTiles, rowLevel } from './board'

const probe = (o: Partial<UptimeProbe>): UptimeProbe => ({
  id: 'p', name: 'p', type: 'http', target: 'https://p', interval_sec: 60, timeout_sec: 10, expected_status: 200, expected_body_regex: '',
  follow_redirects: true, verify_tls: true, enabled: true, last_status: 'up', consecutive_failures: 0, created_at: '', updated_at: '', slo_target: 99.9, ...o,
})
const cert = (o: Partial<SSLCertificate>): SSLCertificate => ({
  id: 'c', name: 'c', host: 'c.example', port: 443, enabled: true, days_remaining: 60, created_at: '', updated_at: '', ...o,
})
const figures = (p: UptimeProbe): UptimeBoardProbe => ({ probe: p, slots: [], days: [] })

describe('rowLevel', () => {
  it.each([
    ['a failing probe', { probe: probe({ last_status: 'down' }) }, 'down'],
    ['a disabled probe, whatever it last said', { probe: probe({ last_status: 'down', enabled: false }) }, 'disabled'],
    ['a probe never run', { probe: probe({ last_status: 'unknown' }) }, 'unknown'],
    ['a certificate that expires today', { cert: cert({ days_remaining: 0 }) }, 'warning'],
    ['a certificate at the limit', { cert: cert({ days_remaining: 30 }) }, 'warning'],
    ['a certificate past the limit', { cert: cert({ days_remaining: 31 }) }, 'ok'],
    ['an expired certificate', { cert: cert({ days_remaining: -1 }) }, 'down'],
    ['a certificate that can no longer be read', { cert: cert({ last_error: 'refused' }) }, 'warning'],
    ['a disabled expired certificate', { cert: cert({ days_remaining: -1, enabled: false }) }, 'disabled'],
    ['the worst of the two', { probe: probe({}), cert: cert({ days_remaining: 5 }) }, 'warning'],
    ['the followed one of the two', { probe: probe({}), cert: cert({ enabled: false }) }, 'ok'],
  ])('%s', (_, row, level) => {
    expect(rowLevel({ id: 'x', name: 'x', domains: [], probes: [], certs: [], ...row })).toBe(level)
  })
})

it('puts the most urgent first, then sorts by name, with a certificate next to its probe', () => {
  const tiles = buildTiles(
    [
      figures(probe({ id: '1', name: 'zeta' })),
      figures(probe({ id: '2', name: 'web', npm_proxy_host_id: 'n', npm_proxy_host_domain: 'alpha.example' })),
      figures(probe({ id: '3', name: 'yak', last_status: 'down' })),
    ],
    [cert({ id: 'c1', npm_proxy_host_id: 'n' }), cert({ id: 'c2', name: 'mail', days_remaining: 3 })],
  )
  expect(tiles.map((tile) => [tile.row.name, tile.row.cert?.id, tile.figures?.probe.id])).toEqual([
    ['yak', undefined, '3'], ['mail', 'c2', undefined], ['alpha.example', 'c1', '2'], ['zeta', undefined, '1'],
  ])
})
