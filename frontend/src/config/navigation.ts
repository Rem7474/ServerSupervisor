import type { Component } from 'vue'
import {
  IconApps, IconLayoutDashboard, IconBell, IconTerminal2,
  IconServer, IconBrandDocker, IconRefresh, IconActivity,
  IconRobot, IconClock, IconPlayerPlay, IconGitBranch,
  IconShieldLock, IconShieldCheck, IconRadar, IconChartLine, IconFileText,
  IconStack2, IconServer2, IconTopologyStar3, IconBox,
  IconAdjustments, IconSettings, IconUsers, IconClipboardList,
} from '@tabler/icons-vue'

export interface NavItem {
  label: string
  to: string
  icon: Component
  adminOnly?: boolean
  // Permission string checked via auth.hasPermission (see stores/auth.ts's
  // ROLE_PERMISSIONS) — for items visible to operator+admin but not viewer,
  // where adminOnly's admin-vs-everyone-else split is too coarse.
  requiresPermission?: string
}

export interface NavSection {
  key: string
  label: string
  icon: Component
  items: NavItem[]
}

interface NavItemDef {
  key: string
  to: string
  icon: Component
  adminOnly?: boolean
  requiresPermission?: string
}

interface NavSectionDef {
  key: string
  icon: Component
  items: NavItemDef[]
}

// Grouped by intent (what the user is trying to do) rather than by role or
// alphabetically — replaces the previous flat navbar + "Plus"/"Admin"
// dropdown split. Every route below already existed; this only changes how
// they're grouped for navigation. adminOnly mirrors each item's exact
// pre-existing visibility (either the route's own requiresAdmin, or the
// v-if the old navbar had on it) — not a new permission decision.
//
// Labels are i18n keys resolved by visibleNavSections (locales/{fr,en}/nav.json,
// under `sections.<section.key>.label` / `.items.<item.key>`), not literal text —
// this list is otherwise the same shape it was before i18n.
const navigationSections: NavSectionDef[] = [
  {
    key: 'control',
    icon: IconApps,
    items: [
      { key: 'dashboard', to: '/', icon: IconLayoutDashboard },
      { key: 'alerts', to: '/alerts', icon: IconBell },
      { key: 'commands', to: '/audit?tab=commands', icon: IconTerminal2, requiresPermission: 'view:audit:commands' },
    ],
  },
  {
    key: 'hosts',
    icon: IconServer,
    items: [
      { key: 'docker', to: '/docker', icon: IconBrandDocker },
      { key: 'updates', to: '/apt', icon: IconRefresh },
      { key: 'monitoring', to: '/monitoring', icon: IconActivity },
      { key: 'logs', to: '/logs', icon: IconFileText },
    ],
  },
  {
    key: 'automation',
    icon: IconRobot,
    items: [
      { key: 'scheduledTasks', to: '/scheduled-tasks', icon: IconClock },
      { key: 'runbooks', to: '/runbooks', icon: IconPlayerPlay, adminOnly: true },
      { key: 'gitAutomation', to: '/git-webhooks', icon: IconGitBranch, adminOnly: true },
    ],
  },
  {
    key: 'security',
    icon: IconShieldLock,
    items: [
      { key: 'exposure', to: '/exposure', icon: IconRadar },
      { key: 'webThreats', to: '/threats', icon: IconShieldCheck, adminOnly: true },
      { key: 'webStats', to: '/traffic', icon: IconChartLine, adminOnly: true },
    ],
  },
  {
    key: 'infrastructure',
    icon: IconStack2,
    items: [
      { key: 'proxmox', to: '/proxmox', icon: IconServer2 },
      { key: 'network', to: '/network', icon: IconTopologyStar3 },
      { key: 'netpolicy', to: '/network/policy', icon: IconShieldLock },
      { key: 'npm', to: '/npm', icon: IconBox },
    ],
  },
  {
    key: 'settings',
    icon: IconAdjustments,
    items: [
      { key: 'settings', to: '/settings', icon: IconSettings, adminOnly: true },
      { key: 'users', to: '/users', icon: IconUsers, adminOnly: true },
      { key: 'audit', to: '/audit?tab=audit-log', icon: IconClipboardList, adminOnly: true },
    ],
  },
]

export interface SidebarNav {
  primary: NavItem[]
  groups: NavSection[]
}

// Shared by the navbar and the command palette so the two never disagree
// about which destinations a given role can see. Returns only sections that
// still have at least one visible item (Security/Settings are 100%
// adminOnly today, so a viewer/operator gets 4 sections, not 6 with two
// dead-ends). `t` is vue-i18n's translate function — passed in rather than
// imported so this stays a plain function callers can use inside their own
// reactive computed (its locale-reactivity comes from that computed reading
// t(), not from anything here).
export function visibleNavSections(
  auth: { isAdmin: boolean; hasPermission: (permission: string) => boolean },
  t: (key: string) => string
): NavSection[] {
  return navigationSections
    .map((section) => ({
      key: section.key,
      label: t(`nav.sections.${section.key}.label`),
      icon: section.icon,
      items: section.items
        .filter((item) =>
          (!item.adminOnly || auth.isAdmin) &&
          (!item.requiresPermission || auth.hasPermission(item.requiresPermission))
        )
        .map((item) => ({
          label: t(`nav.sections.${section.key}.items.${item.key}`),
          to: item.to,
          icon: item.icon,
          adminOnly: item.adminOnly,
          requiresPermission: item.requiresPermission,
        })),
    }))
    .filter((section) => section.items.length > 0)
}

// Sidebar projection built from visibleNavSections so permissions and i18n
// stay single-sourced with CommandPalette:
// - Dashboard (/) and Alerts (/alerts) are promoted as direct 1-click primary links.
// - Remaining routes are grouped into 4 clear intent sections (Hosts, Automation,
//   Infrastructure, Security & Admin) so every destination is reachable in 1 click.
const PRIMARY_DESTINATIONS = new Set(['/', '/alerts'])

export function visibleSidebarNav(
  auth: { isAdmin: boolean; hasPermission: (permission: string) => boolean },
  t: (key: string) => string
): SidebarNav {
  const sections = visibleNavSections(auth, t)
  const byKey = new Map(sections.map((section) => [section.key, section]))

  const control = byKey.get('control')
  const primary = (control?.items ?? []).filter((item) => PRIMARY_DESTINATIONS.has(item.to))
  const extraControlItems = (control?.items ?? []).filter((item) => !PRIMARY_DESTINATIONS.has(item.to))

  const groups: NavSection[] = []

  const hosts = byKey.get('hosts')
  const hostItems = [...(hosts?.items ?? []), ...extraControlItems]
  if (hostItems.length > 0) {
    groups.push({
      key: 'hosts',
      label: hosts?.label ?? t('nav.sections.hosts.label'),
      icon: hosts?.icon ?? IconServer,
      items: hostItems,
    })
  }

  const automation = byKey.get('automation')
  if (automation) {
    groups.push(automation)
  }

  const infrastructure = byKey.get('infrastructure')
  if (infrastructure) {
    groups.push(infrastructure)
  }

  const security = byKey.get('security')
  const settings = byKey.get('settings')
  const securityAdminItems = [...(security?.items ?? []), ...(settings?.items ?? [])]
  if (securityAdminItems.length > 0) {
    groups.push({
      key: 'securityAdmin',
      label: t('nav.sidebar.securityAdmin'),
      icon: IconShieldLock,
      items: securityAdminItems,
    })
  }

  return { primary, groups }
}
