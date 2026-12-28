import { computed } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { api } from '../../api/client'
import type { Features } from '../../types/generated'
import { queryClient } from './queryClient'

/** A source of data: a connection, or something the agents report. */
export type Feature = keyof Features

const KEY = ['features'] as const
// Removed at sign-out by the auth store: the answer belongs to an account.
const STORAGE = 'features'

/** The last answer, so that the menu does not change under the pointer on each load. */
function lastKnown(): Features | undefined {
  try {
    return JSON.parse(localStorage.getItem(STORAGE) ?? 'null') ?? undefined
  } catch {
    return undefined
  }
}

export function useFeatures(enabled: () => boolean) {
  const query = useQuery({
    queryKey: KEY,
    queryFn: async ({ signal }) => {
      const data = (await api.get<Features>('/v1/features', { signal })).data
      localStorage.setItem(STORAGE, JSON.stringify(data))
      return data
    },
    initialData: lastKnown,
    initialDataUpdatedAt: 0,
    // A host that starts reporting something shows up without a reload.
    refetchInterval: 60_000,
    enabled: computed(enabled),
  }, queryClient)

  /** False only on an answer that says so: nothing disappears while unknown. */
  const has = (feature: Feature): boolean => query.data.value?.[feature] !== false

  return { has }
}

export const refreshFeatures = (): Promise<void> => queryClient.invalidateQueries({ queryKey: KEY })
