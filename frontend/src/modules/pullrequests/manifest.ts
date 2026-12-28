import { IconGitPullRequest } from '@tabler/icons-vue'
import { defineModule } from '../../shared/module'

export default defineModule({
  id: 'pullrequests',
  routes: [
    {
      path: '/pull-requests',
      name: 'PullRequests',
      component: () => import('./views/PullRequestsView.vue'),
      meta: { requiresAuth: true, action: 'pullrequests.read' },
    },
  ],
  // Always listed: it is where GitHub gets connected.
  nav: [{
    section: 'automation', label: 'pullrequests.title', to: '/pull-requests', icon: IconGitPullRequest, order: 45,
    action: 'pullrequests.read',
  }],
})
