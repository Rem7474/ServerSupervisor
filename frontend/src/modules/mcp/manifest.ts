import { can } from '../../shared/auth'
import { defineModule } from '../../shared/module'

export default defineModule({
  id: 'mcp',
  routes: [
    // Where the server's notifications lead: to every account's accesses for an
    // administrator, to one's own otherwise.
    {
      path: '/connected-apps',
      alias: '/claude-access',
      redirect: () => (can('settings.manage')
        ? { path: '/settings', query: { tab: 'integrations' } }
        : { path: '/account', query: { tab: 'api-keys' } }),
    },
    // Opened by the client, in a browser window of its own: no menus around the
    // question.
    {
      path: '/oauth/consent',
      name: 'OAuthConsent',
      component: () => import('./views/ConsentView.vue'),
      meta: { requiresAuth: true, standalone: true },
    },
  ],
  settingsSections: [{ tab: 'integrations', order: 40, action: 'settings.manage', component: () => import('./components/MCPAccessCard.vue') }],
  accountSections: [{ tab: 'apiKeys', order: 20, component: () => import('./components/MCPAccountCard.vue') }],
})
