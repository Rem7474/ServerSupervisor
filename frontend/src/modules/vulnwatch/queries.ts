import { computed } from 'vue'
import { queryOptions, useMutation, useQuery } from '@tanstack/vue-query'
import { can } from '../../shared/auth'
import { queryClient } from '../../shared/data/queryClient'
import type { VulnContextUpdate, VulnDecisionUpdate } from '../../types/generated'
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

/** Every line, closed and accepted ones included: the filters and the detail pick from it. */
export const itemsQuery = queryOptions({
  queryKey: [...ALL, 'items'],
  queryFn: async ({ signal }) => (await vulnwatchApi.getItems(signal)).data ?? [],
})

export function useItems() {
  return useQuery({ ...itemsQuery, refetchInterval: REFRESH_MS })
}

/** The active lines counted per machine, for the screens of other modules: not read without the right. */
export function useTargets() {
  return useQuery({
    queryKey: [...ALL, 'targets'],
    queryFn: async ({ signal }) => (await vulnwatchApi.getTargets(signal)).data ?? [],
    enabled: computed(() => can('vulnwatch.read')),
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

/** The owner's writes on a line. A refused one reads again too: the line shown was stale. */
export function useItemWrites() {
  const onSettled = (): Promise<void> => queryClient.invalidateQueries({ queryKey: ALL })
  return {
    accept: useMutation({
      mutationFn: ({ id, update }: { id: number; update: VulnDecisionUpdate }) => vulnwatchApi.acceptRisk(id, update),
      onSettled,
    }),
    revoke: useMutation({ mutationFn: (id: number) => vulnwatchApi.revokeDecision(id), onSettled }),
    comment: useMutation({
      mutationFn: ({ id, text }: { id: number; text: string }) => vulnwatchApi.saveComment(id, text),
      onSettled,
    }),
    // Not awaited: the detail closes before the line leaves the list.
    remove: useMutation({ mutationFn: (id: number) => vulnwatchApi.deleteItem(id), onSettled: () => { void onSettled() } }),
  }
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
