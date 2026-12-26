import { api } from '../../api/client'
import type {
  UPS, UPSCommandRequest, UPSConnection, UPSConnectionRequest, UPSConnectionTest, UPSControls, UPSDetail, UPSEvent, UPSHistory, UPSVariableRequest,
} from '../../types/generated'

const ups = (id: string): string => `/v1/ups/${encodeURIComponent(id)}`
const connection = (id: string): string => `/v1/ups/connections/${encodeURIComponent(id)}`

export const upsApi = {
  list: (signal?: AbortSignal) => api.get<UPS[]>('/v1/ups', { signal }),
  listByHost: (hostId: string, signal?: AbortSignal) => api.get<UPS[]>(`/v1/hosts/${encodeURIComponent(hostId)}/ups`, { signal }),
  get: (id: string, signal?: AbortSignal) => api.get<UPSDetail>(ups(id), { signal }),
  events: (id: string, params: { before?: number; limit: number }, signal?: AbortSignal) =>
    api.get<UPSEvent[]>(`${ups(id)}/events`, { params, signal }),
  history: (id: string, hours: number, signal?: AbortSignal) => api.get<UPSHistory>(`${ups(id)}/history`, { params: { hours }, signal }),
  setHosts: (id: string, hostIds: string[]) => api.put(`${ups(id)}/hosts`, { host_ids: hostIds }),
  controls: (id: string, signal?: AbortSignal) => api.get<UPSControls>(`${ups(id)}/controls`, { signal }),
  runCommand: (id: string, body: UPSCommandRequest) => api.post(`${ups(id)}/commands`, body),
  setVariable: (id: string, body: UPSVariableRequest) => api.put(`${ups(id)}/variables`, body),
  remove: (id: string) => api.delete(ups(id)),
  connections: (signal?: AbortSignal) => api.get<UPSConnection[]>('/v1/ups/connections', { signal }),
  createConnection: (body: UPSConnectionRequest) => api.post<UPSConnection>('/v1/ups/connections', body),
  updateConnection: (id: string, body: UPSConnectionRequest) => api.put<UPSConnection>(connection(id), body),
  deleteConnection: (id: string) => api.delete(connection(id)),
  testNewConnection: (body: UPSConnectionRequest) => api.post<UPSConnectionTest>('/v1/ups/connections/test', body),
  testConnection: (id: string) => api.post<UPSConnectionTest>(`${connection(id)}/test`),
  pollNow: (id: string) => api.post<UPSConnection>(`${connection(id)}/poll-now`),
}
