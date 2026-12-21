import { api, type JsonObject } from './client'
import type {
  ProxmoxConnection,
  ProxmoxConnectionRequest,
  ProxmoxNode,
  ProxmoxGuest,
  ProxmoxSummary,
  ProxmoxTask,
  ProxmoxTaskLog,
  ProxmoxDisk,
  ProxmoxBackupJob,
  ProxmoxBackupRun,
  ProxmoxGuestLinkRequest,
  ProxmoxGuestLinkUpdate,
  ProxmoxTestResult,
} from '../types/proxmox'
import type { HostExposure } from '../types/host'
import type {
  PveFirewallChange,
  PveFirewallConnection,
  PveFirewallEvaluation,
  PveFirewallMacro,
  PveFirewallObjectInput,
  PveFirewallObjectMethod,
  PveFirewallOptionsInput,
  PveFirewallPreview,
  PveFirewallPreviewRequest,
  PveFirewallRuleInput,
  PveFirewallTarget,
  PveFirewallScopeDetail,
} from '../types/pveFirewall'

// Re-exported so existing `import { ProxmoxConnection } from '.../api/proxmox'`
// sites keep working now that the type lives in the shared types layer.
export type { ProxmoxConnection } from '../types/proxmox'

export const proxmoxApi = {
  getProxmoxSummary: (signal?: AbortSignal) => api.get<ProxmoxSummary>('/v1/proxmox/summary', { signal }),
  getProxmoxInstances: (signal?: AbortSignal) => api.get<ProxmoxConnection[]>('/v1/proxmox/instances', { signal }),
  getProxmoxInstance: (id: string) => api.get<ProxmoxConnection>(`/v1/proxmox/instances/${id}`),
  createProxmoxInstance: (payload: Partial<ProxmoxConnectionRequest>) =>
    api.post('/v1/proxmox/instances', payload),
  updateProxmoxInstance: (id: string, payload: Partial<ProxmoxConnectionRequest>) =>
    api.put(`/v1/proxmox/instances/${id}`, payload),
  deleteProxmoxInstance: (id: string) => api.delete(`/v1/proxmox/instances/${id}`),
  testProxmoxConnection: (payload: Partial<ProxmoxConnectionRequest>) =>
    api.post<ProxmoxTestResult>('/v1/proxmox/instances/test', payload),
  testProxmoxInstanceById: (id: string) => api.post<ProxmoxTestResult>(`/v1/proxmox/instances/${id}/test`),
  pollProxmoxNow: (id: string) => api.post(`/v1/proxmox/instances/${id}/poll-now`),
  getProxmoxNodes: (connectionId?: string, signal?: AbortSignal) =>
    api.get<ProxmoxNode[]>('/v1/proxmox/nodes', { params: connectionId ? { connection_id: connectionId } : {}, signal }),
  getProxmoxNode: (id: string) => api.get<ProxmoxNode>(`/v1/proxmox/nodes/${id}`),
  getProxmoxNodeCpuTempHistory: (id: string, hours?: number) =>
    api.get(`/v1/proxmox/nodes/${id}/cpu-temp/history`, { params: { hours: hours ?? 24 } }),
  getProxmoxNodeFanRPMHistory: (id: string, hours?: number) =>
    api.get(`/v1/proxmox/nodes/${id}/fan-rpm/history`, { params: { hours: hours ?? 24 } }),
  getProxmoxNodeSensorSourceCandidates: (id: string) => api.get(`/v1/proxmox/nodes/${id}/sensor-source/candidates`),
  setProxmoxNodeSensorSource: (id: string, hostId: string | null) =>
    api.put(`/v1/proxmox/nodes/${id}/sensor-source`, { host_id: hostId ?? '' }),
  getProxmoxNodeMetrics: (hours?: number, bucketMinutes?: number) =>
    api.get('/v1/proxmox/nodes/metrics', { params: { hours: hours ?? 24, bucket_minutes: bucketMinutes ?? 5 } }),
  getPveFirewallOverview: (connectionId?: string, signal?: AbortSignal) =>
    api.get<PveFirewallConnection[]>('/v1/proxmox/firewall', { params: connectionId ? { connection_id: connectionId } : {}, signal }),
  getPveFirewallScope: (connectionId: string, kind: string, ref: string, signal?: AbortSignal) =>
    api.get<PveFirewallScopeDetail>('/v1/proxmox/firewall/scope', { params: { connection_id: connectionId, kind, ref }, signal }),
  getPveFirewallChanges: (connectionId: string, limit = 100, signal?: AbortSignal) =>
    api.get<PveFirewallChange[]>('/v1/proxmox/firewall/changes', { params: { connection_id: connectionId, limit }, signal }),
  createPveFirewallRule: (target: PveFirewallTarget, rule: PveFirewallRuleInput) =>
    api.post('/v1/proxmox/firewall/rules', { ...target, ...rule }),
  updatePveFirewallRule: (target: PveFirewallTarget, pos: number, rule: PveFirewallRuleInput) =>
    api.put(`/v1/proxmox/firewall/rules/${pos}`, { ...target, ...rule }),
  deletePveFirewallRule: (target: PveFirewallTarget, pos: number, revision: string) =>
    api.delete(`/v1/proxmox/firewall/rules/${pos}`, { data: { ...target, revision } }),
  setPveFirewallOptions: (target: PveFirewallTarget, options: PveFirewallOptionsInput) =>
    api.put('/v1/proxmox/firewall/options', { ...target, ...options }),
  /** `path` is "aliases", "ipsets", "ipsets/<set>/entries" or "groups". */
  writePveFirewallObject: (method: PveFirewallObjectMethod, path: string, target: PveFirewallTarget, object: PveFirewallObjectInput) =>
    api.request({ method, url: `/v1/proxmox/firewall/${path}`, data: { ...target, ...object } }),
  getPveFirewallMacros: (connectionId: string, signal?: AbortSignal) =>
    api.get<PveFirewallMacro[]>('/v1/proxmox/firewall/macros', { params: { connection_id: connectionId }, signal }),
  previewPveFirewallRule: (target: PveFirewallTarget, request: PveFirewallPreviewRequest) =>
    api.post<PveFirewallPreview>('/v1/proxmox/firewall/preview', { ...target, ...request }),
  evaluatePveFirewall: (params: { connection_id: string; guest: string; src: string; proto: string; dport?: number }, signal?: AbortSignal) =>
    api.get<PveFirewallEvaluation>('/v1/proxmox/firewall/evaluate', { params, signal }),
  getProxmoxGuests: (params?: JsonObject, signal?: AbortSignal) => api.get<ProxmoxGuest[]>('/v1/proxmox/guests', { params: params ?? {}, signal }),
  getProxmoxGuestMetrics: (guestId: string, hours?: number, bucketMinutes?: number, signal?: AbortSignal) =>
    api.get(`/v1/proxmox/guests/${guestId}/metrics`, { params: { hours: hours ?? 24, bucket_minutes: bucketMinutes ?? 5 }, signal }),
  getProxmoxGuestLink: (guestId: string, signal?: AbortSignal) => api.get(`/v1/proxmox/guests/${guestId}/link`, { signal }),
  getProxmoxGuestExposure: (guestId: string, period?: string, signal?: AbortSignal) =>
    api.get<HostExposure>(`/v1/proxmox/guests/${guestId}/exposure`, { params: { period: period ?? '24h' }, signal }),
  proxmoxGuestAction: (guestId: string, action: 'start' | 'shutdown' | 'reboot') =>
    api.post<{ upid: string; message: string }>(`/v1/proxmox/guests/${guestId}/action`, { action }),

  // Guest ↔ host links
  getProxmoxLinks: (status?: string) =>
    api.get('/v1/proxmox/links', { params: status ? { status } : {} }),
  getProxmoxLink: (id: string) => api.get(`/v1/proxmox/links/${id}`),
  createProxmoxLink: (payload: Partial<ProxmoxGuestLinkRequest>) => api.post('/v1/proxmox/links', payload),
  updateProxmoxLink: (id: string, payload: ProxmoxGuestLinkUpdate) =>
    api.put(`/v1/proxmox/links/${id}`, payload),
  deleteProxmoxLink: (id: string) => api.delete(`/v1/proxmox/links/${id}`),

  // Per-host Proxmox link
  getHostProxmoxLink: (hostId: string) => api.get(`/v1/hosts/${hostId}/proxmox-link`),
  getHostProxmoxCandidates: (hostId: string) => api.get(`/v1/hosts/${hostId}/proxmox-candidates`),

  // Extended: tasks
  getProxmoxTasks: (params?: JsonObject) =>
    api.get<ProxmoxTask[]>('/v1/proxmox/tasks', { params: params ?? {} }),
  getProxmoxNodeTasks: (nodeId: string, limit?: number) =>
    api.get<ProxmoxTask[]>(`/v1/proxmox/nodes/${nodeId}/tasks`, { params: { limit: limit ?? 50 } }),

  // Extended: disks
  getProxmoxNodeDisks: (nodeId: string) => api.get<ProxmoxDisk[]>(`/v1/proxmox/nodes/${nodeId}/disks`),

  // Extended: backups
  getProxmoxBackupJobs: (connectionId?: string) =>
    api.get<ProxmoxBackupJob[]>('/v1/proxmox/backup-jobs', { params: connectionId ? { connection_id: connectionId } : {} }),
  getProxmoxBackupRuns: (connectionId?: string) =>
    api.get<ProxmoxBackupRun[]>('/v1/proxmox/backup-runs', { params: connectionId ? { connection_id: connectionId } : {} }),

  // Node live data
  getProxmoxNodeStatus: (nodeId: string) => api.get(`/v1/proxmox/nodes/${nodeId}/status`),
  getProxmoxTaskLog: (nodeId: string, upid: string) =>
    api.get<ProxmoxTaskLog>(`/v1/proxmox/nodes/${nodeId}/tasks/${encodeURIComponent(upid)}/log`),
  getProxmoxNodeRRD: (nodeId: string, timeframe?: string) =>
    api.get(`/v1/proxmox/nodes/${nodeId}/rrd`, { params: { timeframe: timeframe ?? 'hour' } }),
  getProxmoxNodeSyslog: (nodeId: string, params?: JsonObject) =>
    api.get(`/v1/proxmox/nodes/${nodeId}/syslog`, { params: params ?? {} }),

  // Node services
  getProxmoxNodeServices: (nodeId: string) => api.get(`/v1/proxmox/nodes/${nodeId}/services`),
  proxmoxNodeServiceAction: (nodeId: string, service: string, action: string) =>
    api.post(`/v1/proxmox/nodes/${nodeId}/services/${encodeURIComponent(service)}/${action}`),

  // Guest network interfaces
  getProxmoxNodeGuestNetworks: (nodeId: string) =>
    api.get(`/v1/proxmox/nodes/${nodeId}/guest-networks`),

  // Guest ↔ NPM domain correlation, keyed by vmid (string keys — JSON object)
  getProxmoxNodeGuestExposure: (nodeId: string, period?: string) =>
    api.get<Record<string, HostExposure>>(`/v1/proxmox/nodes/${nodeId}/guest-exposure`, { params: { period: period ?? '24h' } }),

  // Node actions
  refreshProxmoxNodeApt: (nodeId: string) => api.post(`/v1/proxmox/nodes/${nodeId}/apt-refresh`),
  migrateProxmoxGuest: (nodeId: string, vmid: number, payload: { target: string; guest_type: string; online: boolean }) =>
    api.post(`/v1/proxmox/nodes/${nodeId}/guests/${vmid}/migrate`, payload),
}
