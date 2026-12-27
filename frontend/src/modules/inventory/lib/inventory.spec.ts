import { describe, expect, it } from 'vitest'
import type { InventoryChange, InventoryComponent, InventorySection, InventoryTarget } from '../../../types/generated'
import { asInventoryStatus, changeValues, imageReference, sectionCount, sortSections, sortTargets, targetRoute } from './inventory'

function target(o: Partial<InventoryTarget> = {}): InventoryTarget {
  return { id: 'h1', kind: 'host', name: 'srv', status: 'current', issues: [], shared_kernel: false, packages: 10, containers: 2, ...o }
}
const change = (o: Partial<InventoryChange>): InventoryChange =>
  ({ id: 1, target_id: 'h1', target_name: 'srv', change: 'updated', kind: 'container', name: 'web', detected_at: '2026-12-24T10:00:00Z', ...o })

describe('sortTargets', () => {
  it('puts readings that need attention first and keeps the order within a state', () => {
    const list = ['current', 'never', 'stale', 'silent', 'incomplete', 'current'].map((status, i) => target({ id: String(i), status }))
    expect(sortTargets(list).map((x) => x.id)).toEqual(['3', '2', '4', '1', '0', '5'])
  })
  it('never presents a state it does not know as up to date', () => {
    expect(asInventoryStatus('later-version-state')).toBe('never')
  })
})

describe('sectionCount', () => {
  it('is unknown, not zero, when the section was not read', () => {
    expect(sectionCount(target({ status: 'incomplete', issues: [{ section: 'packages', problem: 'unknown' }] }), 'packages', 0)).toBeNull()
    expect(sectionCount(target({ status: 'never' }), 'packages', 0)).toBeNull()
    expect(sectionCount(target({ status: 'stale', issues: [{ section: 'packages', problem: 'stale' }] }), 'packages', 7)).toBe(7)
  })
})

describe('changeValues', () => {
  it('shows the versions, then the tags, then only that the image was rebuilt', () => {
    expect(changeValues(change({ old_version: '1.0', new_version: '1.1' }))).toEqual({ from: '1.0', to: '1.1', imageOnly: false })
    expect(changeValues(change({ old_tag: '27', new_tag: '28' }))).toEqual({ from: '27', to: '28', imageOnly: false })
    expect(changeValues(change({ old_version: '1.0', new_version: '1.0', old_tag: 'a', new_tag: 'a' }))).toEqual({ from: '', to: '1.0', imageOnly: true })
  })
})

it('builds references and links', () => {
  expect(imageReference({ image: 'ghcr.io/x/y', tag: 'v1' } as InventoryComponent)).toBe('ghcr.io/x/y:v1')
  expect(imageReference({ image: 'ghcr.io/x/y' } as InventoryComponent)).toBe('ghcr.io/x/y')
  expect(targetRoute(target())).toBe('/hosts/h1?tab=inventory')
  expect(targetRoute(target({ kind: 'proxmox_node', id: 'n1' }))).toBe('/inventory/n1')
})

it('orders sections from the system up, with unknown ones last', () => {
  const s = ['later', 'apps', 'os', 'packages'].map((name) => ({ name }) as InventorySection)
  expect(sortSections(s).map((x) => x.name)).toEqual(['os', 'packages', 'apps', 'later'])
})

describe('sectionCount with a repository to fix', () => {
  it('keeps the count: it is incomplete, not unknown', () => {
    const target = { status: 'incomplete', issues: [{ section: 'security_updates', problem: 'unreliable_repositories' }] } as never
    expect(sectionCount(target, 'security_updates', 2)).toBe(2)
  })
})
