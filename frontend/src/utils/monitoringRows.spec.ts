import { describe, it, expect } from 'vitest'
import type { SSLCertificate, UptimeProbe } from '../types/generated'
import { matchesMonitoringSearch, mergeMonitoringRows, monitoringRowLink } from './monitoringRows'

const host = { npm_proxy_host_id: 'n1', npm_proxy_host_domain: 'example.com', npm_proxy_host_domains: ['example.com', 'example.org'] }
const probe = (id: string, over: Partial<UptimeProbe>) => ({ id, name: id, target: `https://${over.npm_domain ?? id}`, enabled: true, last_status: 'up', ...over }) as UptimeProbe
const cert = (id: string, over: Partial<SSLCertificate>) => ({ id, name: id, host: over.npm_domain ?? id, enabled: true, days_remaining: 60, ...over }) as SSLCertificate

describe('mergeMonitoringRows', () => {
  it('keeps one row per domain of a proxy host, and one per thing watched alone', () => {
    const rows = mergeMonitoringRows(
      [probe('p-com', { ...host, npm_domain: 'example.com' }), probe('alone', {}), probe('p-org', { ...host, npm_domain: 'example.org' })],
      [cert('c-org', { ...host, npm_domain: 'example.org' }), cert('mail', {}), cert('c-one', { npm_proxy_host_id: 'n2', npm_proxy_host_domains: ['one.test'], npm_domain: 'one.test' })],
    )

    expect(rows.map((r) => [r.name, r.probe?.id, r.cert?.id, monitoringRowLink(r)])).toEqual([
      ['example.com', 'p-com', undefined, '/monitoring/host/n1?domain=example.com'],
      ['alone', 'alone', undefined, '/monitoring/probes/alone'],
      ['example.org', 'p-org', 'c-org', '/monitoring/host/n1?domain=example.org'],
      ['mail', undefined, 'mail', '/monitoring/ssl/mail'],
      ['one.test', undefined, 'c-one', '/monitoring/host/n2'],
    ])
    expect(rows.filter((r) => matchesMonitoringSearch(r, 'EXAMPLE.org')).map((r) => r.name)).toEqual(['example.org'])
  })
})
