import { onScopeDispose, ref, type Ref } from 'vue'

export function useMediaQuery(query: string): Ref<boolean> {
  const list = window.matchMedia(query)
  const matches = ref(list.matches)
  const update = (event: { matches: boolean }) => { matches.value = event.matches }
  list.addEventListener?.('change', update)
  onScopeDispose(() => list.removeEventListener?.('change', update))
  return matches
}
