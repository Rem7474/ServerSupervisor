import { api } from '../../api/client'
import type { NetworkSnapshot, NetworkTopologyConfig } from '../../types/generated'

export const topologyApi = {
  getSnapshot: (signal?: AbortSignal) => api.get<NetworkSnapshot>('/v1/network', { signal }),
  getConfig: (signal?: AbortSignal) => api.get<NetworkTopologyConfig>('/v1/network/config', { signal }),
  saveConfig: (config: NetworkTopologyConfig) =>
    api.put<{ success: boolean; updated_at: string }>('/v1/network/config', config),
}
