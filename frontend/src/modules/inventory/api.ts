import { api } from '../../api/client'
import type {
  InventoryAgent, InventoryChangePage, InventoryPage, InventoryTarget, InventoryTokenCreated,
} from '../../types/generated'

export interface InventoryComponentQuery {
  kind?: string
  name?: string
  cursor?: string
  limit?: number
}

export interface InventoryChangeQuery {
  since?: string
  target_id?: string
  kind?: string
  cursor?: string
  limit?: number
}

const agent = (id: string): string => `/v1/inventory/agents/${encodeURIComponent(id)}`
const target = (id: string): string => `/v1/inventory/targets/${encodeURIComponent(id)}`

export const inventoryApi = {
  getInventoryTargets: (signal?: AbortSignal) => api.get<InventoryTarget[]>('/v1/inventory/targets', { signal }),
  getInventoryTarget: (id: string, signal?: AbortSignal) => api.get<InventoryTarget>(target(id), { signal }),
  getInventoryComponents: (id: string, params: InventoryComponentQuery, signal?: AbortSignal) =>
    api.get<InventoryPage>(`${target(id)}/components`, { params, signal }),
  getInventoryChanges: (params: InventoryChangeQuery, signal?: AbortSignal) =>
    api.get<InventoryChangePage>('/v1/inventory/changes', { params, signal }),
  getInventoryAgents: (signal?: AbortSignal) => api.get<InventoryAgent[]>('/v1/inventory/agents', { signal }),
  createInventoryAgent: (name: string) => api.post<InventoryTokenCreated>('/v1/inventory/agents', { name }),
  renewInventoryToken: (id: string) => api.post<InventoryTokenCreated>(`${agent(id)}/token`),
  revokeInventoryToken: (id: string) => api.delete(`${agent(id)}/token`),
  deleteInventoryAgent: (id: string) => api.delete(agent(id)),
}
