import { computed, type Ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { EntityTab } from '../components/EntityTabShell.vue'
import type { HostRecord } from '../types/hostDetail'
import type { HostTabVisibility } from '../utils/hostCapabilities'

interface Options {
  aptStatus: Ref<HostRecord | null>
  containers: Ref<HostRecord[]>
  hostActiveIncidents: Ref<HostRecord[]>
  exposureDomainCount: Ref<number>
  customTasksCount: Ref<number>
  tasksCount: Ref<number>
  visibility?: Ref<HostTabVisibility>
  capabilitiesAlertCount?: Ref<number>
}

export function useHostTabs(o: Options) {
  const { t } = useI18n()
  // Contextual top-level tabs: grouped tabs (services, maintenance, network)
  // and logs are shown only when at least one of their underlying capabilities
  // is active on the agent (or before collectors have been reported). The
  // Capabilities tab is always shown so the user can inspect disabled or
  // version-gated collectors at any time.
  return computed<EntityTab[]>(() => {
    const securityUpdates = o.aptStatus.value?.security_updates || 0
    const pendingPackages = o.aptStatus.value?.pending_packages || 0
    const totalTasks = o.tasksCount.value + o.customTasksCount.value
    const vis = o.visibility?.value
    const capAlerts = o.capabilitiesAlertCount?.value ?? 0

    const tabs: EntityTab[] = [
      {
        key: 'overview',
        label: t('host.overviewTabLabel'),
        badges: o.hostActiveIncidents.value.length
          ? [{ value: o.hostActiveIncidents.value.length, badgeClass: 'badge bg-danger-lt text-danger ms-1' }]
          : [],
      },
      {
        key: 'metrics',
        label: t('host.metricsDisksTabLabel'),
      },
    ]

    if (!vis || vis.services) {
      tabs.push({
        key: 'services',
        label: t('host.servicesTabLabel'),
        badges: o.containers.value.length
          ? [{ value: o.containers.value.length, badgeClass: 'badge bg-secondary-lt text-secondary ms-1' }]
          : [],
      })
    }

    if (!vis || vis.maintenance) {
      tabs.push({
        key: 'maintenance',
        label: t('host.maintenanceTabLabel'),
        badges: securityUpdates > 0
          ? [{ value: securityUpdates, badgeClass: 'badge bg-danger-lt text-danger ms-1' }]
          : pendingPackages > 0
            ? [{ value: pendingPackages, badgeClass: 'badge bg-warning-lt text-warning ms-1' }]
            : [],
      })
    }

    tabs.push({ key: 'inventory', label: t('inventory.title'), lazy: true })

    if (!vis || vis.network) {
      tabs.push({
        key: 'network',
        label: t('host.networkExposureTabLabel'),
        badges: o.exposureDomainCount.value > 0
          ? [{ value: o.exposureDomainCount.value, badgeClass: 'badge bg-secondary-lt text-secondary ms-1' }]
          : [],
      })
    }

    if (!vis || vis.logs) {
      tabs.push({ key: 'logs', label: t('logs.tabLabel'), lazy: true })
    }

    tabs.push({
      key: 'automation',
      label: t('host.automationTabLabel'),
      badges: totalTasks > 0
        ? [{ value: totalTasks, badgeClass: 'badge bg-secondary-lt text-secondary ms-1' }]
        : [],
    })

    tabs.push({
      key: 'capabilities',
      label: t('host.capabilitiesTabLabel'),
      badges: capAlerts > 0
        ? [{ value: capAlerts, badgeClass: 'badge bg-warning-lt text-warning ms-1' }]
        : [],
    })

    return tabs
  })
}
