import { useMutation, useQuery } from '@tanstack/vue-query'
import { queryClient } from '../../shared/data/queryClient'
import type { VulnContextUpdate } from '../../types/generated'
import { vulnwatchApi } from './api'

const ALL = ['vulnwatch'] as const
const CONTEXT = [...ALL, 'context'] as const
// The watch writes on its own schedule, with nothing to push it to the page.
const REFRESH_MS = 60_000

export function useSummary() {
  return useQuery({
    queryKey: [...ALL, 'summary'],
    queryFn: async ({ signal }) => (await vulnwatchApi.getSummary(signal)).data,
    refetchInterval: REFRESH_MS,
  })
}

/** The lines still open or to be checked. */
export function useActiveItems() {
  return useQuery({
    queryKey: [...ALL, 'items', 'active'],
    queryFn: async ({ signal }) => (await vulnwatchApi.getItems('active', signal)).data ?? [],
    refetchInterval: REFRESH_MS,
  })
}

export function useRuns() {
  return useQuery({
    queryKey: [...ALL, 'runs'],
    queryFn: async ({ signal }) => (await vulnwatchApi.getRuns(signal)).data ?? [],
    refetchInterval: REFRESH_MS,
  })
}

export function useContextQuery() {
  return useQuery({
    queryKey: CONTEXT,
    queryFn: async ({ signal }) => (await vulnwatchApi.getContext(signal)).data,
    refetchInterval: REFRESH_MS,
  })
}

export function useSaveContext() {
  return useMutation({
    mutationFn: async (update: VulnContextUpdate) => (await vulnwatchApi.saveContext(update)).data,
    onSuccess: (saved) => queryClient.setQueryData(CONTEXT, saved),
  })
}
