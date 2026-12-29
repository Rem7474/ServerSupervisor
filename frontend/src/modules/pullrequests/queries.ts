import { computed, type Ref } from 'vue'
import { useMutation, useQuery } from '@tanstack/vue-query'
import { refreshFeatures } from '../../shared/data/features'
import { queryClient } from '../../shared/data/queryClient'
import type { GitRepositoryAdd, GitRepositoryChoice } from '../../types/generated'
import { pullRequestsApi } from './api'

const ALL = ['pullrequests'] as const
// GitHub is read on the server's own schedule, faster while a read runs.
const REFRESH_MS = 60_000
const BUSY_MS = 3_000

export const invalidatePullRequests = (): Promise<void> => queryClient.invalidateQueries({ queryKey: ALL })

/** After a change of accounts or repositories, which the menu follows too. */
export async function invalidateConnections(): Promise<void> {
  await Promise.all([invalidatePullRequests(), refreshFeatures()])
}

export function useOverview() {
  return useQuery({
    queryKey: [...ALL, 'overview'],
    queryFn: async ({ signal }) => (await pullRequestsApi.getOverview(signal)).data,
    refetchInterval: (query) => (query.state.data?.refreshing ? BUSY_MS : REFRESH_MS),
  })
}

export function usePulls() {
  return useQuery({
    queryKey: [...ALL, 'items'],
    queryFn: async ({ signal }) => (await pullRequestsApi.getPulls(signal)).data ?? [],
    refetchInterval: REFRESH_MS,
  })
}

export function usePull(id: Readonly<Ref<string>>) {
  return useQuery({
    queryKey: computed(() => [...ALL, 'item', id.value]),
    queryFn: async ({ signal }) => (await pullRequestsApi.getPull(id.value, signal)).data,
    enabled: computed(() => id.value !== ''),
  })
}

/** What an account can read, asked to GitHub each time the choice opens. */
export function useAccountRepositories(id: Readonly<Ref<string>>) {
  return useQuery({
    queryKey: computed(() => [...ALL, 'account', id.value]),
    queryFn: async ({ signal }) => (await pullRequestsApi.getAccountRepositories(id.value, signal)).data ?? [],
    enabled: computed(() => id.value !== ''),
    gcTime: 0,
    refetchOnWindowFocus: false,
    retry: false,
  })
}

export function useRefresh() {
  return useMutation({ mutationFn: () => pullRequestsApi.refresh(), onSettled: invalidatePullRequests })
}

/** The writes on the connections and the repositories. */
export function useConnectionWrites() {
  const onSettled = invalidateConnections
  return {
    select: useMutation({
      mutationFn: ({ id, repositories }: { id: string; repositories: GitRepositoryChoice[] }) =>
        pullRequestsApi.selectRepositories(id, repositories),
      onSettled,
    }),
    add: useMutation({ mutationFn: (add: GitRepositoryAdd) => pullRequestsApi.addRepository(add), onSettled }),
    setToken: useMutation({
      mutationFn: ({ id, token }: { id: string; token: string }) => pullRequestsApi.setToken(id, token),
      onSettled,
    }),
    deleteAccount: useMutation({ mutationFn: (id: string) => pullRequestsApi.deleteAccount(id), onSettled }),
    setVisibility: useMutation({
      mutationFn: ({ id, visible }: { id: string; visible: boolean }) => pullRequestsApi.setVisibility(id, visible),
      onSettled,
    }),
    remove: useMutation({ mutationFn: (id: string) => pullRequestsApi.removeRepository(id), onSettled }),
  }
}
