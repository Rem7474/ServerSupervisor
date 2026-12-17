import { describe, expect, it } from 'vitest'
import { aroundInstant, hitStepSeconds, logPriority, logsLink, priorityBadgeClass, rangeBounds } from './logs'

describe('logs utils', () => {
  it('computes a relative window ending at now', () => {
    const now = new Date('2026-12-14T12:00:00Z')
    expect(rangeBounds('1h', now)).toEqual({ start: '2026-12-14T11:00:00.000Z', end: '2026-12-14T12:00:00.000Z' })
    expect(rangeBounds('7d', now).start).toBe('2026-12-07T12:00:00.000Z')
  })

  it('keeps about 60 histogram bars and never goes under a minute', () => {
    expect(hitStepSeconds('15m')).toBe(60)
    expect(hitStepSeconds('24h')).toBe(1440)
  })

  it('reads the syslog priority and defaults to info', () => {
    expect(logPriority({ time: '', message: '', fields: { priority: '3' } })).toBe(3)
    expect(logPriority({ time: '', message: '', fields: {} })).toBe(6)
    expect(logPriority({ time: '', message: '', fields: { priority: 'x' } })).toBe(6)
  })

  it('maps priorities to semantic badge classes', () => {
    expect(priorityBadgeClass(2)).toContain('danger')
    expect(priorityBadgeClass(4)).toContain('warning')
    expect(priorityBadgeClass(6)).toContain('secondary')
  })

  it('builds deep links with only the given parameters', () => {
    expect(logsLink({ q: '1.2.3.4' })).toEqual({ path: '/logs', query: { q: '1.2.3.4' } })
    expect(logsLink({ hostId: 'h1', start: 'a', end: 'b' }).query).toEqual({ host_id: 'h1', start: 'a', end: 'b' })
  })

  it('centers an incident window on the instant', () => {
    expect(aroundInstant('2026-12-14T12:00:00Z', 10)).toEqual({
      start: '2026-12-14T11:50:00.000Z',
      end: '2026-12-14T12:10:00.000Z',
    })
  })
})
