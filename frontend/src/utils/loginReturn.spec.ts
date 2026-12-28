import { describe, it, expect } from 'vitest'
import { returnQuery, safeReturnPath } from './loginReturn'

describe('loginReturn', () => {
  it('keeps the consent page', () => {
    expect(returnQuery('/oauth/consent?request=abc-DEF_1')).toEqual({ redirect: '/oauth/consent?request=abc-DEF_1' })
  })

  it('keeps what GitHub sends back', () => {
    const path = '/settings?tab=integrations&code=a1B2&state=x-y_Z'
    expect(returnQuery(path)).toEqual({ redirect: path })
    expect(safeReturnPath('/settings?tab=integrations&installation_id=77&setup_action=install')).not.toBeNull()
  })

  it.each([
    '/settings?tab=integrations',
    '/settings?tab=integrations&next=//evil.example',
    '/settings?tab=integrations&code=a%2F&state=b',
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
