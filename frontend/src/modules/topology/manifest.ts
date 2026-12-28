import { IconTopologyStar3 } from '@tabler/icons-vue'
import { defineModule } from '../../shared/module'

export default defineModule({
  id: 'topology',
  routes: [
    {
      path: '/network',
      name: 'Network',
      component: () => import('./views/TopologyView.vue'),
      meta: { requiresAuth: true },
    },
  ],
  nav: [{
    section: 'network', label: 'topology.title', to: '/network', icon: IconTopologyStar3, order: 5,
    feature: ['docker', 'proxmox', 'npm'],
  }],
})
