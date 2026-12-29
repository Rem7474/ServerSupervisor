import { useMutation, useQuery } from '@tanstack/vue-query'
import { queryClient } from '../../shared/data/queryClient'
import { mcpApi, type OAuthProof } from './api'

const ACCESS = ['mcp', 'access'] as const

/** The rights shown with the list change on other pages: read again each time. */
export const useAccess = () => useQuery({
  queryKey: ACCESS,
  queryFn: async ({ signal }) => (await mcpApi.access(signal)).data,
  staleTime: 0,
})

export const useRevoke = () => useMutation({
  mutationFn: (id: string) => mcpApi.revoke(id),
  onSuccess: () => queryClient.invalidateQueries({ queryKey: ACCESS }),
})

export const useSetRights = () => useMutation({
  mutationFn: (v: { id: string; scopes: string[]; seenScope: string; proof?: OAuthProof }) =>
    mcpApi.setRights(v.id, v.scopes, v.seenScope, v.proof),
  onSuccess: () => queryClient.invalidateQueries({ queryKey: ACCESS }),
})
