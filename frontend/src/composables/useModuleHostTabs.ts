import { computed, type ComputedRef } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { moduleHostTabs } from '../app/registry'
import { can } from '../shared/auth'
import type { HostCapabilityItem } from '../utils/hostCapabilities'

/**
 * The tabs the modules add to one host, and whether each has something to show
 * there. Called from a component's setup.
 */
export function useModuleHostTabs(hostId: string) {
  return moduleHostTabs.map((tab) => {
    const { key, hasContent, action } = tab
    const allowed = computed(() => !action || can(action, { hostId }))
    const query = hasContent
      ? useQuery({
        queryKey: [key, 'host-tab', hostId],
        queryFn: () => hasContent(hostId),
        staleTime: 0,
        enabled: allowed,
        refetchInterval: 60_000,
      })
      : null
    return {
      ...tab,
      allowed,
      /** undefined while unknown. */
      active: computed(() => (query ? query.data.value : true)),
      // A failed check keeps the tab: it is where the failure can be read.
      listed: computed(() => allowed.value && (query ? (query.data.value ?? query.isError.value) : true)),
    }
  })
}

export type ModuleHostTabs = ReturnType<typeof useModuleHostTabs>

/** The rows of the Capabilities tab for the modules that describe themselves. */
export function useModuleCapabilities(tabs: ModuleHostTabs): ComputedRef<HostCapabilityItem[]> {
  return computed(() => tabs.flatMap(({ key, label, capability, active }) => {
    if (!capability || active.value === undefined) return []
    return [{
      key,
      category: 'modules' as const,
      labelKey: label,
      descriptionKey: capability.descriptionKey,
      hintKey: capability.hintKey,
      configKey: capability.configKey ?? '',
      tabTarget: key,
      status: active.value ? 'enabled' as const : 'disabled' as const,
      diagnostics: [],
    }]
  }))
}
