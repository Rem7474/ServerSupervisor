import { queryOptions, useMutation, useQuery } from '@tanstack/vue-query'
import { networkApi } from '../../api/network'
import { queryClient } from '../../shared/data/queryClient'
import { useWebSocket } from '../../composables/useWebSocket'
import type { NetworkSnapshot, NetworkTopologyConfig, WSNetworkSnapshot } from '../../types/generated'
import { topologyApi } from './api'

const ALL = ['topology'] as const

const snapshotQuery = queryOptions({
  queryKey: [...ALL, 'snapshot'],
  queryFn: async ({ signal }): Promise<NetworkSnapshot> => (await topologyApi.getSnapshot(signal)).data,
})
const configQuery = queryOptions({
  queryKey: [...ALL, 'config'],
  queryFn: async ({ signal }): Promise<NetworkTopologyConfig> => (await topologyApi.getConfig(signal)).data,
})
// Asks every Proxmox node for the addresses of its guests: slow, and rarely different.
const inventoryQuery = queryOptions({
  queryKey: [...ALL, 'ip-inventory'],
  queryFn: async () => (await networkApi.getIPInventory()).data,
  staleTime: 5 * 60_000,
})

export const useSnapshot = () => useQuery(snapshotQuery)
export const useMapConfig = () => useQuery(configQuery)
export const useIPInventory = () => useQuery(inventoryQuery)
/** A domain switched on or off elsewhere shows on the map at once, not five minutes later. */
export const refreshProxyDomains = (): Promise<void> => queryClient.invalidateQueries({ queryKey: inventoryQuery.queryKey })

export function useSaveMapConfig() {
  return useMutation({
    mutationFn: async (config: NetworkTopologyConfig) => {
      const { updated_at } = (await topologyApi.saveConfig(config)).data
      return { ...config, updated_at }
    },
    onSuccess: (saved) => { queryClient.setQueryData(configQuery.queryKey, saved) },
  })
}

/** Puts each pushed snapshot in the cache, and reads the map again when somebody saved it. */
export function useTopologyFeed() {
  return useWebSocket<WSNetworkSnapshot>('/api/v1/ws/network', (payload) => {
    if (payload.type !== 'network') return
    queryClient.setQueryData(snapshotQuery.queryKey, {
      hosts: payload.hosts ?? [], containers: payload.containers ?? [], updated_at: payload.updated_at,
    })
    const known = queryClient.getQueryData(configQuery.queryKey)
    if (payload.config && known && payload.config.updated_at !== known.updated_at) {
      void queryClient.invalidateQueries({ queryKey: configQuery.queryKey })
    }
  })
}
