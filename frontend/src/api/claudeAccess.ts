import { api } from './client'
import type { OAuthAccess, OAuthConsentRequest } from '../types/generated'

export interface OAuthRedirect {
  redirect_to: string
}

export type OAuthProof = { code: string } | { session_token: string; credential: Record<string, unknown> }

const request = (id: string): string => `/v1/oauth/requests/${encodeURIComponent(id)}`

export const claudeAccessApi = {
  getClaudeAccess: (signal?: AbortSignal) => api.get<OAuthAccess>('/v1/oauth/grants', { signal }),
  revokeClaudeAccess: (id: string) => api.delete(`/v1/oauth/grants/${encodeURIComponent(id)}`),
  getConsentRequest: (id: string, signal?: AbortSignal) => api.get<OAuthConsentRequest>(request(id), { signal }),
  beginConsentWebAuthn: (id: string) => api.post<{ options: unknown; session_token: string }>(`${request(id)}/webauthn`),
  approveConsent: (id: string, proof: OAuthProof) => api.post<OAuthRedirect>(`${request(id)}/approve`, proof),
  denyConsent: (id: string) => api.post<OAuthRedirect>(`${request(id)}/deny`),
  setUserClaudeAccess: (id: string, allowed: boolean) => api.put(`/v1/users/${id}/mcp-access`, { allowed }),
}
