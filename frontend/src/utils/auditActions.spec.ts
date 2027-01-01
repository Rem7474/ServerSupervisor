import { beforeEach, describe, expect, it } from 'vitest'
import { setLocale } from '../i18n'
import { auditActionLabel } from './auditActions'

describe('auditActionLabel', () => {
  beforeEach(() => setLocale('fr'))

  it('names a known action', () => {
    expect(auditActionLabel('apt_upgrade')).toBe('Paquets mis à jour')
    expect(auditActionLabel('apt_dist-upgrade')).toBe('Mise à niveau complète des paquets')
  })

  it('keeps the code of an action it has no label for', () => {
    expect(auditActionLabel('something_new')).toBe('something_new')
  })
})
