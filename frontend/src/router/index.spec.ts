import { describe, it, expect, beforeEach, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'

vi.mock('../views/LoginView.vue', () => ({ default: { template: '<div />' } }))
vi.mock('../views/DashboardView.vue', () => ({ default: { template: '<div />' } }))
vi.mock('../views/SettingsView.vue', () => ({ default: { template: '<div />' } }))
vi.mock('../views/AuditLogsView.vue', () => ({ default: { template: '<div />' } }))
vi.mock('../views/AccountView.vue', () => ({ default: { template: '<div />' } }))

vi.mock('../modules/mcp/views/ConsentView.vue', () => ({ default: { template: '<div />' } }))

import router from './index'
import { signIn } from '../shared/auth/testing'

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

    signIn('viewer')
    await router.push({ path: '/login', query: { redirect: consent, again: '1' } })
    expect(router.currentRoute.value.fullPath).toBe(consent)
    await router.push({ path: '/login', query: { redirect: '//evil.example' } })
    expect(router.currentRoute.value.path).toBe('/')
  })

  it.each(['/connected-apps', '/claude-access'])('leads from %s to the accesses the account may see', async (path) => {
    signIn('admin')
    await router.push(path)
    expect(router.currentRoute.value.fullPath).toBe('/settings?tab=integrations')
    signIn('viewer')
    await router.push(path)
    expect(router.currentRoute.value.fullPath).toBe('/account?tab=api-keys')
  })

  it('says so, at the same address, when a page is not granted', async () => {
    signIn('operator')
    await router.push('/settings?tab=logs')
    expect(router.currentRoute.value.name).toBe('Forbidden')
    expect(router.currentRoute.value.fullPath).toBe('/settings?tab=logs')

    signIn('viewer')
    await router.push('/hosts/new')
    expect(router.currentRoute.value.name).toBe('Forbidden')
  })

  it('allows admins to access /settings', async () => {
    signIn('admin')

    await router.push('/settings')
    expect(router.currentRoute.value.name).toBe('Settings')
  })

  it('has no redirect for retired paths: they are unknown addresses', async () => {
    signIn('admin')
    for (const old of ['/admin/configuration', '/exposure', '/threats', '/network/policy', '/uptime', '/ssl', '/commands', '/notifications']) {
      await router.push(old)
      expect(router.currentRoute.value.name).toBe('NotFound')
    }
  })

  it('opens /audit to operators and administrators only', async () => {
    signIn('viewer')
    await router.push('/audit?tab=commands')
    expect(router.currentRoute.value.name).toBe('Forbidden')

    signIn('operator')
    await router.push('/audit?tab=commands')
    expect(router.currentRoute.value.name).toBe('AuditLogs')

    signIn('admin')
    await router.push('/audit?tab=audit-log')
    expect(router.currentRoute.value.path).toBe('/audit')
  })

  it('keeps the sign-in page out of the app shell, which appears before the next page has loaded', () => {
    expect(router.resolve('/login').meta.standalone).toBe(true)
  })

  it('says that an unknown address leads nowhere instead of showing the dashboard', async () => {
    signIn('admin')
    await router.push('/old/notification/link')
    expect(router.currentRoute.value.name).toBe('NotFound')
    expect(router.currentRoute.value.path).toBe('/old/notification/link')
  })

  it('names the tab after the page, and leaves it alone when only the query moves', async () => {
    signIn('admin')
    await router.push('/audit')
    expect(document.title).toBe('Audit · ServerSupervisor')
    document.title = 'chosen by the page'
    await router.replace('/audit?q=x')
    expect(document.title).toBe('chosen by the page')
  })
})
