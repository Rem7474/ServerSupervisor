import { describe, it, expect, beforeEach, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'

vi.mock('../views/LoginView.vue', () => ({ default: { template: '<div />' } }))
vi.mock('../views/DashboardView.vue', () => ({ default: { template: '<div />' } }))
vi.mock('../views/SettingsView.vue', () => ({ default: { template: '<div />' } }))
vi.mock('../views/AuditLogsView.vue', () => ({ default: { template: '<div />' } }))
vi.mock('../views/AccountView.vue', () => ({ default: { template: '<div />' } }))

vi.mock('../views/ConsentView.vue', () => ({ default: { template: '<div />' } }))

import router from './index'
import { useAuthStore } from '../stores/auth'

describe('router navigation guards', () => {
  beforeEach(async () => {
    localStorage.clear()
    setActivePinia(createPinia())
    await router.push('/login')
  })

  it('redirects unauthenticated users accessing /settings to /login', async () => {
    await router.push('/settings')
    expect(router.currentRoute.value.path).toBe('/login')
  })

  it('comes back to the consent page after signing in, and to nothing else', async () => {
    const consent = '/oauth/consent?request=abc'
    await router.push(consent)
    expect(router.currentRoute.value.path).toBe('/login')
    expect(router.currentRoute.value.query.redirect).toBe(consent)

    useAuthStore().setAuth({ role: 'viewer', username: 'bob' }, 'bob')
    await router.push({ path: '/login', query: { redirect: consent, again: '1' } })
    expect(router.currentRoute.value.fullPath).toBe(consent)
    await router.push({ path: '/login', query: { redirect: '//evil.example' } })
    expect(router.currentRoute.value.path).toBe('/')
  })

  it('redirects non-admin roles (viewer, operator) away from /settings to /', async () => {
    const auth = useAuthStore()

    auth.setAuth({ role: 'viewer', username: 'bob' }, 'bob')
    await router.push('/settings')
    expect(router.currentRoute.value.path).toBe('/')

    auth.setAuth({ role: 'operator', username: 'carol' }, 'carol')
    await router.push('/settings')
    expect(router.currentRoute.value.path).toBe('/')
  })

  it('allows admins to access /settings', async () => {
    const auth = useAuthStore()
    auth.setAuth({ role: 'admin', username: 'alice' }, 'alice')

    await router.push('/settings')
    expect(router.currentRoute.value.path).toBe('/settings')
  })

  it('has no redirect for retired paths: they fall through to the dashboard', async () => {
    const auth = useAuthStore()
    auth.setAuth({ role: 'admin', username: 'alice' }, 'alice')
    for (const old of ['/admin/configuration', '/exposure', '/threats', '/network/policy', '/uptime', '/ssl', '/commands', '/notifications']) {
      await router.push(old)
      expect(router.currentRoute.value.path).toBe('/')
    }
  })

  it('allows operator and admin on /audit while redirecting viewer to /', async () => {
    const auth = useAuthStore()

    auth.setAuth({ role: 'viewer', username: 'bob' }, 'bob')
    await router.push('/audit?tab=commands')
    expect(router.currentRoute.value.path).toBe('/')

    auth.setAuth({ role: 'operator', username: 'carol' }, 'carol')
    await router.push('/audit?tab=commands')
    expect(router.currentRoute.value.path).toBe('/audit')

    auth.setAuth({ role: 'admin', username: 'alice' }, 'alice')
    await router.push('/audit?tab=audit-log')
    expect(router.currentRoute.value.path).toBe('/audit')
  })
})
