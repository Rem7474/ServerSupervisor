import { describe, expect, it } from 'vitest'
import { defaultPortSetting, newService, parseConfig, serializeConfig, writePort } from './config'
import { storedConfig } from './fixtures'

describe('stored map', () => {
  it('writes back untouched what the page does not edit', () => {
    const loaded = storedConfig()
    expect(serializeConfig(parseConfig(loaded), loaded)).toEqual(loaded)
  })

  it('does not write the ports left at their defaults', () => {
    const loaded = storedConfig()
    const map = parseConfig(loaded)
    map.ports = { a: { 80: defaultPortSetting(), 443: { ...defaultPortSetting(), name: 'web' } }, b: { 22: defaultPortSetting() } }
    expect(JSON.parse(serializeConfig(map, loaded).host_overrides)).toEqual([{ hostId: 'a', ports: { 443: { ...defaultPortSetting(), name: 'web' } } }])
  })

  it('completes settings written by an older version', () => {
    const map = parseConfig(storedConfig({ host_overrides: '[{"hostId":"a","ports":{"80":{"name":"web","enabled":false}}}]' }))
    expect(map.ports.a![80]).toEqual({ ...defaultPortSetting(), name: 'web', enabled: false })
  })

  it.each([['', false], ['{}', false], ['null', false], ['[', true], ['{"a":1}', true]])('reads host_overrides %j (damaged: %s)', (host_overrides, damaged) => {
    expect(parseConfig(storedConfig({ host_overrides }))).toMatchObject({ ports: {}, damaged })
  })

  it('forgets the port of a role no machine plays any more', () => {
    const loaded = storedConfig({ root_host_id: 'a', root_port_id: '443-tcp' })
    const map = parseConfig(loaded)
    map.proxy.hostId = ''
    expect(serializeConfig(map, loaded).root_port_id).toBe('')
  })

  it('writes a port under the first key of its machine only', () => {
    const map = parseConfig(undefined)
    map.ports = { 'guest:c:1': { 80: defaultPortSetting(), 81: defaultPortSetting() } }
    writePort(map, ['host', 'guest:c:1'], 80, { ...defaultPortSetting(), name: 'web' })
    expect(Object.keys(map.ports.host!)).toEqual(['80'])
    expect(Object.keys(map.ports['guest:c:1']!)).toEqual(['81'])
  })

  it('gives each new service its own id', () => {
    expect(newService().id).not.toBe(newService().id)
  })
})
