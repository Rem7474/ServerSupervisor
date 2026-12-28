import type { Component } from 'vue'
import {
  IconApps, IconLayoutDashboard, IconBell, IconTerminal2,
  IconServer, IconBrandDocker, IconRefresh, IconActivity,
  IconRobot, IconClock, IconPlayerPlay, IconGitBranch,
  IconShield, IconShieldLock, IconShieldCheck, IconRadar, IconFlame, IconChartLine, IconFileText,
  IconStack2, IconServer2, IconBox,
  IconAdjustments, IconSettings, IconUsers, IconClipboardList,
} from '@tabler/icons-vue'
import type { Action } from '../shared/auth'
import type { Feature } from '../shared/data/features'
import type { NavSectionKey } from '../shared/module'
import { moduleNav, placed } from '../app/registry'

export interface NavItem {
  label: string
  to: string
  icon: Component
  /** Right needed to see the entry. */
  action?: Action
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
  action?: Action
  /** Sources of what the screen shows: left out while none is in use. */
  feature?: readonly Feature[]
}

interface NavSectionDef {
  key: NavSectionKey
  icon: Component
  items: NavItemDef[]
}

// Grouped by intent (what the user is trying to do) rather than by role or
// alphabetically — replaces the previous flat navbar + "Plus"/"Admin"
// dropdown split. Every route below already existed; this only changes how
// they're grouped for navigation. An item's action is the one of its route.
// Entries of a module come from its manifest and are placed among these.
//
// Labels are i18n keys resolved by visibleNavSections (locales/{fr,en}/nav.json,
// under `sections.<section.key>.label` / `.items.<item.key>`), not literal text —
// this list is otherwise the same shape it was before i18n.
//
// `feature` follows the configuration: an entry shows once a connection exists
// or a host reports the data. Screens where one creates the objects themselves
// (monitoring, network policy, automation) carry none, or the first object
// could never be created. Neither does the posture, which sums up the policy too.
const navigationSections: NavSectionDef[] = [
  {
    key: 'control',
    icon: IconApps,
    items: [
      { key: 'dashboard', to: '/', icon: IconLayoutDashboard },
      { key: 'alerts', to: '/alerts', icon: IconBell },
    ],
  },
  {
    key: 'fleet',
    icon: IconServer,
    items: [
      { key: 'proxmox', to: '/proxmox', icon: IconServer2, feature: ['proxmox'] },
      { key: 'docker', to: '/docker', icon: IconBrandDocker, feature: ['docker'] },
      { key: 'updates', to: '/apt', icon: IconRefresh, feature: ['apt'] },
    ],
  },
  {
    key: 'observe',
    icon: IconActivity,
    items: [
      { key: 'monitoring', to: '/monitoring', icon: IconActivity },
      { key: 'logs', to: '/logs', icon: IconFileText, feature: ['logs'] },
      { key: 'webStats', to: '/traffic', icon: IconChartLine, action: 'weblogs.read', feature: ['web_logs'] },
    ],
  },
  {
    key: 'security',
    icon: IconShieldLock,
    items: [
      { key: 'posture', to: '/security', icon: IconShield },
      { key: 'exposure', to: '/security/exposure', icon: IconRadar, feature: ['exposure'] },
      { key: 'firewall', to: '/security/firewall', icon: IconFlame, feature: ['proxmox'] },
      { key: 'netpolicy', to: '/security/policy', icon: IconShieldLock },
      { key: 'webThreats', to: '/security/threats', icon: IconShieldCheck, action: 'weblogs.read', feature: ['web_logs'] },
    ],
  },
  {
    key: 'network',
    icon: IconStack2,
    items: [
      { key: 'npm', to: '/npm', icon: IconBox, feature: ['npm'] },
    ],
  },
  {
    key: 'automation',
    icon: IconRobot,
    items: [
      { key: 'commands', to: '/audit?tab=commands', icon: IconTerminal2, action: 'commands.read' },
      { key: 'scheduledTasks', to: '/scheduled-tasks', icon: IconClock },
      { key: 'runbooks', to: '/runbooks', icon: IconPlayerPlay, action: 'runbooks.manage' },
      { key: 'gitAutomation', to: '/git-webhooks', icon: IconGitBranch, action: 'webhooks.manage' },
    ],
  },
  {
    key: 'admin',
    icon: IconAdjustments,
    items: [
      { key: 'settings', to: '/settings', icon: IconSettings, action: 'settings.manage' },
      { key: 'users', to: '/users', icon: IconUsers, action: 'users.manage' },
      { key: 'audit', to: '/audit?tab=audit-log', icon: IconClipboardList, action: 'audit.read' },
    ],
  },
]

export interface SidebarNav {
  primary: NavItem[]
  groups: NavSection[]
}

// Shared by the navbar and the command palette so the two never disagree
// about which destinations an account can see. Returns only sections that
// still have at least one visible item. `t` is vue-i18n's translate function — passed in rather than
// imported so this stays a plain function callers can use inside their own
// reactive computed (its locale-reactivity comes from that computed reading
// t(), not from anything here).
export function visibleNavSections(
  can: (action: Action) => boolean,
  t: (key: string) => string,
  has: (feature: Feature) => boolean = () => true
): NavSection[] {
  return navigationSections
    .map((section) => ({
      key: section.key,
      label: t(`nav.sections.${section.key}.label`),
      icon: section.icon,
      items: placed([
        ...section.items.map(({ key, ...item }, i) => ({
          order: (i + 1) * 10,
          entry: { ...item, label: t(`nav.sections.${section.key}.items.${key}`) },
        })),
        ...moduleNav.filter((item) => item.section === section.key)
          .map(({ order, to, icon, action, feature, label }) => ({ order, entry: { to, icon, action, feature, label: t(label) } })),
      ])
        .filter((item) => (!item.action || can(item.action)) && (!item.feature || item.feature.some(has)))
        .map(({ feature: _, ...item }) => item),
    }))
    .filter((section) => section.items.length > 0)
}

// Sidebar projection built from visibleNavSections so permissions and i18n
// stay single-sourced with CommandPalette: the "control" section (Dashboard,
// Alerts) is promoted as direct 1-click primary links, every other section is
// a group.
export function visibleSidebarNav(
  can: (action: Action) => boolean,
  t: (key: string) => string,
  has: (feature: Feature) => boolean = () => true
): SidebarNav {
  const sections = visibleNavSections(can, t, has)
  return {
    primary: sections.find((section) => section.key === 'control')?.items ?? [],
    groups: sections.filter((section) => section.key !== 'control'),
  }
}
