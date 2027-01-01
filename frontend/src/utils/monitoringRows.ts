import type { SSLCertificate, UptimeProbe } from '../types/generated'

export interface MonitoringRow {
  id: string
  name: string
  npmProxyHostId?: string
  /** Every domain of the NPM proxy host, the one that names the row first. */
  domains: string[]
  /** One per watched domain, in the order of the domains. */
  probes: UptimeProbe[]
  certs: SSLCertificate[]
  /** The one that stands for the row: the most urgent, else the first. */
  probe?: UptimeProbe
  cert?: SSLCertificate
}

/**
 * One row per monitored thing. Probes and certificates share a row only when
 * they watch the domains of the same NPM proxy host: guessing a pairing from
 * the host name could match the wrong two.
 */
export function mergeMonitoringRows(probes: readonly UptimeProbe[], certs: readonly SSLCertificate[]): MonitoringRow[] {
  const rows = new Map<string, MonitoringRow>()
  const rowOf = (item: UptimeProbe | SSLCertificate): MonitoringRow => {
    const id = item.npm_proxy_host_id ?? item.id
    let row = rows.get(id)
    if (!row) {
      row = {
        id,
        name: item.npm_proxy_host_domain || item.name,
        npmProxyHostId: item.npm_proxy_host_id,
        domains: item.npm_proxy_host_domains ?? [],
        probes: [],
        certs: [],
      }
      rows.set(id, row)
    }
    return row
  }
  for (const p of probes) rowOf(p).probes.push(p)
  for (const c of certs) rowOf(c).certs.push(c)

  for (const row of rows.values()) {
    const place = ({ npm_domain }: { npm_domain?: string }) => row.domains.indexOf(npm_domain ?? '')
    row.probes.sort((a, b) => place(a) - place(b))
    row.certs.sort((a, b) => place(a) - place(b))
    row.probe = row.probes.find(probeHasIssue) ?? row.probes[0]
    row.cert = [...row.certs].sort((a, b) => certUrgency(a) - certUrgency(b))[0]
  }
  return [...rows.values()]
}

// A check that fails first, then the certificate that ends first.
function certUrgency(cert: SSLCertificate): number {
  return cert.last_error ? -Infinity : cert.days_remaining ?? Number.MAX_VALUE
}

export function matchesMonitoringSearch(row: MonitoringRow, search: string): boolean {
  const q = search.trim().toLowerCase()
  const texts = [row.name, ...row.domains, ...row.probes.map((p) => p.target), ...row.certs.map((c) => c.host)]
  return !q || texts.some((text) => text.toLowerCase().includes(q))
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

/** Page of an NPM proxy host, opened on one of its domains. */
export function monitoringHostLink(hostId: string, domain?: string): string {
  return `/monitoring/host/${hostId}${domain ? `?domain=${encodeURIComponent(domain)}` : ''}`
}

/** Page holding the details of a row. */
export function monitoringRowLink(row: MonitoringRow, domain?: string): string {
  if (row.npmProxyHostId) return monitoringHostLink(row.npmProxyHostId, row.domains.length > 1 ? domain : undefined)
  return row.probe ? `/monitoring/probes/${row.probe.id}` : `/monitoring/ssl/${row.cert!.id}`
}
