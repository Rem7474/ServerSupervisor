import { api } from '../../api/client'
import type { Vulnerability, VulnContext, VulnContextUpdate, VulnSummary } from '../../types/generated'

const BASE = '/v1/security/watch'

export const vulnwatchApi = {
  getSummary: (signal?: AbortSignal) => api.get<VulnSummary>(`${BASE}/summary`, { signal }),
  getItems: (status: 'active' | 'all', signal?: AbortSignal) =>
    api.get<Vulnerability[]>(`${BASE}/items`, { params: { status }, signal }),
  getContext: (signal?: AbortSignal) => api.get<VulnContext>(`${BASE}/context`, { signal }),
  saveContext: (update: VulnContextUpdate) => api.put<VulnContext>(`${BASE}/context`, update),
}
