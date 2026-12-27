import { useI18n } from 'vue-i18n'
import type { InventoryTarget } from '../../../types/generated'
import { asInventoryStatus } from './inventory'
import { formatRelativeTime } from '../../../composables/useDateFormatter'

/** Sentences explaining the state of a reading, shared by the overview and a machine's page. */
export function useInventoryText() {
  const { t, te } = useI18n()

  // A section name comes from the server; an unknown one is shown as is.
  function sectionLabel(name: string): string {
    const key = `inventory.section.${name}`
    return te(key) ? t(key) : name
  }

  function kindLabel(kind: string): string {
    const key = `inventory.kind.${kind}`
    return te(key) ? t(key) : kind
  }

  function sectionList(target: InventoryTarget, problem: string): string {
    return [...new Set(target.issues.filter((i) => i.problem === problem).map((i) => sectionLabel(i.section)))].join(', ')
  }

  /** Why a target is not up to date, in plain words; empty when it is. */
  function reason(target: InventoryTarget): string {
    switch (asInventoryStatus(target.status)) {
      case 'current':
        return ''
      case 'never':
        return t('inventory.reasonNever')
      case 'silent':
        return target.last_contact_at
          ? t('inventory.reasonSilent', { time: formatRelativeTime(target.last_contact_at) })
          : t('inventory.reasonNoContact')
      default: {
        const unknown = sectionList(target, 'unknown')
        const missing = sectionList(target, 'missing')
        const stale = sectionList(target, 'stale')
        return [
          unknown && t('inventory.reasonUnknown', { sections: unknown }),
          missing && t('inventory.reasonMissing', { sections: missing }),
          stale && t('inventory.reasonStale', { sections: stale }),
          target.security_updates_incomplete && t('inventory.reasonRepositories'),
        ].filter(Boolean).join(' · ')
      }
    }
  }

  return { sectionLabel, kindLabel, reason }
}
