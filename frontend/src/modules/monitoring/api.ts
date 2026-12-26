import { api } from '../../api/client'
import type { SSLCertificate, UptimeBoard } from '../../types/generated'

export const monitoringApi = {
  board: (signal?: AbortSignal) => api.get<UptimeBoard>('/v1/uptime/board', { signal }),
  certificates: (signal?: AbortSignal) => api.get<{ certificates: SSLCertificate[] | null }>('/v1/ssl/certificates', { signal }),
}
