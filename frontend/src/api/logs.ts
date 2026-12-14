import { api } from './client'
import type { LogDetectionRule } from '../types/generated'
import type { LogEntry, LogHitBucket, LogIngestStatus, LogDetectionRuleInput, LogQuery } from '../types/logs'

export const logsApi = {
  getHostLogs: (hostId: string, params: LogQuery = {}) =>
    api.get<LogEntry[]>(`/v1/hosts/${hostId}/logs`, { params }),
  searchLogs: (params: LogQuery = {}) => api.get<LogEntry[]>('/v1/logs/search', { params }),
  getLogHits: (params: LogQuery = {}) => api.get<LogHitBucket[]>('/v1/logs/hits', { params }),
  getLogDetectionRules: () => api.get<LogDetectionRule[]>('/v1/log-detection-rules'),
  createLogDetectionRule: (rule: LogDetectionRuleInput) => api.post<LogDetectionRule>('/v1/log-detection-rules', rule),
  updateLogDetectionRule: (key: string, rule: LogDetectionRuleInput) =>
    api.put<LogDetectionRule>(`/v1/log-detection-rules/${encodeURIComponent(key)}`, rule),
  deleteLogDetectionRule: (key: string) => api.delete(`/v1/log-detection-rules/${encodeURIComponent(key)}`),
  getLogsStatus: () => api.get<LogIngestStatus>('/v1/logs/status'),
}
