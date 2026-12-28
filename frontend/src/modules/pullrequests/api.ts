import { api } from '../../api/client'
import type {
  GitConversionResult, GitInstallationResult, GitManifestStart, GitOverview, GitPullRequest, GitPullRequestDetail,
  GitRepositoryAdd, GitRepositoryChoice, GitRepositoryOption,
} from '../../types/generated'

const BASE = '/v1/pull-requests'
const account = (id: string): string => `${BASE}/accounts/${id}`
const repository = (id: string): string => `${BASE}/repositories/${id}`

export const pullRequestsApi = {
  getOverview: (signal?: AbortSignal) => api.get<GitOverview>(`${BASE}/overview`, { signal }),
  getPulls: (signal?: AbortSignal) => api.get<GitPullRequest[]>(`${BASE}/items`, { signal }),
  getPull: (id: string, signal?: AbortSignal) => api.get<GitPullRequestDetail>(`${BASE}/items/${encodeURIComponent(id)}`, { signal }),
  refresh: () => api.post(`${BASE}/refresh`),
  startConnection: () => api.post<GitManifestStart>(`${BASE}/github/manifest`),
  completeConnection: (code: string, state: string) =>
    api.post<GitConversionResult>(`${BASE}/github/conversions`, { code, state }),
  completeInstallation: (installationId: number) =>
    api.post<GitInstallationResult>(`${BASE}/github/installations`, { installation_id: installationId }),
  getAccountRepositories: (id: string, signal?: AbortSignal) =>
    api.get<GitRepositoryOption[]>(`${account(id)}/repositories`, { signal }),
  selectRepositories: (id: string, repositories: GitRepositoryChoice[]) =>
    api.put(`${account(id)}/repositories`, { repositories }),
  setToken: (id: string, token: string) => api.put(`${account(id)}/token`, { token }),
  deleteAccount: (id: string) => api.delete(account(id)),
  addRepository: (add: GitRepositoryAdd) => api.post(`${BASE}/repositories`, add),
  setVisibility: (id: string, visible: boolean) => api.patch(repository(id), { claude_visible: visible }),
  removeRepository: (id: string) => api.delete(repository(id)),
}
