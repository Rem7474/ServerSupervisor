import { describe, it, expect } from 'vitest'
import { visibleNavSections, visibleSidebarNav } from './navigation'
import { accessFor } from '../shared/auth/testing'
import type { Action } from '../shared/auth'
import type { Feature } from '../shared/data/features'

const passthroughT = (key: string) => key

function canAs(role: 'admin' | 'operator' | 'viewer') {
  const { actions } = accessFor(role)
  return (action: Action) => actions.includes(action)
}

describe('visibleNavSections', () => {
  it('disambiguates automation.commands and settings.audit URLs for admins', () => {
    const sections = visibleNavSections(canAs('admin'), passthroughT)
    const automation = sections.find((s) => s.key === 'automation')
    const settings = sections.find((s) => s.key === 'admin')

    expect(automation?.items.map((i) => i.to)).toContain('/audit?tab=commands')
    expect(settings?.items.map((i) => i.to)).toContain('/audit?tab=audit-log')
    expect(settings?.items.map((i) => i.to)).toContain('/settings')
  })

  it('shows only /audit?tab=commands to operators and hides admin settings sections', () => {
    const sections = visibleNavSections(canAs('operator'), passthroughT)
    const allDestinations = sections.flatMap((s) => s.items.map((i) => i.to))

    expect(allDestinations).toContain('/audit?tab=commands')
    expect(allDestinations).not.toContain('/audit?tab=audit-log')
    expect(allDestinations).not.toContain('/settings')
    expect(sections.find((s) => s.key === 'admin')).toBeUndefined()
  })

  it('hides both audit destinations and /settings from viewers', () => {
    const sections = visibleNavSections(canAs('viewer'), passthroughT)
    const allDestinations = sections.flatMap((s) => s.items.map((i) => i.to))

    expect(allDestinations).not.toContain('/audit?tab=commands')
    expect(allDestinations).not.toContain('/audit?tab=audit-log')
    expect(allDestinations).not.toContain('/settings')
  })
})

describe('visibleSidebarNav', () => {
  it('promotes Dashboard and Alerts as primary links and keeps one group per other section', () => {
    const sidebar = visibleSidebarNav(canAs('admin'), passthroughT)

    expect(sidebar.primary.map((i) => i.to)).toEqual(['/', '/alerts'])
    expect(sidebar.groups.map((g) => g.key)).toEqual(['fleet', 'observe', 'security', 'network', 'automation', 'admin'])

    const sectionRoutes = visibleNavSections(canAs('admin'), passthroughT).flatMap((s) => s.items.map((i) => i.to))
    const sidebarRoutes = [...sidebar.primary, ...sidebar.groups.flatMap((g) => g.items)].map((i) => i.to)
    expect(new Set(sidebarRoutes)).toEqual(new Set(sectionRoutes))
  })

  it('groups every security page together', () => {
    const security = visibleSidebarNav(canAs('admin'), passthroughT).groups.find((g) => g.key === 'security')
    expect(security?.items.map((i) => i.to)).toEqual(['/security', '/security/watch', '/security/exposure', '/security/firewall', '/security/policy', '/security/threats'])
  })

  it('limits operators and viewers to the non-admin security pages and keeps Commands operator-only', () => {
    const operatorNav = visibleSidebarNav(canAs('operator'), passthroughT)
    expect(operatorNav.groups.map((g) => g.key)).toEqual(['fleet', 'observe', 'security', 'network', 'automation'])
    expect(operatorNav.groups.find((g) => g.key === 'security')?.items.map((i) => i.to)).toEqual(['/security', '/security/exposure', '/security/firewall', '/security/policy'])
    expect(operatorNav.groups.find((g) => g.key === 'automation')?.items.map((i) => i.to)).toContain('/audit?tab=commands')

    const viewerNav = visibleSidebarNav(canAs('viewer'), passthroughT)
    expect(viewerNav.groups.find((g) => g.key === 'security')?.items.map((i) => i.to)).toEqual(['/security', '/security/exposure', '/security/firewall', '/security/policy'])
    expect(viewerNav.groups.find((g) => g.key === 'automation')?.items.map((i) => i.to)).not.toContain('/audit?tab=commands')
  })
})

describe('menu entries that follow the configuration', () => {
  const menu = (...used: Feature[]) =>
    visibleNavSections(canAs('admin'), passthroughT, (f) => used.includes(f)).flatMap((s) => s.items.map((i) => i.to))

  it('keeps only the screens where one creates things while nothing is in use', () => {
    expect(menu()).toEqual([
      '/', '/alerts', '/inventory', '/monitoring', '/security', '/security/policy',
      '/audit?tab=commands', '/scheduled-tasks', '/runbooks', '/git-webhooks',
      '/settings', '/users', '/audit?tab=audit-log',
    ])
  })

  it.each([
    ['proxmox', ['/proxmox', '/security/firewall', '/network']],
    ['docker', ['/docker', '/network']],
    ['npm', ['/npm', '/network']],
    ['apt', ['/apt']],
    ['ups', ['/ups']],
    ['pullrequests', ['/pull-requests']],
    ['logs', ['/logs']],
    ['web_logs', ['/traffic', '/security/threats']],
    ['exposure', ['/security/exposure']],
  ] as const)('adds its own screens once %s is in use', (feature, screens) => {
    const added = menu(feature).filter((to) => !menu().includes(to))
    expect([...added].sort()).toEqual([...screens].sort())
  })
})
