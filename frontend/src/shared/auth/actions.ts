/**
 * The rights the server may grant, named as in server/internal/authz/actions.go
 * (actions.spec.ts compares both lists). What a role holds is never written
 * here: the server sends it with the profile.
 */
export const ACTIONS = [
  'hosts.manage',
  'hosts.permissions',
  'hosts.groups',
  'hosts.agent.update',
  'inventory.agents',
  'docker.run',
  'apt.run',
  'apt.unattended',
  'system.run',
  'tasks.manage',
  'backup.run',
  'exposure.ack',
  'maintenance.manage',
  'maintenance.global',
  'alerts.manage',
  'alerts.incidents',
  'monitoring.manage',
  'npm.manage',
  'network.layout',
  'network.policy',
  'proxmox.connections',
  'proxmox.firewall',
  'proxmox.links',
  'proxmox.nodes',
  'proxmox.guests',
  'ups.manage',
  'ups.command',
  'weblogs.read',
  'weblogs.ban',
  'vulnwatch.read',
  'vulnwatch.manage',
  'commands.read',
  'commands.cancel',
  'audit.read',
  'releases.manage',
  'releases.run',
  'webhooks.manage',
  'runbooks.manage',
  'users.manage',
  'settings.manage',
] as const

export type Action = (typeof ACTIONS)[number]
