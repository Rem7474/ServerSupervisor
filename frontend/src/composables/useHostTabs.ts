import { computed, type Ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { EntityTab } from '../components/EntityTabShell.vue'
import type { HostRecord } from '../types/hostDetail'

interface Options {
  aptStatus: Ref<HostRecord | null>
  containers: Ref<HostRecord[]>
  hostActiveIncidents: Ref<HostRecord[]>
  exposureDomainCount: Ref<number>
  customTasksCount: Ref<number>
  tasksCount: Ref<number>
}

export function useHostTabs(o: Options) {
  const { t } = useI18n()
  // 7 top-level tabs; grouped tabs (services, maintenance, network,
  // automation) render internal `nav-pills` sub-views with per-pill lazy
  // mounting in HostDetailView.vue. `network` and `automation` remain eager at
  // the shell level so HostExposureTab / HostTasksTab / HostCustomTasksTab
  // still emit their badge counts on initial page load, while expensive
  // sub-views (NetworkFlowsTable, HostTimelineTab, HostBackupTab, Systemd,
  // Processes) mount lazily on first visit.
  return computed<EntityTab[]>(() => {
    const securityUpdates = o.aptStatus.value?.security_updates || 0
    const pendingPackages = o.aptStatus.value?.pending_packages || 0
    const totalTasks = o.tasksCount.value + o.customTasksCount.value

    return [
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
      {
        key: 'services',
        label: t('host.servicesTabLabel'),
        badges: o.containers.value.length
          ? [{ value: o.containers.value.length, badgeClass: 'badge bg-secondary-lt text-secondary ms-1' }]
          : [],
      },
      {
        key: 'maintenance',
        label: t('host.maintenanceTabLabel'),
        badges: securityUpdates > 0
          ? [{ value: securityUpdates, badgeClass: 'badge bg-danger-lt text-danger ms-1' }]
          : pendingPackages > 0
            ? [{ value: pendingPackages, badgeClass: 'badge bg-warning-lt text-warning ms-1' }]
            : [],
      },
      {
        key: 'network',
        label: t('host.networkExposureTabLabel'),
        badges: o.exposureDomainCount.value > 0
          ? [{ value: o.exposureDomainCount.value, badgeClass: 'badge bg-secondary-lt text-secondary ms-1' }]
          : [],
      },
      { key: 'logs', label: t('logs.tabLabel'), lazy: true },
      {
        key: 'automation',
        label: t('host.automationTabLabel'),
        badges: totalTasks > 0
          ? [{ value: totalTasks, badgeClass: 'badge bg-secondary-lt text-secondary ms-1' }]
          : [],
      },
    ]
  })
}
