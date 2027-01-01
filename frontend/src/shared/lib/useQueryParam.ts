import { computed, ref, watch, type WritableComputedRef } from 'vue'
import { useRoute, useRouter, type LocationQueryRaw, type Router } from 'vue-router'

// The address being written: two filters set in a row would otherwise both start
// from the old one, and the first would be lost.
const writing = new WeakMap<Router, LocationQueryRaw>()

/**
 * A filter or a tab kept in the address: it survives a reload, a shared link and
 * a return to the page. `allowed` drops a value typed by hand that means nothing.
 */
export function useQueryParam<T extends string>(name: string, fallback: T, allowed?: readonly T[]): WritableComputedRef<T> {
  const route = useRoute()
  const router = useRouter()
  const { path } = route
  const read = (): T => {
    const value = route.query[name]
    return typeof value === 'string' && (!allowed || allowed.includes(value as T)) ? value as T : fallback
  }

  const current = ref(read())
  // The address changes before the page is left: the next one's is not ours.
  watch(() => route.query[name], () => { if (route.path === path) current.value = read() })

  return computed({
    get: () => current.value as T,
    set: (value) => {
      current.value = value
      // A late write (a debounced search) must not land in the next page's address.
      if (route.path !== path) return
      const query = { ...(writing.get(router) ?? route.query), [name]: value === fallback ? undefined : value }
      writing.set(router, query)
      void Promise.resolve(router.replace({ query, hash: route.hash })).finally(() => {
        if (writing.get(router) === query) writing.delete(router)
      })
    },
  })
}
