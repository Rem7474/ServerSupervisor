import { describe, it, expect } from 'vitest'
import { compareSemver, evaluateHostCapabilities, resolveHostTabVisibility } from './hostCapabilities'

describe('compareSemver', () => {
  it('compares standard semver strings with or without v prefix', () => {
    expect(compareSemver('12.2.0', '12.2.0')).toBe(0)
    expect(compareSemver('v12.1.0', '12.2.0')).toBe(-1)
    expect(compareSemver('12.3.0-dev', '12.2.0')).toBe(1)
    expect(compareSemver('9.9.9', '10.0.0')).toBe(-1)
  })

  it('returns null for non-semver strings', () => {
    expect(compareSemver('', '12.0.0')).toBeNull()
    expect(compareSemver('dev', '12.0.0')).toBeNull()
    expect(compareSemver(undefined, '12.0.0')).toBeNull()
  })
})

describe('evaluateHostCapabilities', () => {
  it('marks enabled, disabled, degraded, error, and unavailable capabilities accurately', () => {
    const items = evaluateHostCapabilities({
      collectors: {
        docker: true,
        apt: true,
        smart: false,
        cpu_temp: true,
        web_logs: false,
        systemd: true,
        journal: true,
        restic: true,
        network_flows: false,
        exposure: false,
        network_discovery: false,
        network_scan: false,
      },
      diagnostics: [
        { collector: 'restic', severity: 'error', message: 'resticconf missing' },
        { collector: 'docker', severity: 'warning', message: 'docker socket degraded' },
      ],
      agentVersion: '10.5.0',
      isUpToDate: false,
    })

    const byKey = Object.fromEntries(items.map((i) => [i.key, i]))
    expect(byKey.apt.status).toBe('enabled')
    expect(byKey.docker.status).toBe('warning')
    expect(byKey.docker.diagnostics).toHaveLength(1)
    expect(byKey.restic.status).toBe('error')
    expect(byKey.smart.status).toBe('disabled')
    // network_flows was introduced in 10.4.0, so on 10.5.0 it is disabled, not unavailable
    expect(byKey.network_flows.status).toBe('disabled')
    // network_discovery / network_scan (12.2.0) and exposure (12.3.0) are unavailable on 10.5.0
    expect(byKey.network_discovery.status).toBe('unavailable')
    expect(byKey.network_scan.status).toBe('unavailable')
    expect(byKey.exposure.status).toBe('unavailable')
  })

  it('marks capabilities missing from the reported collectors map as unavailable', () => {
    const items = evaluateHostCapabilities({
      collectors: { docker: true, apt: false },
      agentVersion: 'dev',
    })
    const byKey = Object.fromEntries(items.map((i) => [i.key, i]))
    expect(byKey.docker.status).toBe('enabled')
    expect(byKey.apt.status).toBe('disabled')
    expect(byKey.restic.status).toBe('unavailable')
  })
})

describe('resolveHostTabVisibility', () => {
  it('shows all tabs while collectors are not yet reported', () => {
    const vis = resolveHostTabVisibility({
      collectors: undefined,
      canRunApt: true,
      containersCount: 0,
      aptPendingPackages: 0,
      exposureDomainCount: 0,
    })
    expect(vis).toEqual({
      docker: true,
      systeme: true,
      processus: true,
      services: true,
      apt: true,
      backup: true,
      maintenance: true,
      networkFlows: true,
      exposure: true,
      network: true,
      logs: true,
    })
  })

  it('hides disabled sub-tabs and parent tabs when collectors are off', () => {
    const vis = resolveHostTabVisibility({
      collectors: {
        docker: false,
        apt: false,
        restic: false,
        network_flows: false,
        exposure: false,
        systemd: true,
        journal: true,
      },
      canRunApt: false,
      containersCount: 0,
      aptPendingPackages: 0,
      exposureDomainCount: 0,
    })
    expect(vis.docker).toBe(false)
    expect(vis.services).toBe(false)
    expect(vis.apt).toBe(false)
    expect(vis.backup).toBe(false)
    expect(vis.maintenance).toBe(false)
    expect(vis.networkFlows).toBe(false)
    expect(vis.exposure).toBe(false)
    expect(vis.network).toBe(false)
    expect(vis.logs).toBe(true)
  })

  it('keeps exposure visible when NPM domains route to the host even if collect_exposure is false', () => {
    const vis = resolveHostTabVisibility({
      collectors: { network_flows: false, exposure: false },
      canRunApt: true,
      containersCount: 0,
      aptPendingPackages: 0,
      exposureDomainCount: 2,
    })
    expect(vis.networkFlows).toBe(false)
    expect(vis.exposure).toBe(true)
    expect(vis.network).toBe(true)
  })
})
