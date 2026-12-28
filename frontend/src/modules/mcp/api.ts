import { api } from '../../api/client'
import type { OAuthAccess, OAuthConsentRequest } from '../../types/generated'

export interface OAuthRedirect {
  redirect_to: string
}

export type OAuthProof = { code: string } | { session_token: string; credential: Record<string, unknown> }

const grant = (id: string): string => `/v1/oauth/grants/${encodeURIComponent(id)}`
const request = (id: string): string => `/v1/oauth/requests/${encodeURIComponent(id)}`

export const mcpApi = {
  access: (signal?: AbortSignal) => api.get<OAuthAccess>('/v1/oauth/grants', { signal }),
  revoke: (id: string) => api.delete(grant(id)),
  setRights: (id: string, scopes: string[], seenScope: string, proof?: OAuthProof) =>
    api.put(`${grant(id)}/scopes`, { ...proof, scopes, seen_scope: seenScope }),
  beginRightsWebAuthn: (id: string) => api.post<{ options: unknown; session_token: string }>(`${grant(id)}/webauthn`),
  consentRequest: (id: string, signal?: AbortSignal) => api.get<OAuthConsentRequest>(request(id), { signal }),
  beginWebAuthn: (id: string) => api.post<{ options: unknown; session_token: string }>(`${request(id)}/webauthn`),
  approve: (id: string, scopes: string[], proof: OAuthProof) =>
    api.post<OAuthRedirect>(`${request(id)}/approve`, { ...proof, scopes }),
  deny: (id: string) => api.post<OAuthRedirect>(`${request(id)}/deny`),
}
