import type { SSLCertificate, UptimeProbe } from '../types/generated'

export interface MonitoringRow {
  id: string
  name: string
  npmProxyHostId?: string
  /** Every domain of the NPM proxy host, the one that names the row first. */
  domains: string[]
  probe?: UptimeProbe
  cert?: SSLCertificate
}

/**
 * One row per monitored thing. A probe and a certificate share a row only when
 * the same NPM proxy host's monitoring toggle created both: guessing a pairing
 * from the host name could match the wrong two.
 */
export function mergeMonitoringRows(probes: readonly UptimeProbe[], certs: readonly SSLCertificate[]): MonitoringRow[] {
  const certByHost = new Map(certs.filter((c) => c.npm_proxy_host_id).map((c) => [c.npm_proxy_host_id, c]))
  const usedCertIds = new Set<string>()
  const rows: MonitoringRow[] = []

  for (const p of probes) {
    const cert = p.npm_proxy_host_id ? certByHost.get(p.npm_proxy_host_id) : undefined
    if (cert) usedCertIds.add(cert.id)
    rows.push({
      id: p.id,
      name: p.npm_proxy_host_domain || p.name,
      npmProxyHostId: p.npm_proxy_host_id,
      domains: p.npm_proxy_host_domains ?? [],
      probe: p,
      cert,
    })
  }
  for (const c of certs) {
    if (usedCertIds.has(c.id)) continue
    rows.push({
      id: c.id,
      name: c.npm_proxy_host_domain || c.name,
      npmProxyHostId: c.npm_proxy_host_id,
      domains: c.npm_proxy_host_domains ?? [],
      cert: c,
    })
  }
  return rows
}

export function matchesMonitoringSearch(row: MonitoringRow, search: string): boolean {
  const q = search.trim().toLowerCase()
  return !q || [row.name, ...row.domains, row.probe?.target, row.cert?.host].some((text) => text?.toLowerCase().includes(q))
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

/** Page holding the details of a row. */
export function monitoringRowLink(row: MonitoringRow): string {
  if (row.npmProxyHostId) return `/monitoring/host/${row.npmProxyHostId}`
  return row.probe ? `/monitoring/probes/${row.probe.id}` : `/monitoring/ssl/${row.cert!.id}`
}
