import { computed, toValue, type MaybeRefOrGetter } from 'vue'
import { keepPreviousData, queryOptions, useInfiniteQuery, useMutation, useQuery } from '@tanstack/vue-query'
import { queryClient } from '../../shared/data/queryClient'
import dayjs from '../../utils/dayjs'
import { inventoryApi } from './api'

const ALL = ['inventory'] as const
const CHANGES_PAGE = 200

export const targetsQuery = queryOptions({
  queryKey: [...ALL, 'targets'],
  queryFn: async ({ signal }) => (await inventoryApi.getInventoryTargets(signal)).data ?? [],
})

/** Every machine; read again every `refreshSec` seconds while it is not 0. */
export function useTargets(refreshSec: MaybeRefOrGetter<number> = 0) {
  return useQuery({ ...targetsQuery, refetchInterval: computed(() => toValue(refreshSec) * 1000 || false) })
}

export function useTarget(id: MaybeRefOrGetter<string>) {
  return useQuery(computed(() => {
    const targetId = toValue(id)
    return queryOptions({
      queryKey: [...ALL, 'target', targetId],
      queryFn: async ({ signal }) => (await inventoryApi.getInventoryTarget(targetId, signal)).data,
    })
  }))
}

interface ComponentFilters {
  kind: string
  name: string
}

export function useComponents(id: MaybeRefOrGetter<string>, filters: MaybeRefOrGetter<ComponentFilters>) {
  const targetId = computed(() => toValue(id))
  const wanted = computed(() => toValue(filters))
  return useInfiniteQuery({
    queryKey: [...ALL, 'components', targetId, wanted],
    queryFn: async ({ pageParam, signal }) => {
      const { kind, name } = wanted.value
      return (await inventoryApi.getInventoryComponents(targetId.value, {
        kind: kind || undefined, name: name || undefined, cursor: pageParam || undefined,
      }, signal)).data
    },
    initialPageParam: '',
    getNextPageParam: (last) => last.next_cursor || undefined,
    // Another filter keeps the rows until its answer; another machine does not.
    placeholderData: (previous, query) => (query?.queryKey[2] === targetId.value ? previous : undefined),
  })
}

interface ChangeFilters {
  days: number
  targetId: string
  kind: string
}

export function useChanges(filters: MaybeRefOrGetter<ChangeFilters>) {
  const wanted = computed(() => toValue(filters))
  return useInfiniteQuery({
    queryKey: [...ALL, 'changes', wanted],
    queryFn: async ({ pageParam, signal }) => {
      const { days, targetId, kind } = wanted.value
      return (await inventoryApi.getInventoryChanges({
        since: dayjs().subtract(days, 'day').toISOString(),
        target_id: targetId || undefined, kind: kind || undefined, cursor: pageParam || undefined, limit: CHANGES_PAGE,
      }, signal)).data
    },
    initialPageParam: '',
    getNextPageParam: (last) => last.next_cursor || undefined,
    placeholderData: keepPreviousData,
  })
}

export function useAgents() {
  return useQuery({
    queryKey: [...ALL, 'agents'],
    queryFn: async ({ signal }) => (await inventoryApi.getInventoryAgents(signal)).data ?? [],
  })
}

/** Writes on the machines allowed to send their inventory. Every reading may change with them. */
export function useAgentWrites() {
  const onSuccess = (): Promise<void> => queryClient.invalidateQueries({ queryKey: ALL })
  return {
    create: useMutation({ mutationFn: async (name: string) => (await inventoryApi.createInventoryAgent(name)).data.token, onSuccess }),
    renew: useMutation({ mutationFn: async (id: string) => (await inventoryApi.renewInventoryToken(id)).data.token, onSuccess }),
    revoke: useMutation({ mutationFn: (id: string) => inventoryApi.revokeInventoryToken(id), onSuccess }),
    remove: useMutation({ mutationFn: (id: string) => inventoryApi.deleteInventoryAgent(id), onSuccess }),
  }
}
