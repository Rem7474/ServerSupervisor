import { defineModule } from '../../shared/module'

export default defineModule({
  id: 'monitoring',
  routes: [
    {
      path: '/monitoring/board',
      name: 'MonitoringBoard',
      component: () => import('./views/MonitoringBoardView.vue'),
      // Without the menus: the whole screen goes to what is monitored.
      meta: { requiresAuth: true, standalone: true },
    },
  ],
})
