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
    // Where GitHub sends the browser back. It adds its parameters to the address,
    // so this one carries none of its own.
    {
      path: '/settings/github',
      redirect: (to) => ({ path: '/settings', query: { tab: 'integrations', ...to.query } }),
    },
  ],
  nav: [{
    section: 'automation', label: 'pullrequests.title', to: '/pull-requests', icon: IconGitPullRequest, order: 45,
    action: 'pullrequests.read', feature: ['pullrequests'],
  }],
  settingsSections: [{
    tab: 'integrations', order: 35, action: 'pullrequests.manage',
    component: () => import('./components/GitHubConnectionsPanel.vue'),
  }],
})
