import { describe, it, expect } from 'vitest'
import type { SSLCertificate, UptimeProbe } from '../types/generated'
import { matchesMonitoringSearch, mergeMonitoringRows, monitoringRowLink } from './monitoringRows'

const host = { npm_proxy_host_id: 'n1', npm_proxy_host_domain: 'example.com', npm_proxy_host_domains: ['example.com', 'example.org'] }
const probe = (id: string, over: Partial<UptimeProbe>) => ({ id, name: id, target: `https://${over.npm_domain ?? id}`, enabled: true, last_status: 'up', ...over }) as UptimeProbe
const cert = (id: string, over: Partial<SSLCertificate>) => ({ id, name: id, host: over.npm_domain ?? id, enabled: true, days_remaining: 60, ...over }) as SSLCertificate

describe('mergeMonitoringRows', () => {
  const com = probe('p-com', { ...host, npm_domain: 'example.com' })
  const org = probe('p-org', { ...host, npm_domain: 'example.org' })

  it('keeps one row per proxy host, its domains in their order, and one per thing watched alone', () => {
    const rows = mergeMonitoringRows([org, probe('alone', {}), com], [cert('c-org', { ...host, npm_domain: 'example.org' }), cert('mail', {})])

    expect(rows.map((r) => [r.name, r.probes.map((p) => p.id), r.certs.map((c) => c.id), r.probe?.id])).toEqual([
      ['example.com', ['p-com', 'p-org'], ['c-org'], 'p-com'],
      ['alone', ['alone'], [], 'alone'],
      ['mail', [], ['mail'], undefined],
    ])
    expect(matchesMonitoringSearch(rows[0]!, 'EXAMPLE.org')).toBe(true)
    expect(rows.map((r) => monitoringRowLink(r, 'example.org'))).toEqual([
      '/monitoring/host/n1?domain=example.org', '/monitoring/probes/alone', '/monitoring/ssl/mail',
    ])
  })

  it('shows the domain that is down and the certificate that needs care first', () => {
    const shown = (probes: UptimeProbe[], certs: SSLCertificate[]) => {
      const [row] = mergeMonitoringRows(probes, certs)
      return [row!.probe?.id, row!.cert?.id]
    }
    const on = (domain: string, over: Partial<SSLCertificate>) => cert(domain, { ...host, npm_domain: domain, ...over })

    expect(shown([com, { ...org, last_status: 'down' }], [on('example.com', {}), on('example.org', { days_remaining: 5 })])).toEqual(['p-org', 'example.org'])
    expect(shown([com, org], [on('example.com', { days_remaining: 5 }), on('example.org', { last_error: 'refused' })])).toEqual(['p-com', 'example.org'])
    expect(shown([com, org], [on('example.com', { days_remaining: undefined }), on('example.org', {})])).toEqual(['p-com', 'example.org'])
  })
})
