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

describe('evaluateHostCapabilities — options inside another collector', () => {
  const byKey = (opts: Parameters<typeof evaluateHostCapabilities>[0]) =>
    Object.fromEntries(evaluateHostCapabilities(opts).map((c) => [c.key, c]))

  it('reads them as unavailable, not off, on an agent that does not report them', () => {
    const caps = byKey({ collectors: { docker: true, web_logs: true } })
    for (const key of ['docker_logs', 'crowdsec', 'network_flows_l7', 'custom_tasks', 'inventory_app_probes']) {
      expect(caps[key].status, key).toBe('unavailable')
    }
  })

  it('reads "no task declared" as off, even on an agent behind the latest version', () => {
    const caps = byKey({ collectors: { custom_tasks: false }, isUpToDate: false })
    expect(caps.custom_tasks.status).toBe('disabled')
  })

  it('files each diagnostic under its own row, leaving the parent collector as it is', () => {
    const caps = byKey({
      collectors: { docker: true, docker_logs: true, web_logs: true, crowdsec: true, network_flows: true, network_flows_l7: true },
      diagnostics: [
        { collector: 'docker_logs', severity: 'warning', message: 'a' },
        { collector: 'crowdsec', severity: 'warning', message: 'b' },
        { collector: 'network_flows_l7', severity: 'warning', message: 'c' },
      ],
    })
    expect([caps.docker.status, caps.web_logs.status, caps.network_flows.status]).toEqual(['enabled', 'enabled', 'enabled'])
    expect([caps.docker_logs.status, caps.crowdsec.status, caps.network_flows_l7.status]).toEqual(['warning', 'warning', 'warning'])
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
