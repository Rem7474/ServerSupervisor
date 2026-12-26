// Network policy domain types. The server defines them in the database and
// service packages rather than internal/models, so they are written by hand.

export type FlowStatus = 'active' | 'pending'
export type FlowOrigin = 'manual' | 'learned' | 'imported' | 'npm'
export type EndpointKind = 'zone' | 'host' | 'proxmox_guest' | 'cidr' | 'ip'
export type MemberKind = Exclude<EndpointKind, 'zone'>
export type FindingSeverity = 'high' | 'medium' | 'low'
export type FindingCode =
  | 'host_without_zone'
  | 'listener_not_in_policy'
  | 'zone_member_unfiltered'
  | 'flow_declared_not_enforced'

export interface NetworkZoneMember {
  id: string
  kind: MemberKind
  ref: string
}

export interface NetworkZone {
  id: string
  key: string
  label: string
  description: string
  color: string
  npm_allowed: boolean
  sort: number
  members: NetworkZoneMember[]
}

export interface NetworkFlowRule {
  id: string
  src_kind: EndpointKind
  src_ref: string
  dst_kind: EndpointKind
  dst_ref: string
  proto: 'tcp' | 'udp' | 'icmp' | 'any'
  ports: string
  reason: string
  owner: string
  enabled: boolean
  status: FlowStatus
  origin: FlowOrigin
  expires_at?: string | null
  created_by: string
  created_at: string
  updated_at: string
}

export interface NetworkPolicyOverview {
  zones: NetworkZone[]
  flows: NetworkFlowRule[]
}

export interface NetworkFlowInput {
  src_kind: EndpointKind
  src_ref: string
  dst_kind: EndpointKind
  dst_ref: string
  proto: string
  ports: string
  reason: string
}

export interface NetworkPolicyAck {
  code: string
  subject: string
  reason: string
  acked_by: string
  acked_at: string
}

export interface NetworkPolicyFinding {
  code: FindingCode
  severity: FindingSeverity
  subject: string
  host_id: string
  host_name: string
  zone?: string
  detail?: Record<string, unknown>
  ack?: NetworkPolicyAck
}

export interface NetworkPolicyCompliance {
  at: string
  findings: NetworkPolicyFinding[]
  open: number
  configured: boolean
}

export interface NPMSyncResult {
  at: string
  created: number
  updated: number
  removed: number
  pending: number
  unresolved: string[]
}
