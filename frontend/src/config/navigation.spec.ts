import { describe, it, expect } from 'vitest'
import { visibleNavSections, visibleSidebarNav } from './navigation'

const passthroughT = (key: string) => key

function authFor(role: 'admin' | 'operator' | 'viewer') {
  return {
    isAdmin: role === 'admin',
    hasPermission: (perm: string) => {
      if (role === 'admin') return true
      if (role === 'operator') return perm === 'view:audit:commands'
      return false
    },
  }
}

describe('visibleNavSections', () => {
  it('disambiguates automation.commands and settings.audit URLs for admins', () => {
    const sections = visibleNavSections(authFor('admin'), passthroughT)
    const automation = sections.find((s) => s.key === 'automation')
    const settings = sections.find((s) => s.key === 'admin')

    expect(automation?.items.map((i) => i.to)).toContain('/audit?tab=commands')
    expect(settings?.items.map((i) => i.to)).toContain('/audit?tab=audit-log')
    expect(settings?.items.map((i) => i.to)).toContain('/settings')
  })

  it('shows only /audit?tab=commands to operators and hides admin settings sections', () => {
    const sections = visibleNavSections(authFor('operator'), passthroughT)
    const allDestinations = sections.flatMap((s) => s.items.map((i) => i.to))

    expect(allDestinations).toContain('/audit?tab=commands')
    expect(allDestinations).not.toContain('/audit?tab=audit-log')
    expect(allDestinations).not.toContain('/settings')
    expect(sections.find((s) => s.key === 'admin')).toBeUndefined()
  })

  it('hides both audit destinations and /settings from viewers', () => {
    const sections = visibleNavSections(authFor('viewer'), passthroughT)
    const allDestinations = sections.flatMap((s) => s.items.map((i) => i.to))

    expect(allDestinations).not.toContain('/audit?tab=commands')
    expect(allDestinations).not.toContain('/audit?tab=audit-log')
    expect(allDestinations).not.toContain('/settings')
  })
})

describe('visibleSidebarNav', () => {
  it('promotes Dashboard and Alerts as primary links and keeps one group per other section', () => {
    const sidebar = visibleSidebarNav(authFor('admin'), passthroughT)

    expect(sidebar.primary.map((i) => i.to)).toEqual(['/', '/alerts'])
    expect(sidebar.groups.map((g) => g.key)).toEqual(['fleet', 'observe', 'security', 'network', 'automation', 'admin'])

    const sectionRoutes = visibleNavSections(authFor('admin'), passthroughT).flatMap((s) => s.items.map((i) => i.to))
    const sidebarRoutes = [...sidebar.primary, ...sidebar.groups.flatMap((g) => g.items)].map((i) => i.to)
    expect(new Set(sidebarRoutes)).toEqual(new Set(sectionRoutes))
  })

  it('groups every security page together', () => {
    const security = visibleSidebarNav(authFor('admin'), passthroughT).groups.find((g) => g.key === 'security')
    expect(security?.items.map((i) => i.to)).toEqual(['/security', '/security/exposure', '/security/firewall', '/security/policy', '/security/threats', '/claude-access'])
  })

  it('limits operators and viewers to the non-admin security pages and keeps Commands operator-only', () => {
    const operatorNav = visibleSidebarNav(authFor('operator'), passthroughT)
    expect(operatorNav.groups.map((g) => g.key)).toEqual(['fleet', 'observe', 'security', 'network', 'automation'])
    expect(operatorNav.groups.find((g) => g.key === 'security')?.items.map((i) => i.to)).toEqual(['/security', '/security/exposure', '/security/firewall', '/security/policy', '/claude-access'])
    expect(operatorNav.groups.find((g) => g.key === 'automation')?.items.map((i) => i.to)).toContain('/audit?tab=commands')

    const viewerNav = visibleSidebarNav(authFor('viewer'), passthroughT)
    expect(viewerNav.groups.find((g) => g.key === 'security')?.items.map((i) => i.to)).toEqual(['/security', '/security/exposure', '/security/firewall', '/security/policy', '/claude-access'])
    expect(viewerNav.groups.find((g) => g.key === 'automation')?.items.map((i) => i.to)).not.toContain('/audit?tab=commands')
  })
})
