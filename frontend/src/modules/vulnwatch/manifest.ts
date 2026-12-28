import { IconShieldSearch } from '@tabler/icons-vue'
import { defineModule } from '../../shared/module'

export default defineModule({
  id: 'vulnwatch',
  routes: [
    {
      path: '/security/watch',
      name: 'VulnWatch',
      component: () => import('./views/VulnWatchView.vue'),
      meta: { requiresAuth: true, action: 'vulnwatch.read' },
    },
  ],
  nav: [{
    section: 'security', label: 'vulnwatch.title', to: '/security/watch', icon: IconShieldSearch, order: 15,
    action: 'vulnwatch.read', feature: ['vulnwatch'],
  }],
  hostTabs: [{
    key: 'vulnerabilities',
    label: 'vulnwatch.tabVulnerabilities',
    order: 55,
    action: 'vulnwatch.read',
    component: () => import('./components/HostVulnTab.vue'),
    hasContent: async (hostId) => ((await (await import('./api')).vulnwatchApi.getTargets()).data ?? []).some((t) => t.id === hostId),
  }],
  search: { label: 'vulnwatch.title', items: async () => (await import('./search')).searchItems() },
})
