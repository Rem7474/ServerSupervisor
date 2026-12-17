import { api } from './client'
import type {
  NetworkFlowInput,
  NetworkFlowRule,
  NetworkPolicyCompliance,
  NetworkPolicyOverview,
  NetworkZone,
  NetworkZoneMember,
  NPMSyncResult,
} from '../types/netpolicy'

const base = '/v1/network/policy'

export const netPolicyApi = {
  getNetworkPolicy: () => api.get<NetworkPolicyOverview>(base),
  getNetworkPolicyCompliance: () => api.get<NetworkPolicyCompliance>(`${base}/compliance`),
  getNetworkPolicyNPM: () => api.get<{ last_sync: NPMSyncResult | null }>(`${base}/npm`),
  syncNetworkPolicyNPM: () => api.post<NPMSyncResult>(`${base}/npm/sync`),
  addNetworkZoneMember: (zoneKey: string, kind: string, ref: string) =>
    api.post<NetworkZoneMember>(`${base}/zones/${zoneKey}/members`, { kind, ref }),
  removeNetworkZoneMember: (zoneKey: string, memberId: string) =>
    api.delete(`${base}/zones/${zoneKey}/members/${memberId}`),
  updateNetworkZone: (key: string, zone: Pick<NetworkZone, 'label' | 'description' | 'color' | 'npm_allowed' | 'sort'>) =>
    api.put<NetworkZone>(`${base}/zones/${key}`, zone),
  createNetworkFlow: (flow: NetworkFlowInput) => api.post<NetworkFlowRule>(`${base}/flows`, flow),
  approveNetworkFlow: (id: string) => api.post<NetworkFlowRule>(`${base}/flows/${id}/approve`),
  deleteNetworkFlow: (id: string) => api.delete(`${base}/flows/${id}`),
  ackNetworkPolicyFinding: (code: string, subject: string, reason: string) =>
    api.post(`${base}/compliance/ack`, { code, subject, reason }),
  unackNetworkPolicyFinding: (code: string, subject: string) =>
    api.delete(`${base}/compliance/ack`, { params: { code, subject } }),
}
