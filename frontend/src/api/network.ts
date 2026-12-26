import { api } from './client'
import type { NetworkIPInventory } from '../types/network'

export const networkApi = {
  getIPInventory: () => api.get<NetworkIPInventory>('/v1/network/ip-inventory'),
}
