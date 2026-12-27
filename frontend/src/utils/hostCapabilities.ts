import type { Action } from '../shared/auth'
import type { DiagnosticIssue } from '../types/host'

export type CapabilityStatus = 'enabled' | 'warning' | 'error' | 'disabled' | 'unavailable'
export type CapabilityCategory = 'system' | 'services' | 'maintenance' | 'network' | 'discovery' | 'modules'

export interface CapabilityDefinition {
  key: string
  category: CapabilityCategory
  labelKey: string
  descriptionKey: string
  /** How to put it to use, shown while it is not. */
  hintKey?: string
  /** agent.yaml key that controls this capability, or '' if built-in / always-on. */
  configKey: string
  /** First agent release (semver) that introduced this capability. */
  minVersion?: string
  /** HostDetailView tab/sub-tab key to jump to when enabled. */
  tabTarget?: string
  /** Screen outside the host page that shows the data, opened on this host. */
  link?: { path: string; action: Action }
  /** File declaring this capability when it is not an agent.yaml key. */
  configFile?: string
  /** Diagnostic collector keys that map to this capability (defaults to [key]). */
  diagnosticKeys?: string[]
}

export interface HostCapabilityItem extends CapabilityDefinition {
  status: CapabilityStatus
  diagnostics: DiagnosticIssue[]
}

function defineCapability(
  key: string,
  category: CapabilityCategory,
  i18nStem: string,
  configKey: string,
  extra?: Pick<CapabilityDefinition, 'minVersion' | 'tabTarget' | 'diagnosticKeys' | 'link' | 'configFile' | 'hintKey'>,
): CapabilityDefinition {
  return {
    key,
    category,
    labelKey: `host.cap${i18nStem}Label`,
    descriptionKey: `host.cap${i18nStem}Desc`,
    configKey,
    ...extra,
  }
}

export const HOST_CAPABILITIES: readonly CapabilityDefinition[] = [
  defineCapability('cpu_temp', 'system', 'CpuTemp', 'collect_cpu_temperature', {
    tabTarget: 'metrics',
    diagnosticKeys: ['cpu_temperature', 'cpu_temp'],
  }),
  defineCapability('smart', 'system', 'Smart', 'collect_smart', { tabTarget: 'metrics' }),
  defineCapability('docker', 'services', 'Docker', 'collect_docker', {
    tabTarget: 'docker',
  }),
  defineCapability('docker_logs', 'services', 'DockerLogs', 'collect_docker_logs', { tabTarget: 'logs' }),
  defineCapability('systemd', 'services', 'Systemd', '', { tabTarget: 'systeme' }),
  defineCapability('journal', 'services', 'Journal', 'collect_journal_stream', {
    tabTarget: 'logs',
    diagnosticKeys: ['journal', 'journal_stream'],
  }),
  defineCapability('custom_tasks', 'maintenance', 'CustomTasks', '', {
    tabTarget: 'taches-personnalisees',
    configFile: '/etc/serversupervisor/tasks.yaml',
    hintKey: 'host.capCustomTasksHint',
  }),
  defineCapability('apt', 'maintenance', 'Apt', 'collect_apt', { tabTarget: 'apt' }),
  defineCapability('restic', 'maintenance', 'Restic', 'collect_restic', {
    minVersion: '10.0.0',
    tabTarget: 'backup',
  }),
  defineCapability('network_flows', 'network', 'NetworkFlows', 'collect_network_flows', {
    minVersion: '10.4.0',
    tabTarget: 'reseau-flux',
  }),
  defineCapability('network_flows_l7', 'network', 'NetworkFlowsL7', 'network_flows_l7_capture', {
    tabTarget: 'reseau-flux',
  }),
  defineCapability('exposure', 'network', 'Exposure', 'collect_exposure', {
    minVersion: '12.3.0',
    tabTarget: 'exposition',
  }),
  defineCapability('web_logs', 'network', 'WebLogs', 'collect_web_logs', {
    link: { path: '/traffic', action: 'weblogs.read' },
  }),
  defineCapability('crowdsec', 'network', 'CrowdSec', 'collect_crowdsec_correlation', {
    link: { path: '/security/threats', action: 'weblogs.read' },
    hintKey: 'host.capCrowdSecHint',
  }),
  defineCapability('inventory_app_probes', 'discovery', 'AppProbes', 'inventory_app_probes'),
  defineCapability('network_discovery', 'discovery', 'NetworkDiscovery', '', { minVersion: '12.2.0' }),
  defineCapability('network_scan', 'discovery', 'NetworkScan', 'allow_network_scan', { minVersion: '12.2.0' }),
] as const

