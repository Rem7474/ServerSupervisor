import { IconListDetails } from '@tabler/icons-vue'
import { defineModule } from '../../shared/module'

export default defineModule({
  id: 'inventory',
  routes: [
    {
      path: '/inventory',
      name: 'Inventory',
      component: () => import('./views/InventoryView.vue'),
      meta: { requiresAuth: true },
    },
    {
      path: '/inventory/:id',
      name: 'InventoryTarget',
      component: () => import('./views/InventoryTargetView.vue'),
      meta: { requiresAuth: true },
    },
  ],
  nav: [{ section: 'fleet', label: 'inventory.title', to: '/inventory', icon: IconListDetails, order: 25 }],
  hostTabs: [{ key: 'inventory', label: 'inventory.title', order: 50, component: () => import('./components/HostInventoryTab.vue') }],
  search: { label: 'inventory.title', items: async () => (await import('./search')).searchItems() },
})
