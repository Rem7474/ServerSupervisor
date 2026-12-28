import { api } from '../../api/client'
import type {
  Vulnerability, VulnContext, VulnContextUpdate, VulnDecisionUpdate, VulnRun, VulnSummary, VulnTarget,
} from '../../types/generated'

const BASE = '/v1/security/watch'
const item = (id: number): string => `${BASE}/items/${id}`

export const vulnwatchApi = {
  getSummary: (signal?: AbortSignal) => api.get<VulnSummary>(`${BASE}/summary`, { signal }),
  getItems: (signal?: AbortSignal) => api.get<Vulnerability[]>(`${BASE}/items`, { params: { status: 'all' }, signal }),
  getTargets: (signal?: AbortSignal) => api.get<VulnTarget[]>(`${BASE}/targets`, { signal }),
  getRuns: (signal?: AbortSignal) => api.get<VulnRun[]>(`${BASE}/runs`, { signal }),
  acceptRisk: (id: number, update: VulnDecisionUpdate) => api.put<Vulnerability>(`${item(id)}/decision`, update),
  revokeDecision: (id: number) => api.delete<Vulnerability>(`${item(id)}/decision`),
  saveComment: (id: number, comment: string) => api.put<Vulnerability>(`${item(id)}/comment`, { comment }),
  deleteItem: (id: number) => api.delete(item(id)),
  getContext: (signal?: AbortSignal) => api.get<VulnContext>(`${BASE}/context`, { signal }),
  saveContext: (update: VulnContextUpdate) => api.put<VulnContext>(`${BASE}/context`, update),
}
