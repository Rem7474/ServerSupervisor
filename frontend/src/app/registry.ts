import { defineAsyncComponent, type Component } from 'vue'
import { manifests } from './manifests'

const loaded = <T extends { component: () => Promise<{ default: Component }> }>(part: T) =>
  ({ ...part, component: defineAsyncComponent(async () => (await part.component()).default) })

/** What the modules add to each part of the shell, which knows none of them by name. */
export const moduleRoutes = manifests.flatMap((m) => m.routes ?? [])
export const moduleNav = manifests.flatMap((m) => m.nav ?? [])
export const moduleHostTabs = manifests.flatMap((m) => m.hostTabs ?? []).map(loaded)
export const moduleSettingsSections = manifests.flatMap((m) =>
  (m.settingsSections ?? []).map((section) => ({ key: m.id, ...loaded(section) })))
export const moduleAccountSections = manifests.flatMap((m) =>
  (m.accountSections ?? []).map((section) => ({ key: m.id, ...loaded(section) })))
export const moduleSearches = manifests.flatMap((m) => (m.search ? [{ id: m.id, ...m.search }] : []))

/** Merges entries that have a place with those of the modules. */
export function placed<T>(entries: readonly { order: number; entry: T }[]): T[] {
  return [...entries].sort((a, b) => a.order - b.order).map((x) => x.entry)
}
