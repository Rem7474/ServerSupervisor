// Proxmox firewall payloads (GET /v1/proxmox/firewall*). They are built by the
// proxmox service from stored snapshots, not by a models struct, so they are
// declared here rather than generated.

export type PveFirewallSeverity = 'high' | 'medium' | 'low'
export type PveFirewallScopeKind = 'cluster' | 'node' | 'lxc' | 'qemu'
export type PveFirewallAccess = 'ok' | 'forbidden' | 'error'
export type PveFirewallResult = 'allowed' | 'denied' | 'unknown' | 'unfiltered'

export interface PveFirewallFinding {
  code: string
  severity: PveFirewallSeverity
  scope_kind: PveFirewallScopeKind
  scope_ref: string
  detail?: string
}

export interface PveFirewallScopeStatus {
  kind: PveFirewallScopeKind
  ref: string
  access_status: PveFirewallAccess
  access_error?: string
  /** Absent when the scope could not be read: unknown, never "disabled". */
  enabled?: boolean
  fetched_at: string
  changed_at: string
}

export interface PveFirewallConnection {
  connection_id: string
  name: string
  scopes: PveFirewallScopeStatus[]
  findings: PveFirewallFinding[]
}

export interface PveFirewallChange {
  id: number
  scope_kind: PveFirewallScopeKind
  scope_ref: string
  changes: { kind: string; ref: string; detail?: string }[]
  changed_at: string
}

export interface PveFirewallRule {
  pos: number
  type: string
  action: string
  enable: number
  source?: string
  dest?: string
  proto?: string
  sport?: string
  dport?: string
  macro?: string
  iface?: string
  log?: string
  comment?: string
}

export interface PveFirewallSnapshot {
  options?: { enable?: number; policy_in?: string; policy_out?: string; policy_forward?: string }
  rules: PveFirewallRule[] | null
  ipsets: { name: string; comment?: string; entries?: { cidr: string; comment?: string; nomatch?: number }[] }[] | null
  aliases: { name: string; cidr: string; comment?: string }[] | null
  groups: { group: string; comment?: string; rules?: PveFirewallRule[] }[] | null
  nics?: Record<string, boolean>
}

export interface PveFirewallScopeDetail extends PveFirewallScopeStatus {
  snapshot?: PveFirewallSnapshot
}

export interface PveFirewallEvaluation {
  guest: string
  query: { src: string; proto: string; dport: number }
  verdict: { result: PveFirewallResult; rule?: string; default?: boolean; reason?: string }
}
