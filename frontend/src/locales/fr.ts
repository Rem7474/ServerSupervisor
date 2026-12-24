/**
 * All of the FR messages in one module.
 *
 * The per-locale barrel is what gives Rollup a single import boundary per
 * language: everything reachable only through `import('./fr')` lands in one
 * chunk instead of one chunk per namespace. Adding a language means adding a
 * sibling file and one line in index.ts's LOADERS.
 */
import account from './fr/account.json'
import alerts from './fr/alerts.json'
import apt from './fr/apt.json'
import auth from './fr/auth.json'
import common from './fr/common.json'
import dashboard from './fr/dashboard.json'
import discovery from './fr/discovery.json'
import docker from './fr/docker.json'
import exposure from './fr/exposure.json'
import firewall from './fr/firewall.json'
import posture from './fr/posture.json'
import logs from './fr/logs.json'
import errors from './fr/errors.json'
import host from './fr/host.json'
import claudeAccess from './fr/claudeAccess.json'
import inventory from './fr/inventory.json'
import monitoring from './fr/monitoring.json'
import nav from './fr/nav.json'
import netpolicy from './fr/netpolicy.json'
import network from './fr/network.json'
import npm from './fr/npm.json'
import proxmox from './fr/proxmox.json'
import runbooks from './fr/runbooks.json'
import scheduledTasks from './fr/scheduledTasks.json'
import security from './fr/security.json'
import settings from './fr/settings.json'
import config from './fr/config.json'
import webhooks from './fr/webhooks.json'

export default {
  account,
  alerts,
  apt,
  auth,
  common,
  config,
  dashboard,
  discovery,
  docker,
  errors,
  exposure,
  firewall,
  posture,
  logs,
  host,
  claudeAccess,
  inventory,
  monitoring,
  nav,
  netpolicy,
  network,
  npm,
  proxmox,
  runbooks,
  scheduledTasks,
  security,
  settings,
  webhooks,
}
