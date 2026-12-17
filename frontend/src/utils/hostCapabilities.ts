import type { DiagnosticIssue } from '../types/host'

export type CapabilityStatus = 'enabled' | 'warning' | 'error' | 'disabled' | 'unavailable'
export type CapabilityCategory = 'system' | 'services' | 'maintenance' | 'network' | 'discovery'

export interface CapabilityDefinition {
  key: string
  category: CapabilityCategory
  labelKey: string
  descriptionKey: string
  /** agent.yaml key that controls this capability, or '' if built-in / always-on. */
  configKey: string
  /** First agent release (semver) that introduced this capability. */
  minVersion?: string
  /** HostDetailView tab/sub-tab key to jump to when enabled. */
  tabTarget?: string
  /** Diagnostic collector keys that map to this capability (defaults to [key]). */
  diagnosticKeys?: string[]
}

export interface HostCapabilityItem extends CapabilityDefinition {
  status: CapabilityStatus
  diagnostics: DiagnosticIssue[]
}

export const HOST_CAPABILITIES: readonly CapabilityDefinition[] = [
  {
    key: 'cpu_temp',
    category: 'system',
    labelKey: 'host.capCpuTempLabel',
    descriptionKey: 'host.capCpuTempDesc',
    configKey: 'collect_cpu_temperature',
    tabTarget: 'metrics',
    diagnosticKeys: ['cpu_temperature', 'cpu_temp'],
  },
  {
    key: 'smart',
    category: 'system',
    labelKey: 'host.capSmartLabel',
    descriptionKey: 'host.capSmartDesc',
    configKey: 'collect_smart',
    tabTarget: 'metrics',
  },
  {
    key: 'docker',
    category: 'services',
    labelKey: 'host.capDockerLabel',
    descriptionKey: 'host.capDockerDesc',
    configKey: 'collect_docker',
    tabTarget: 'docker',
    diagnosticKeys: ['docker', 'docker_logs'],
  },
  {
    key: 'systemd',
    category: 'services',
    labelKey: 'host.capSystemdLabel',
    descriptionKey: 'host.capSystemdDesc',
    configKey: '',
    tabTarget: 'systeme',
  },
  {
    key: 'journal',
    category: 'services',
    labelKey: 'host.capJournalLabel',
    descriptionKey: 'host.capJournalDesc',
    configKey: 'collect_journal_stream',
    tabTarget: 'logs',
    diagnosticKeys: ['journal', 'journal_stream'],
  },
  {
    key: 'apt',
    category: 'maintenance',
    labelKey: 'host.capAptLabel',
    descriptionKey: 'host.capAptDesc',
    configKey: 'collect_apt',
    tabTarget: 'apt',
  },
  {
    key: 'restic',
    category: 'maintenance',
    labelKey: 'host.capResticLabel',
    descriptionKey: 'host.capResticDesc',
    configKey: 'collect_restic',
    minVersion: '10.0.0',
    tabTarget: 'backup',
  },
  {
    key: 'network_flows',
    category: 'network',
    labelKey: 'host.capNetworkFlowsLabel',
    descriptionKey: 'host.capNetworkFlowsDesc',
    configKey: 'collect_network_flows',
    minVersion: '10.4.0',
    tabTarget: 'reseau-flux',
  },
  {
    key: 'exposure',
    category: 'network',
    labelKey: 'host.capExposureLabel',
    descriptionKey: 'host.capExposureDesc',
    configKey: 'collect_exposure',
    minVersion: '12.3.0',
    tabTarget: 'exposition',
  },
  {
    key: 'web_logs',
    category: 'network',
    labelKey: 'host.capWebLogsLabel',
    descriptionKey: 'host.capWebLogsDesc',
    configKey: 'collect_web_logs',
    diagnosticKeys: ['web_logs', 'crowdsec'],
  },
  {
    key: 'network_discovery',
    category: 'discovery',
    labelKey: 'host.capNetworkDiscoveryLabel',
    descriptionKey: 'host.capNetworkDiscoveryDesc',
    configKey: '',
    minVersion: '12.2.0',
  },
  {
    key: 'network_scan',
    category: 'discovery',
    labelKey: 'host.capNetworkScanLabel',
    descriptionKey: 'host.capNetworkScanDesc',
    configKey: 'allow_network_scan',
    minVersion: '12.2.0',
  },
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
      const builtinMissingOnOldAgent = !def.configKey && opts.isUpToDate === false && reported === false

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
