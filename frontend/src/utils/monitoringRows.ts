import type { SSLCertificate, UptimeProbe } from '../types/generated'

export interface MonitoringRow {
  id: string
  name: string
  npmProxyHostId?: string
  npmProxyHostDomain?: string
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
      npmProxyHostDomain: p.npm_proxy_host_domain,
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
      npmProxyHostDomain: c.npm_proxy_host_domain,
      cert: c,
    })
  }
  return rows
}

export function matchesMonitoringSearch(row: MonitoringRow, search: string): boolean {
  const q = search.trim().toLowerCase()
  return !q || [row.name, row.npmProxyHostDomain, row.probe?.target, row.cert?.host].some((text) => text?.toLowerCase().includes(q))
}

/** Page holding the details of a row. */
export function monitoringRowLink(row: MonitoringRow): string {
  if (row.npmProxyHostId) return `/monitoring/host/${row.npmProxyHostId}`
  return row.probe ? `/monitoring/probes/${row.probe.id}` : `/monitoring/ssl/${row.cert!.id}`
}
