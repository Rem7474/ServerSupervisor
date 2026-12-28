import { computed, toValue, type MaybeRefOrGetter } from 'vue'
import { queryOptions, useInfiniteQuery, useMutation, useQuery } from '@tanstack/vue-query'
import { refreshFeatures } from '../../shared/data/features'
import { useWebSocket } from '../../composables/useWebSocket'
import { queryClient } from '../../shared/data/queryClient'
import type { UPSCommandRequest, UPSConnectionRequest, UPSVariableRequest, WSUPSSnapshot } from '../../types/generated'
import { upsApi } from './api'

const ALL = ['ups'] as const
const LIST = [...ALL, 'list'] as const
/** Backstop for a WebSocket that does not get through. */
const REFRESH_MS = 60_000
export const EVENTS_PAGE = 50

export const upsListQuery = queryOptions({
  queryKey: LIST,
  queryFn: async ({ signal }) => (await upsApi.list(signal)).data ?? [],
})

export const useUPSList = () => useQuery({ ...upsListQuery, refetchInterval: REFRESH_MS })

/** Follows the server's pushes: one arrives each time a UPS changes. */
export function useUPSLive(): void {
  useWebSocket<WSUPSSnapshot>('/api/v1/ws/ups', (payload) => {
    if (payload.type !== 'ups') return
    queryClient.setQueryData(LIST, payload.ups ?? [])
    for (const key of ['detail', 'events', 'host']) void queryClient.invalidateQueries({ queryKey: [...ALL, key] })
  })
}

export function useUPS(id: MaybeRefOrGetter<string>) {
  const upsId = computed(() => toValue(id))
  return useQuery({
    queryKey: [...ALL, 'detail', upsId],
    queryFn: async ({ signal }) => (await upsApi.get(upsId.value, signal)).data,
    refetchInterval: REFRESH_MS,
  })
}

export function useHostUPS(hostId: MaybeRefOrGetter<string>) {
  const host = computed(() => toValue(hostId))
  return useQuery({
    queryKey: [...ALL, 'host', host],
    queryFn: async ({ signal }) => (await upsApi.listByHost(host.value, signal)).data ?? [],
    refetchInterval: REFRESH_MS,
  })
}

export function useUPSHistory(id: MaybeRefOrGetter<string>, hours: MaybeRefOrGetter<number>) {
  const upsId = computed(() => toValue(id))
  const span = computed(() => toValue(hours))
  return useQuery({
    queryKey: [...ALL, 'history', upsId, span],
    queryFn: async ({ signal }) => (await upsApi.history(upsId.value, span.value, signal)).data,
    refetchInterval: REFRESH_MS,
  })
}

export function useUPSEvents(id: MaybeRefOrGetter<string>) {
  const upsId = computed(() => toValue(id))
  return useInfiniteQuery({
    queryKey: [...ALL, 'events', upsId],
    queryFn: async ({ pageParam, signal }) =>
      (await upsApi.events(upsId.value, { before: pageParam || undefined, limit: EVENTS_PAGE }, signal)).data ?? [],
    initialPageParam: 0,
    getNextPageParam: (last) => (last.length < EVENTS_PAGE ? undefined : last[last.length - 1]!.id),
  })
}

export const useConnections = () => useQuery({
  queryKey: [...ALL, 'connections'],
  queryFn: async ({ signal }) => (await upsApi.connections(signal)).data ?? [],
  refetchInterval: REFRESH_MS,
})

const onSuccess = (): Promise<void> => queryClient.invalidateQueries({ queryKey: ALL })
/** A first or a last connection adds or removes the menu entry. */
const onConnectionChange = async (): Promise<void> => {
  await Promise.all([onSuccess(), refreshFeatures()])
}

export function useConnectionWrites() {
  return {
    save: useMutation({
      mutationFn: async ({ id, body }: { id: string | null; body: UPSConnectionRequest }) => {
        const saved = (await (id ? upsApi.updateConnection(id, body) : upsApi.createConnection(body))).data
        // Read at once, so that its UPS show up without waiting for the next poll.
        if (saved.enabled) await upsApi.pollNow(saved.id).catch(() => undefined)
        return saved
      },
      onSuccess: onConnectionChange,
    }),
    remove: useMutation({ mutationFn: (id: string) => upsApi.deleteConnection(id), onSuccess: onConnectionChange }),
    poll: useMutation({ mutationFn: async (id: string) => (await upsApi.pollNow(id)).data, onSuccess }),
    test: useMutation({
      mutationFn: async (body: UPSConnectionRequest) => (await upsApi.testNewConnection(body)).data,
    }),
  }
}

/** Read from upsd itself, so only on demand. */
export function useUPSControls(id: MaybeRefOrGetter<string>) {
  const upsId = computed(() => toValue(id))
  return useQuery({
    queryKey: [...ALL, 'controls', upsId],
    queryFn: async ({ signal }) => (await upsApi.controls(upsId.value, signal)).data,
    staleTime: 0,
    refetchOnWindowFocus: false,
    retry: false,
  })
}

/** Neither is ever sent twice: a request without an answer may have been carried out. */
export function useUPSControlWrites(id: MaybeRefOrGetter<string>) {
  const onSettled = (): Promise<void> => queryClient.invalidateQueries({ queryKey: ALL })
  return {
    command: useMutation({ mutationFn: (body: UPSCommandRequest) => upsApi.runCommand(toValue(id), body), retry: false, onSettled }),
    variable: useMutation({ mutationFn: (body: UPSVariableRequest) => upsApi.setVariable(toValue(id), body), retry: false, onSettled }),
  }
}

export function useUPSWrites() {
  return {
    setHosts: useMutation({ mutationFn: ({ id, hostIds }: { id: string; hostIds: string[] }) => upsApi.setHosts(id, hostIds), onSuccess }),
    remove: useMutation({
      mutationFn: (id: string) => upsApi.remove(id),
      // The page that asks for the deletion must not read the UPS again before it is left.
      onSuccess: () => queryClient.invalidateQueries({ queryKey: LIST }),
    }),
  }
}
