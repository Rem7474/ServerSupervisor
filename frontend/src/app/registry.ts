import { defineAsyncComponent } from 'vue'
import { manifests } from './manifests'

/** What the modules add to each part of the shell, which knows none of them by name. */
export const moduleRoutes = manifests.flatMap((m) => m.routes ?? [])
export const moduleNav = manifests.flatMap((m) => m.nav ?? [])
export const moduleHostTabs = manifests.flatMap((m) => m.hostTabs ?? [])
  .map((tab) => ({ ...tab, component: defineAsyncComponent(async () => (await tab.component()).default) }))
export const moduleSearches = manifests.flatMap((m) => (m.search ? [{ id: m.id, ...m.search }] : []))

/** Merges entries that have a place with those of the modules. */
export function placed<T>(entries: readonly { order: number; entry: T }[]): T[] {
  return [...entries].sort((a, b) => a.order - b.order).map((x) => x.entry)
}
