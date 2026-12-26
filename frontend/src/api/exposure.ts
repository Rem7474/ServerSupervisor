import { api } from './client'
import type { ExposureFinding, ExposureSummary, HostExposureSurface } from '../types/generated'

export interface ExposureFindingQuery {
  severity?: string
  status?: string
  host_id?: string
}

export const exposureApi = {
  getHostExposureSurface: (hostId: string) =>
    api.get<HostExposureSurface>(`/v1/hosts/${hostId}/exposure/surface`),
  getHostExposureFindings: (hostId: string, params: ExposureFindingQuery = {}) =>
    api.get<ExposureFinding[]>(`/v1/hosts/${hostId}/exposure/findings`, { params }),
  getExposureFindings: (params: ExposureFindingQuery = {}) =>
    api.get<ExposureFinding[]>('/v1/exposure/findings', { params }),
  getExposureSummary: () => api.get<ExposureSummary>('/v1/exposure/summary'),
  ackExposureFinding: (id: number, reason: string) =>
    api.post(`/v1/exposure/findings/${id}/ack`, { reason }),
  unackExposureFinding: (id: number) => api.delete(`/v1/exposure/findings/${id}/ack`),
}
