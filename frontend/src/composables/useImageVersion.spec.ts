import { describe, it, expect, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { setLocale } from '../i18n'
import DockerVersionBadge from '../components/docker/DockerVersionBadge.vue'
import { findVersion, indexVersions } from './useImageVersion'
import type { VersionComparison } from '../types/dockerContainersTab'

beforeEach(() => setLocale('fr'))

const row = (over: Partial<VersionComparison>): VersionComparison => ({
  host_id: 'h1', docker_image: 'nginx', image_tag: 'latest', ...over,
})

describe('indexVersions / findVersion', () => {
  it('tells two containers of one tag apart by their digest', () => {
    const old = row({ image_digest: 'sha256:aaa', status: 'update_available' })
    const fresh = row({ image_digest: 'sha256:bbb', status: 'up_to_date' })
    const index = indexVersions([old, fresh])
    const c = { host_id: 'h1', image: 'nginx', image_tag: 'latest' }
    expect(findVersion(index, { ...c, image_digest: 'sha256:aaa' })).toBe(old)
    expect(findVersion(index, { ...c, image_digest: 'sha256:bbb' })).toBe(fresh)
    expect(findVersion(index, { ...c, image_digest: 'sha256:ccc' })).toBeNull()
  })

  it('keeps hosts apart, unless the screen shows a single one', () => {
    const vc = row({})
    const c = { host_id: 'h2', image: 'nginx', image_tag: 'latest' }
    expect(findVersion(indexVersions([vc]), c)).toBeNull()
    expect(findVersion(indexVersions([vc], true), c, true)).toBe(vc)
  })
})

describe('DockerVersionBadge', () => {
  const badge = (over: Partial<VersionComparison>) => mount(DockerVersionBadge, { props: { version: row(over) } })

  it.each([
    ['up_to_date', 'À jour', undefined],
    ['rebuilt', 'Image reconstruite', "L'image a été republiée sans changer de version"],
    ['update_available', 'Mise à jour disponible', 'Une image plus récente est publiée'],
    ['unknown', 'Version inconnue', 'Aucune information de version disponible pour cette image'],
  ])('words the %s verdict', (status, label, title) => {
    const w = badge({ status })
    expect(w.text()).toBe(label)
    expect(w.attributes('title')).toBe(title)
  })

  it('names the newer version, or its date when no version is stated', () => {
    expect(badge({ status: 'update_available', latest_version: '2.0' }).attributes('title')).toBe('Dernière version : 2.0')
    expect(badge({ status: 'update_available', latest_built_at: '2026-08-18T12:00:00Z' }).attributes('title'))
      .toBe('Image plus récente publiée le 18 août 2026')
  })

  it('does not call unknown a version it could only not compare', () => {
    const w = badge({ status: 'unknown', running_version: '1.2.3', unknown_reason: 'private_registry' })
    expect(w.text()).toBe('Non vérifiée')
    expect(w.attributes('title')).toContain('réservé')
  })

  it('translates why a version is unknown and ignores a reason it does not know', () => {
    expect(badge({ status: 'unknown', unknown_reason: 'local_image' }).attributes('title')).toContain('construite sur la machine')
    expect(badge({ status: 'unknown', unknown_reason: 'something_new' }).attributes('title')).toContain('Aucune information')
    setLocale('en')
    expect(badge({ status: 'unknown', unknown_reason: 'rate_limited' }).attributes('title')).toContain('Too many checks')
  })
})
