import { describe, it, expect } from 'vitest'
import { returnQuery, safeReturnPath } from './loginReturn'

describe('loginReturn', () => {
  it('keeps the consent page', () => {
    expect(returnQuery('/oauth/consent?request=abc-DEF_1')).toEqual({ redirect: '/oauth/consent?request=abc-DEF_1' })
  })

  it.each([
    'https://evil.example/oauth/consent?request=a',
    '//evil.example/oauth/consent?request=a',
    '/oauth/consent?request=a&next=//evil.example',
    '/oauth/consent?request=a#x',
    '/oauth/consent',
    '/oauth/consent?request=a\n//evil.example',
    '/settings',
    ['/oauth/consent?request=a'],
    undefined,
  ])('ignores %j', (raw) => {
    expect(safeReturnPath(raw)).toBeNull()
  })
})
