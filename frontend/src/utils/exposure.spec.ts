import { describe, it, expect } from 'vitest'
import { evidenceSummary, severityBadgeClass } from './exposure'
import type { ExposureFinding } from '../types/generated'

const base: ExposureFinding = {
  id: 1, host_id: 'h', rule_key: 'r', subject: 's', severity: 'high', evidence: {},
  first_seen: '2026-01-01T00:00:00Z', last_seen: '2026-01-01T00:00:00Z',
}

describe('exposure utils', () => {
  it('summarises a listener finding as proto/port, bind address and source', () => {
    const f = { ...base, evidence: { proto: 'tcp', port: 5432, bind_ip: '0.0.0.0', source: 'docker' } }
    expect(evidenceSummary(f)).toBe('tcp/5432 · 0.0.0.0 · docker')
  })

  it('summarises docker daemon and sshd evidence', () => {
    expect(evidenceSummary({ ...base, evidence: { tcp_hosts: ['tcp://0.0.0.0:2375'], listener: '0.0.0.0:2375' } }))
      .toBe('0.0.0.0:2375 · tcp://0.0.0.0:2375')
    expect(evidenceSummary({ ...base, evidence: { permit_root_login: 'yes' } })).toBe('PermitRootLogin yes')
  })

  it('returns an empty string when evidence is null', () => {
    expect(evidenceSummary({ ...base, evidence: null })).toBe('')
  })

  it('maps severities to a badge and falls back for unknown values', () => {
    expect(severityBadgeClass('critical')).toContain('danger')
    expect(severityBadgeClass('weird')).toContain('secondary')
  })
})
