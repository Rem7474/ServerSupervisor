import type { Component } from 'vue'
import {
  IconAlertTriangle, IconCircleCheck, IconClockExclamation, IconPlugConnectedX, IconQuestionMark,
} from '@tabler/icons-vue'
import type { InventoryChange, InventoryComponent, InventorySection, InventoryTarget } from '../../../types/generated'

export type InventoryStatus = 'silent' | 'stale' | 'incomplete' | 'never' | 'current'

/** Every state of a reading, the one that needs attention first at the top. */
export const INVENTORY_STATUSES: readonly InventoryStatus[] = ['silent', 'stale', 'incomplete', 'never', 'current']

export interface InventoryStatusMeta {
  icon: Component
  badgeClass: string
  barClass: string
}

const STATUS_META: Record<InventoryStatus, InventoryStatusMeta> = {
  silent: { icon: IconPlugConnectedX, badgeClass: 'bg-danger-lt text-danger', barClass: 'bg-danger' },
  stale: { icon: IconClockExclamation, badgeClass: 'bg-warning-lt text-warning', barClass: 'bg-warning opacity-75' },
  incomplete: { icon: IconAlertTriangle, badgeClass: 'bg-warning-lt text-warning', barClass: 'bg-warning' },
  never: { icon: IconQuestionMark, badgeClass: 'bg-secondary-lt text-secondary', barClass: 'bg-secondary' },
  current: { icon: IconCircleCheck, badgeClass: 'bg-success-lt text-success', barClass: 'bg-success' },
}

export function asInventoryStatus(status: string): InventoryStatus {
  return INVENTORY_STATUSES.find((s) => s === status) ?? 'never'
}

export function inventoryStatusMeta(status: string): InventoryStatusMeta {
  return STATUS_META[asInventoryStatus(status)]
}

/** Machines whose reading needs attention first, the rest in the given order. */
export function sortTargets(targets: readonly InventoryTarget[]): InventoryTarget[] {
  const rank = (t: InventoryTarget): number => INVENTORY_STATUSES.indexOf(asInventoryStatus(t.status))
  return [...targets].sort((a, b) => rank(a) - rank(b))
}

/** A count is only meaningful when its section was read: otherwise it is unknown, not zero. */
export function sectionCount(target: InventoryTarget, section: string, count: number): number | null {
  if (target.status === 'never') return null
  // A stale or possibly incomplete reading still has a count; an unread one does not.
  const counted = ['stale', 'unreliable_repositories']
  return target.issues.some((i) => i.section === section && !i.name && !counted.includes(i.problem)) ? null : count
}

const SECTION_ORDER = ['os', 'kernel', 'reboot', 'security_updates', 'packages', 'docker', 'containers', 'apps']

export function sortSections(sections: readonly InventorySection[]): InventorySection[] {
  const rank = (s: InventorySection): number => {
    const i = SECTION_ORDER.indexOf(s.name)
    return i < 0 ? SECTION_ORDER.length : i
  }
  return [...sections].sort((a, b) => rank(a) - rank(b))
}

export function targetRoute(target: Pick<InventoryTarget, 'id' | 'kind'>): string {
  return target.kind === 'host' ? `/hosts/${target.id}?tab=inventory` : `/inventory/${target.id}`
}

/** "registry/image:tag", the reference a container was started from. */
export function imageReference(c: InventoryComponent): string {
  if (!c.image) return ''
  return c.tag ? `${c.image}:${c.tag}` : c.image
}

/**
 * The two values of a change to show side by side. A container rebuilt under
 * the same version differs by its tag, or by its digest alone.
 */
export function changeValues(c: InventoryChange): { from: string; to: string; imageOnly: boolean } {
  const from = c.old_version ?? ''
  const to = c.new_version ?? ''
  if (c.change !== 'updated' || from !== to) return { from, to, imageOnly: false }
  if (c.old_tag !== c.new_tag) return { from: c.old_tag ?? '', to: c.new_tag ?? '', imageOnly: false }
  return { from: '', to: from || (c.new_tag ?? ''), imageOnly: true }
}
