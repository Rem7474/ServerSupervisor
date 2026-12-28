import { useMutation, useQuery } from '@tanstack/vue-query'
import { queryClient } from '../../shared/data/queryClient'
import { mcpApi } from './api'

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
