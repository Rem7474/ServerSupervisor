import { api } from './client'
import type { LogEntry, LogHitBucket, LogIngestStatus, LogQuery } from '../types/logs'

export const logsApi = {
  getHostLogs: (hostId: string, params: LogQuery = {}) =>
    api.get<LogEntry[]>(`/v1/hosts/${hostId}/logs`, { params }),
  searchLogs: (params: LogQuery = {}) => api.get<LogEntry[]>('/v1/logs/search', { params }),
  getLogHits: (params: LogQuery = {}) => api.get<LogHitBucket[]>('/v1/logs/hits', { params }),
  getLogsStatus: () => api.get<LogIngestStatus>('/v1/logs/status'),
}