const SEMVER_RE = /^v?(\d+)\.(\d+)\.(\d+)/

/**
 * Compares two semver strings (ignoring leading "v" and pre-release suffixes).
 * Returns -1, 0, or 1, or null when either input is not a valid semver.
 */
export function compareSemver(a: string | undefined | null, b: string | undefined | null): number | null {
  if (!a || !b) return null
  const ma = SEMVER_RE.exec(a.trim())
  const mb = SEMVER_RE.exec(b.trim())
  if (!ma || !mb) return null
  for (let i = 1; i <= 3; i++) {
    const na = Number(ma[i])
    const nb = Number(mb[i])
    if (na < nb) return -1
    if (na > nb) return 1
  }
  return 0
}

export interface EvaluateCapabilitiesOptions {
  collectors?: Record<string, boolean> | null
  diagnostics?: DiagnosticIssue[] | null
  agentVersion?: string | null
  isUpToDate?: boolean
}

export function evaluateHostCapabilities(opts: EvaluateCapabilitiesOptions): HostCapabilityItem[] {
  const collectors = opts.collectors ?? {}
  const hasCollectors = Object.keys(collectors).length > 0
  const diagnostics = opts.diagnostics ?? []
  const version = opts.agentVersion ?? ''

  return HOST_CAPABILITIES.map((def) => {
    const diagKeys = def.diagnosticKeys ?? [def.key]
    const matchedDiags = diagnostics.filter((d) => diagKeys.includes(d.collector))
    const reported = collectors[def.key]

    let status: CapabilityStatus
    if (reported === true) {
      if (matchedDiags.some((d) => d.severity === 'error')) {
        status = 'error'
      } else if (matchedDiags.some((d) => d.severity === 'warning')) {
        status = 'warning'
      } else {
        status = 'enabled'
      }
    } else {
      const cmp = def.minVersion ? compareSemver(version, def.minVersion) : null
      const missingFromPayload = hasCollectors && !(def.key in collectors)
      const versionTooOld = cmp !== null && cmp < 0
      // Neither an option nor a file: only the agent version can explain a "false".
      const builtin = !def.configKey && !def.configFile
      const builtinMissingOnOldAgent = builtin && opts.isUpToDate === false && reported === false

      if (versionTooOld || missingFromPayload || builtinMissingOnOldAgent) {
        status = 'unavailable'
      } else {
        status = 'disabled'
      }
    }

    return {
      ...def,
      status,
      diagnostics: matchedDiags,
    }
  })
}

export interface HostTabVisibilityOptions {
  collectors?: Record<string, boolean> | null
  canRunApt: boolean
  containersCount: number
  aptPendingPackages: number
  exposureDomainCount: number
}

export interface HostTabVisibility {
  docker: boolean
  systeme: boolean
  processus: boolean
  services: boolean
  apt: boolean
  backup: boolean
  maintenance: boolean
  networkFlows: boolean
  exposure: boolean
  network: boolean
  logs: boolean
}

/**
 * Resolves which tabs and sub-tabs should be shown for a host based on its
 * reported agent collectors. Before collectors have been reported (initial load
 * or legacy agent with an empty map), every tab stays visible so nothing
 * flickers or disappears unexpectedly.
 */
export function resolveHostTabVisibility(opts: HostTabVisibilityOptions): HostTabVisibility {
  const collectors = opts.collectors ?? {}
  const hasCollectors = Object.keys(collectors).length > 0

  const docker = !hasCollectors || collectors.docker !== false || opts.containersCount > 0
  const systeme = opts.canRunApt && (!hasCollectors || collectors.systemd !== false)
  const processus = opts.canRunApt
  const services = docker || systeme || processus

  const apt = !hasCollectors || collectors.apt !== false || opts.aptPendingPackages > 0
  const backup = !hasCollectors || collectors.restic === true
  const maintenance = apt || backup

  const networkFlows = !hasCollectors || collectors.network_flows === true
  const exposure = !hasCollectors || collectors.exposure === true || opts.exposureDomainCount > 0
  const network = networkFlows || exposure

  const logs = !hasCollectors || collectors.journal !== false || collectors.docker !== false

  return {
    docker,
    systeme,
    processus,
    services,
    apt,
    backup,
    maintenance,
    networkFlows,
    exposure,
    network,
    logs,
  }
}
