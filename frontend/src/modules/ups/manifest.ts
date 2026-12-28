import { IconBatteryCharging } from '@tabler/icons-vue'
import { defineModule } from '../../shared/module'

export default defineModule({
  id: 'ups',
  routes: [
    { path: '/ups', name: 'UPSList', component: () => import('./views/UPSListView.vue'), meta: { requiresAuth: true } },
    { path: '/ups/:id', name: 'UPS', component: () => import('./views/UPSDetailView.vue'), meta: { requiresAuth: true } },
  ],
  nav: [{ section: 'fleet', label: 'ups.title', to: '/ups', icon: IconBatteryCharging, order: 35, feature: ['ups'] }],
  hostTabs: [{
    key: 'ups',
    label: 'ups.hostTab',
    order: 55,
    component: () => import('./components/HostUPSTab.vue'),
    hasContent: async (hostId) => ((await (await import('./api')).upsApi.listByHost(hostId)).data ?? []).length > 0,
    capability: { descriptionKey: 'ups.capabilityDesc', hintKey: 'ups.hostNoneHint' },
  }],
  settingsSections: [{ tab: 'integrations', order: 25, action: 'ups.manage', component: () => import('./components/UPSConnectionsPanel.vue') }],
  search: { label: 'ups.title', items: async () => (await import('./search')).searchItems() },
})
