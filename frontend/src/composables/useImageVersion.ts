import { useI18n } from 'vue-i18n'
import { formatDateLong } from '../utils/formatters'
import type { VersionComparison } from '../types/dockerContainersTab'

// How the version of a container's image is looked up and worded, for every
// screen that shows it. The verdict itself is computed by the server.

interface ContainerRef {
  host_id?: string
  image: string
  image_tag?: string
  image_digest?: string
}

export type VersionIndex<T> = Map<string, T>

function exactKey(host: string, image: string, tag: string | undefined, digest: string | undefined): string {
  return [host, image, tag || 'latest', digest || ''].join('|')
}

/**
 * Index of comparison rows. A row of containers carries their tag and digest; a
 * tracker with no container carries neither and is filed under the image alone.
 * `hostScoped` is for a screen that already shows a single host.
 */
export function indexVersions<T extends VersionComparison>(rows: T[], hostScoped = false): VersionIndex<T> {
  const index: VersionIndex<T> = new Map()
  for (const row of rows) {
    const host = hostScoped ? '' : row.host_id || ''
    const key = row.image_tag
      ? exactKey(host, row.docker_image, row.image_tag, row.image_digest)
      : `${host}|${row.docker_image}`
    index.set(key, row)
  }
  return index
}

/** The row describing a container, or null. */
export function findVersion<T>(index: VersionIndex<T>, c: ContainerRef, hostScoped = false): T | null {
  const host = hostScoped ? '' : c.host_id || ''
  return (
    index.get(exactKey(host, c.image, c.image_tag, c.image_digest)) ??
    index.get(`${host}|${c.image}`) ??
    index.get(`${host}|${c.image}:${c.image_tag}`) ??
    null
  )
}

export interface VersionBadge {
  label: string
  classes: string
  title: string
}

const UNKNOWN_REASONS = [
  'not_checked',
  'private_registry',
  'registry_unreachable',
  'tag_missing',
  'local_image',
  'rate_limited',
]

export function useImageVersionLabels() {
  const { t } = useI18n()

  /** "image of 18 August 2026", for an image whose version nothing states. */
  function builtOn(date: string | undefined | null): string {
    return date ? t('docker.version.imageOfDate', { date: formatDateLong(date) }) : ''
  }

  function latestTitle(vc: VersionComparison): string {
    if (vc.latest_version) return t('docker.version.latestVersion', { version: vc.latest_version })
    if (vc.latest_built_at) return t('docker.version.latestBuiltOn', { date: formatDateLong(vc.latest_built_at) })
    return t('docker.version.newerAvailable')
  }

  function unknownTitle(vc: VersionComparison): string {
    return UNKNOWN_REASONS.includes(vc.unknown_reason || '')
      ? t(`docker.version.reason.${vc.unknown_reason}`)
      : t('docker.version.noInformation')
  }

  function badge(vc: VersionComparison): VersionBadge {
    switch (vc.status) {
      case 'up_to_date':
        return { label: t('docker.version.upToDate'), classes: 'bg-success-lt text-success', title: '' }
      case 'update_available':
        return { label: t('docker.version.updateAvailable'), classes: 'bg-warning-lt text-warning', title: latestTitle(vc) }
      case 'rebuilt': {
        const title = vc.latest_built_at
          ? t('docker.version.rebuiltOn', { date: formatDateLong(vc.latest_built_at) })
          : t('docker.version.rebuiltHelp')
        return { label: t('docker.version.rebuilt'), classes: 'bg-azure-lt text-azure', title }
      }
      default:
        // The version may be known although nothing could be compared with it.
        return { label: t(vc.running_version ? 'docker.version.notVerified' : 'docker.version.unknown'), classes: 'bg-secondary-lt text-secondary', title: unknownTitle(vc) }
    }
  }

  return { badge, builtOn }
}
