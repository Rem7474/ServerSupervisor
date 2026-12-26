/** The fields of a `top_ips` row that decide whether an IP needs attention. */
export interface ThreatIP {
  ip: string
  level?: string
  hits?: number
  unique_paths?: number
  host_count?: number
  blocked?: boolean
  blocked_type?: string | null
  blocked_source?: string | null
}

const RANK: Record<string, number> = { CRITICAL: 2, HIGH: 1 }

/** IPs rated high or critical that nothing blocks yet: worst level first, then the most active. */
export function pendingThreats(ips: ThreatIP[]): ThreatIP[] {
  return ips
    .filter((ip) => (RANK[ip.level ?? ''] ?? 0) > 0 && !(ip.blocked || ip.blocked_type || ip.blocked_source))
    .sort((a, b) => (RANK[b.level ?? ''] - RANK[a.level ?? '']) || ((b.hits ?? 0) - (a.hits ?? 0)))
}
