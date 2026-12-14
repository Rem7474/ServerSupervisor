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
  it('disambiguates control.commands and settings.audit URLs for admins', () => {
    const sections = visibleNavSections(authFor('admin'), passthroughT)
    const control = sections.find((s) => s.key === 'control')
    const settings = sections.find((s) => s.key === 'settings')

    expect(control?.items.map((i) => i.to)).toContain('/audit?tab=commands')
    expect(settings?.items.map((i) => i.to)).toContain('/audit?tab=audit-log')
    expect(settings?.items.map((i) => i.to)).toContain('/settings')
  })

  it('shows only /audit?tab=commands to operators and hides admin settings sections', () => {
    const sections = visibleNavSections(authFor('operator'), passthroughT)
    const allDestinations = sections.flatMap((s) => s.items.map((i) => i.to))

    expect(allDestinations).toContain('/audit?tab=commands')
    expect(allDestinations).not.toContain('/audit?tab=audit-log')
    expect(allDestinations).not.toContain('/settings')
    expect(sections.find((s) => s.key === 'settings')).toBeUndefined()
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
  it('promotes Dashboard and Alerts as primary 1-click links and groups the rest into 4 intent sections for admins', () => {
    const sidebar = visibleSidebarNav(authFor('admin'), passthroughT)

    expect(sidebar.primary.map((i) => i.to)).toEqual(['/', '/alerts'])
    expect(sidebar.groups.map((g) => g.key)).toEqual(['hosts', 'automation', 'infrastructure', 'securityAdmin'])

    // Every route in visibleNavSections must be reachable in the sidebar
    const sectionRoutes = visibleNavSections(authFor('admin'), passthroughT).flatMap((s) => s.items.map((i) => i.to))
    const sidebarRoutes = [...sidebar.primary, ...sidebar.groups.flatMap((g) => g.items)].map((i) => i.to)
    expect(new Set(sidebarRoutes)).toEqual(new Set(sectionRoutes))
  })

  it('limits Security & Admin to Exposure for operators and viewers while keeping Commands operator-only', () => {
    const operatorNav = visibleSidebarNav(authFor('operator'), passthroughT)
    expect(operatorNav.groups.map((g) => g.key)).toEqual(['hosts', 'automation', 'infrastructure', 'securityAdmin'])
    expect(operatorNav.groups.find((g) => g.key === 'securityAdmin')?.items.map((i) => i.to)).toEqual(['/exposure'])
    expect(operatorNav.groups.find((g) => g.key === 'hosts')?.items.map((i) => i.to)).toContain('/audit?tab=commands')

    const viewerNav = visibleSidebarNav(authFor('viewer'), passthroughT)
    expect(viewerNav.groups.map((g) => g.key)).toEqual(['hosts', 'automation', 'infrastructure', 'securityAdmin'])
    expect(viewerNav.groups.find((g) => g.key === 'securityAdmin')?.items.map((i) => i.to)).toEqual(['/exposure'])
    expect(viewerNav.groups.find((g) => g.key === 'hosts')?.items.map((i) => i.to)).not.toContain('/audit?tab=commands')
  })
})
