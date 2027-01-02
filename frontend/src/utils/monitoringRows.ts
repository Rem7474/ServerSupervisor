import type { SSLCertificate, UptimeProbe } from '../types/generated'

export interface MonitoringRow {
  id: string
  name: string
  npmProxyHostId?: string
  /** The domain of the NPM proxy host it watches, when the host serves several. */
  domain?: string
  probe?: UptimeProbe
  cert?: SSLCertificate
}

/**
 * One row per monitored thing. A probe and a certificate share a row only when
 * they watch the same domain of the same NPM proxy host: guessing a pairing
 * from the host name could match the wrong two.
 */
export function mergeMonitoringRows(probes: readonly UptimeProbe[], certs: readonly SSLCertificate[]): MonitoringRow[] {
  const rows = new Map<string, MonitoringRow>()
  const rowOf = (item: UptimeProbe | SSLCertificate): MonitoringRow => {
    const id = item.npm_proxy_host_id ? `${item.npm_proxy_host_id}:${item.npm_domain ?? ''}` : item.id
    const row = rows.get(id) ?? {
      id,
      name: item.npm_domain || item.npm_proxy_host_domain || item.name,
      npmProxyHostId: item.npm_proxy_host_id,
      domain: (item.npm_proxy_host_domains?.length ?? 0) > 1 ? item.npm_domain : undefined,
    }
    rows.set(id, row)
    return row
  }
  for (const p of probes) rowOf(p).probe = p
  for (const c of certs) rowOf(c).cert = c
  return [...rows.values()]
}

export function matchesMonitoringSearch(row: MonitoringRow, search: string): boolean {
  const q = search.trim().toLowerCase()
  return !q || [row.name, row.probe?.target, row.cert?.host].some((text) => text?.toLowerCase().includes(q))
}

/** Days left from which a certificate is a problem, the amber limit of sslDaysClass. */
export const CERT_WARNING_DAYS = 30

// What counts as a problem, for the figures and the "issues" filter alike: something switched off is never one.
export function probeHasIssue(probe: UptimeProbe | undefined): boolean {
  return Boolean(probe?.enabled && probe.last_status === 'down')
}

export function certHasIssue(cert: SSLCertificate | undefined): boolean {
  return Boolean(cert?.enabled && (cert.last_error || (cert.days_remaining != null && cert.days_remaining <= CERT_WARNING_DAYS)))
}

/** Page of a domain of an NPM proxy host; without one, its first domain with a problem. */
export function monitoringHostLink(hostId: string, domain?: string): string {
  return `/monitoring/host/${hostId}${domain ? `?domain=${encodeURIComponent(domain)}` : ''}`
}

/** Page holding the details of a row. */
export function monitoringRowLink(row: MonitoringRow): string {
  if (row.npmProxyHostId) return monitoringHostLink(row.npmProxyHostId, row.domain)
  return row.probe ? `/monitoring/probes/${row.probe.id}` : `/monitoring/ssl/${row.cert!.id}`
}
